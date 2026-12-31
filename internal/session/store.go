package session

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// Store 是本机的会话日志。
//
// 落盘格式是 JSONL（每行一个会话），追加写：新增会话不重写整个文件。
// 数据只留在本机，目录由调用方给（应用数据目录）。
type Store struct {
	// Dir 是数据目录。
	Dir string
}

// NewStore 构造存储。
func NewStore(dir string) *Store { return &Store{Dir: dir} }

// sessionsFile 是会话日志文件名。
func (s *Store) sessionsFile() string { return filepath.Join(s.Dir, "sessions.jsonl") }

// openFile 是「未结束会话」的文件名（应用重启后据此补上结束时间）。
func (s *Store) openFile() string { return filepath.Join(s.Dir, "open-sessions.json") }

// Append 追加一个会话。
func (s *Store) Append(sess Session) error {
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(s.sessionsFile(), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	line, err := json.Marshal(sess)
	if err != nil {
		return err
	}
	if _, err := f.Write(append(line, '\n')); err != nil {
		return err
	}
	return nil
}

// Load 读取全部会话（按开始时间倒序）。
//
// 单行读坏只跳过那一行：坏行不等于整个日志坏了。
func (s *Store) Load() ([]Session, error) {
	f, err := os.Open(s.sessionsFile())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	defer f.Close()

	var out []Session
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for sc.Scan() {
		line := sc.Bytes()
		if len(line) == 0 {
			continue
		}
		var sess Session
		if err := json.Unmarshal(line, &sess); err != nil {
			continue // 跳过坏行
		}
		out = append(out, sess)
	}
	if err := sc.Err(); err != nil {
		return out, err
	}
	SortByStart(out)
	return out, nil
}

// Replace 用给定列表覆盖整个会话日志（删除/编辑后调用）。
func (s *Store) Replace(list []Session) error {
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return err
	}
	f, err := os.Create(s.sessionsFile())
	if err != nil {
		return err
	}
	defer f.Close()
	w := bufio.NewWriter(f)
	for _, sess := range list {
		line, err := json.Marshal(sess)
		if err != nil {
			return err
		}
		if _, err := w.Write(append(line, '\n')); err != nil {
			return err
		}
	}
	return w.Flush()
}

// SaveOpen 保存进行中的会话（应用重启后据此补上结束时间）。
func (s *Store) SaveOpen(open map[uint32]time.Time) error {
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return err
	}
	// appid → RFC3339，保证键序稳定。
	keys := make([]int, 0, len(open))
	for id := range open {
		keys = append(keys, int(id))
	}
	sort.Ints(keys)
	payload := map[string]string{}
	for _, k := range keys {
		payload[itoa(k)] = open[uint32(k)].UTC().Format(time.RFC3339)
	}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.openFile(), data, 0o644)
}

// LoadOpen 读取进行中的会话。
func (s *Store) LoadOpen() (map[uint32]time.Time, error) {
	data, err := os.ReadFile(s.openFile())
	if err != nil {
		if os.IsNotExist(err) {
			return map[uint32]time.Time{}, nil
		}
		return nil, err
	}
	var payload map[string]string
	if err := json.Unmarshal(data, &payload); err != nil {
		return map[uint32]time.Time{}, nil
	}
	out := map[uint32]time.Time{}
	for k, v := range payload {
		id := atoi(k)
		if id <= 0 {
			continue
		}
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			continue
		}
		out[uint32(id)] = t.UTC()
	}
	return out, nil
}

// itoa/at 是本包内的小工具（避免为一个数字引入 strconv 的噪音）。
func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

func atoi(s string) int {
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0
		}
		n = n*10 + int(c-'0')
	}
	return n
}
