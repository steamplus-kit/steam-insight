// Package steam 解析本机 Steam 客户端留下的文件。
//
// 口径（AGENTS.md「数据口径」）：拿不到就是 nil（界面显示「未知」），
// 绝不补 0、绝不编造；没有数据就报错，不返回 mock。
//
// 这里只做「搬字节 + 纯解析」：不 spawn 进程、不执行 shell、不出网。
package steam

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// VNode 是 Valve KeyValue 文本格式（VDF）的一个节点。
//
// VDF 允许同名键重复（apps 下每个 appid 一个键、libraryfolders 下每个库一个键），
// 所以节点持有子节点切片而不是 map。
type VNode struct {
	// Key 是节点的键；根节点的键为空。
	Key string
	// Value 是叶子节点的值；分支节点为空。
	Value string
	// Children 是子节点。
	Children []*VNode
}

// Child 返回第一个同名的子节点；没有则返回 nil。
func (n *VNode) Child(key string) *VNode {
	if n == nil {
		return nil
	}
	for _, c := range n.Children {
		if c.Key == key {
			return c
		}
	}
	return nil
}

// ChildAll 返回所有同名的子节点。
func (n *VNode) ChildAll(key string) []*VNode {
	if n == nil {
		return nil
	}
	var out []*VNode
	for _, c := range n.Children {
		if c.Key == key {
			out = append(out, c)
		}
	}
	return out
}

// Path 按路径逐级取节点；任一级缺失则返回 nil。
func (n *VNode) Path(keys ...string) *VNode {
	cur := n
	for _, k := range keys {
		cur = cur.Child(k)
		if cur == nil {
			return nil
		}
	}
	return cur
}

// Str 取子节点的字符串值。
func (n *VNode) Str(key string) (string, bool) {
	c := n.Child(key)
	if c == nil {
		return "", false
	}
	return c.Value, true
}

// Uint 取子节点的整数（十进制）。
func (n *VNode) Uint(key string) (uint64, bool) {
	s, ok := n.Str(key)
	if !ok {
		return 0, false
	}
	v, err := strconv.ParseUint(strings.TrimSpace(s), 10, 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

// ErrVDF 表示 VDF 文本无法解析。
var ErrVDF = errors.New("steam: VDF 解析失败")

type vdfParser struct {
	s   []byte
	pos int
	// pending 是被回读的一个 token（解析「键 → 值」需要预读下一个 token）。
	pending    string
	hasPending bool
}

func (p *vdfParser) skipSpace() {
	for p.pos < len(p.s) {
		c := p.s[p.pos]
		switch {
		case c == ' ' || c == '\t' || c == '\r' || c == '\n':
			p.pos++
		case c == '/' && p.pos+1 < len(p.s) && p.s[p.pos+1] == '/':
			// 行注释：跳到行尾。
			for p.pos < len(p.s) && p.s[p.pos] != '\n' {
				p.pos++
			}
		default:
			return
		}
	}
}

// readRaw 读一个 token：引号字符串、裸 token 或单个括号。
func (p *vdfParser) readRaw() (string, bool) {
	p.skipSpace()
	if p.pos >= len(p.s) {
		return "", false
	}
	c := p.s[p.pos]
	if c == '{' || c == '}' {
		p.pos++
		return string(c), true
	}
	if c == '"' {
		p.pos++
		var b strings.Builder
		for p.pos < len(p.s) {
			ch := p.s[p.pos]
			if ch == '"' {
				p.pos++
				return b.String(), true
			}
			if ch == '\\' && p.pos+1 < len(p.s) {
				p.pos++
				switch p.s[p.pos] {
				case 'n':
					b.WriteByte('\n')
				case 't':
					b.WriteByte('\t')
				case 'r':
					b.WriteByte('\r')
				case '\\':
					b.WriteByte('\\')
				case '"':
					b.WriteByte('"')
				default:
					b.WriteByte(p.s[p.pos])
				}
				p.pos++
				continue
			}
			b.WriteByte(ch)
			p.pos++
		}
		return "", false // 引号未闭合
	}
	start := p.pos
	for p.pos < len(p.s) {
		ch := p.s[p.pos]
		if ch == ' ' || ch == '\t' || ch == '\r' || ch == '\n' || ch == '{' || ch == '}' || ch == '"' {
			break
		}
		p.pos++
	}
	if start == p.pos {
		return "", false
	}
	return string(p.s[start:p.pos]), true
}

func (p *vdfParser) next() (string, bool) {
	if p.hasPending {
		p.hasPending = false
		return p.pending, true
	}
	return p.readRaw()
}

func (p *vdfParser) unread(tok string) {
	p.pending = tok
	p.hasPending = true
}

// ParseVDF 解析 Valve KeyValue 文本格式，返回根节点（根的子节点是顶层键）。
//
// 支持：BOM、引号与裸 token、重复键、// 行注释、\n \t \r \\ \" 转义。
func ParseVDF(data []byte) (*VNode, error) {
	p := &vdfParser{s: data}
	if len(data) >= 3 && data[0] == 0xEF && data[1] == 0xBB && data[2] == 0xBF {
		p.pos = 3
	}
	root := &VNode{}
	stack := []*VNode{root}
	for {
		tok, ok := p.next()
		if !ok {
			break
		}
		switch tok {
		case "}":
			if len(stack) == 1 {
				return nil, fmt.Errorf("%w: 多余的 }", ErrVDF)
			}
			stack = stack[:len(stack)-1]
			continue
		case "{":
			return nil, fmt.Errorf("%w: { 前缺少键", ErrVDF)
		}
		cur := stack[len(stack)-1]
		node := &VNode{Key: tok}
		cur.Children = append(cur.Children, node)

		nt, ok2 := p.next()
		if !ok2 {
			break // 末尾是裸键：当作空值叶子
		}
		switch nt {
		case "{":
			stack = append(stack, node)
		case "}":
			p.unread(nt) // 键没有值：留给外层收尾
		default:
			node.Value = nt
		}
	}
	if len(stack) != 1 {
		return nil, fmt.Errorf("%w: 括号未闭合", ErrVDF)
	}
	return root, nil
}
