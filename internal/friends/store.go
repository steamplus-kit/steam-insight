package friends

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
)

// Store 是好友监控的本机存储。
//
// 三个文件：监控名单、状态机快照、动态流水（JSONL 追加写）。
// 数据只留在本机，不上传。
type Store struct {
	// Dir 是数据目录。
	Dir string
}

// NewStore 构造存储。
func NewStore(dir string) *Store { return &Store{Dir: dir} }

func (s *Store) friendsFile() string { return filepath.Join(s.Dir, "friends.json") }
func (s *Store) statesFile() string  { return filepath.Join(s.Dir, "friend-states.json") }
func (s *Store) eventsFile() string  { return filepath.Join(s.Dir, "friend-events.jsonl") }

// LoadFriends 读取监控名单。
func (s *Store) LoadFriends() ([]Friend, error) {
	data, err := os.ReadFile(s.friendsFile())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []Friend
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, nil // 文件坏了就当没有名单，不让整个应用起不来
	}
	SortFriends(out)
	return out, nil
}

// SaveFriends 保存监控名单。
func (s *Store) SaveFriends(list []Friend) error {
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return err
	}
	SortFriends(list)
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.friendsFile(), data, 0o644)
}

// LoadStates 读取状态机快照。
func (s *Store) LoadStates() (map[string]*TrackerState, error) {
	data, err := os.ReadFile(s.statesFile())
	if err != nil {
		if os.IsNotExist(err) {
			return map[string]*TrackerState{}, nil
		}
		return nil, err
	}
	out := map[string]*TrackerState{}
	if err := json.Unmarshal(data, &out); err != nil {
		return map[string]*TrackerState{}, nil
	}
	return out, nil
}

// SaveStates 保存状态机快照。
func (s *Store) SaveStates(states map[string]*TrackerState) error {
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return err
	}
	keys := make([]string, 0, len(states))
	for k := range states {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	ordered := make(map[string]*TrackerState, len(states))
	for _, k := range keys {
		ordered[k] = states[k]
	}
	data, err := json.MarshalIndent(ordered, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.statesFile(), data, 0o644)
}

// LoadEvents 读取动态流水（新的在前）。
func (s *Store) LoadEvents() ([]Event, error) {
	f, err := os.Open(s.eventsFile())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	defer f.Close()

	var out []Event
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for sc.Scan() {
		line := sc.Bytes()
		if len(line) == 0 {
			continue
		}
		var e Event
		if err := json.Unmarshal(line, &e); err != nil {
			continue // 跳过坏行
		}
		out = append(out, e)
	}
	if err := sc.Err(); err != nil {
		return out, err
	}
	// 倒序（新的在前）。
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out, nil
}

// AppendEvents 追加动态到流水。
func (s *Store) AppendEvents(events []Event) error {
	if len(events) == 0 {
		return nil
	}
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(s.eventsFile(), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	w := bufio.NewWriter(f)
	for _, e := range events {
		line, err := json.Marshal(e)
		if err != nil {
			return err
		}
		if _, err := w.Write(append(line, '\n')); err != nil {
			return err
		}
	}
	return w.Flush()
}
