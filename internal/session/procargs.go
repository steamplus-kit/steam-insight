package session

// KERN_PROCARGS2 的缓冲区解析（纯函数，任何平台都能测）。
//
// 布局：4 字节 int32 argc；随后是 argc 个以 NUL 结尾的参数串；
// 再之后是环境变量（KEY=VALUE\0）。
//
// ★ 放在没有 build tag 的文件里 —— macOS 的进程枚举只用得到它，
//   但解析口径必须能在任何机器上离线验证（CI 只跑 Linux）。

import (
	"encoding/binary"
	"strings"
)

// parseProcArgs 解析 KERN_PROCARGS2 的缓冲区，返回可执行文件路径与环境变量。
func parseProcArgs(buf []byte) (argv0 string, env map[string]string, ok bool) {
	if len(buf) < 4 {
		return "", nil, false
	}
	argc := int(int32(binary.LittleEndian.Uint32(buf[:4])))
	if argc <= 0 {
		return "", nil, false
	}
	parts := splitNUL(buf[4:])
	if argc > len(parts) {
		return "", nil, false
	}
	env = map[string]string{}
	// argv 是前 argc 串，之后都是环境变量（空串跳过）。
	for _, kv := range parts[argc:] {
		if kv == "" {
			continue
		}
		k, v, found := strings.Cut(kv, "=")
		if !found {
			continue
		}
		env[k] = v
	}
	return parts[0], env, true
}

// splitNUL 按 NUL 切分并丢掉空段。
func splitNUL(b []byte) []string {
	var out []string
	start := 0
	for i := 0; i < len(b); i++ {
		if b[i] != 0 {
			continue
		}
		if i > start {
			out = append(out, string(b[start:i]))
		}
		start = i + 1
	}
	return out
}
