/**
 * Valve KeyValue 文本格式（VDF）解析。
 *
 * ★ 与 Go 版（internal/steam/vdf.go）**逐条对齐**：同一份共享向量
 *   （contracts/steam-cases.json）两侧都要跑 —— 口径改了一边没改另一边，
 *   门禁立刻变红。
 *
 * 支持：BOM、引号与裸 token、重复键、// 行注释、\n \t \r \\ \" 转义。
 */

export interface VNode {
  /** 键；根节点的键为空。 */
  key: string;
  /** 值；分支节点为空。 */
  value: string;
  /** 子节点。 */
  children: VNode[];
}

/** 解析失败时抛出的错误。 */
export class VDFError extends Error {}

class Scanner {
  private pos = 0;
  private pending: string | null = null;
  private readonly s: string;

  constructor(s: string) {
    this.s = s;
  }

  private skipSpace(): void {
    for (;;) {
      if (this.pos >= this.s.length) return;
      const c = this.s[this.pos]!;
      if (c === ' ' || c === '\t' || c === '\r' || c === '\n') {
        this.pos++;
        continue;
      }
      if (c === '/' && this.s[this.pos + 1] === '/') {
        // 行注释：跳到行尾。
        while (this.pos < this.s.length && this.s[this.pos] !== '\n') this.pos++;
        continue;
      }
      return;
    }
  }

  /** 读一个 token：引号字符串、裸 token 或单个括号。引号未闭合返回 null。 */
  private readRaw(): string | null {
    this.skipSpace();
    if (this.pos >= this.s.length) return null;
    const c = this.s[this.pos]!;
    if (c === '{' || c === '}') {
      this.pos++;
      return c;
    }
    if (c === '"') {
      this.pos++;
      let out = '';
      while (this.pos < this.s.length) {
        const ch = this.s[this.pos]!;
        if (ch === '"') {
          this.pos++;
          return out;
        }
        if (ch === '\\' && this.pos + 1 < this.s.length) {
          this.pos++;
          const e = this.s[this.pos]!;
          switch (e) {
            case 'n':
              out += '\n';
              break;
            case 't':
              out += '\t';
              break;
            case 'r':
              out += '\r';
              break;
            case '\\':
              out += '\\';
              break;
            case '"':
              out += '"';
              break;
            default:
              out += e;
          }
          this.pos++;
          continue;
        }
        out += ch;
        this.pos++;
      }
      return null; // 引号未闭合
    }
    const start = this.pos;
    while (this.pos < this.s.length) {
      const ch = this.s[this.pos]!;
      if (ch === ' ' || ch === '\t' || ch === '\r' || ch === '\n' || ch === '{' || ch === '}' || ch === '"') break;
      this.pos++;
    }
    if (start === this.pos) return null;
    return this.s.slice(start, this.pos);
  }

  next(): string | null {
    if (this.pending !== null) {
      const p = this.pending;
      this.pending = null;
      return p;
    }
    return this.readRaw();
  }

  unread(tok: string): void {
    this.pending = tok;
  }
}

/** 解析 VDF 文本，返回根节点（根的子节点是顶层键）。 */
export function parseVDF(input: string): VNode {
  // 去 BOM（Go 版同样处理）。
  const s = input.charCodeAt(0) === 0xfeff ? input.slice(1) : input;
  const sc = new Scanner(s);
  const root: VNode = { key: '', value: '', children: [] };
  const stack: VNode[] = [root];

  for (;;) {
    const tok = sc.next();
    if (tok === null) break;
    if (tok === '}') {
      if (stack.length === 1) throw new VDFError('VDF 解析失败: 多余的 }');
      stack.pop();
      continue;
    }
    if (tok === '{') throw new VDFError('VDF 解析失败: { 前缺少键');

    const cur = stack[stack.length - 1]!;
    const node: VNode = { key: tok, value: '', children: [] };
    cur.children.push(node);

    const nt = sc.next();
    if (nt === null) break; // 末尾是裸键：当作空值叶子
    if (nt === '{') {
      stack.push(node);
    } else if (nt === '}') {
      sc.unread(nt); // 键没有值：留给外层收尾
    } else {
      node.value = nt;
    }
  }

  if (stack.length !== 1) throw new VDFError('VDF 解析失败: 括号未闭合');
  return root;
}

/** 取第一个同名的子节点；没有则返回 null。 */
export function child(node: VNode | null, key: string): VNode | null {
  if (!node) return null;
  return node.children.find((c) => c.key === key) ?? null;
}

/** 取所有同名的子节点（VDF 允许重复键）。 */
export function childAll(node: VNode | null, key: string): VNode[] {
  if (!node) return [];
  return node.children.filter((c) => c.key === key);
}

/** 按路径逐级取节点；任一级缺失则返回 null。 */
export function path(node: VNode | null, ...keys: string[]): VNode | null {
  let cur = node;
  for (const k of keys) {
    cur = child(cur, k);
    if (!cur) return null;
  }
  return cur;
}

/** 取子节点的字符串值。 */
export function str(node: VNode | null, key: string): string | null {
  const c = child(node, key);
  return c ? c.value : null;
}

/** 取子节点的整数（十进制）；没有或不是数字则返回 null。 */
export function int(node: VNode | null, key: string): number | null {
  const s = str(node, key);
  if (s === null) return null;
  const t = s.trim();
  if (!/^\d+$/.test(t)) return null;
  const n = Number.parseInt(t, 10);
  return Number.isSafeInteger(n) ? n : null;
}

/** 按点号路径取值（"libraryfolders/0/path"）。
 *
 * 段尾可带 [n]（1 基）表示同名键的第 n 个 —— VDF 允许重复键。
 */
export function atPath(root: VNode | null, dotPath: string): VNode | null {
  let cur = root;
  for (const seg of dotPath.split('/')) {
    if (!cur) return null;
    const m = /^([^[]*)(?:\[(\d+)\])?$/.exec(seg);
    if (!m) return null;
    const key = m[1]!;
    const occ = m[2] ? Number.parseInt(m[2], 10) : 1;
    const matches = childAll(cur, key);
    if (occ < 1 || occ > matches.length) return null;
    cur = matches[occ - 1]!;
  }
  return cur;
}
