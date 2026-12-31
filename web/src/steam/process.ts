/**
 * 本机进程扫描：找出正在运行的 Steam 游戏。
 *
 * ★ 三个平台的实现不同，但**匹配口径统一**：
 *   - 有全路径 → 与安装目录做前缀匹配（路径后必须跟分隔符，
 *     避免 "…/common/cs2old" 命中 "…/common/cs2"）；
 *   - Windows 上 tasklist 只给镜像名 → 用「安装目录里扫到的 exe 名」兜底。
 *
 * 进程枚举只用系统能力，不 spawn 交互式 shell（Windows 的 tasklist
 * 走 windowsHide，不闪黑框）。
 */

import { execFile } from 'node:child_process';
import { readdirSync, readlinkSync, existsSync } from 'node:fs';
import { basename, join } from 'node:path';

import type { SteamLibrary } from './library.ts';

export interface ProcessInfo {
  /** 进程 ID。 */
  pid: number;
  /** 进程名（不含路径）。 */
  name: string;
  /** 完整可执行文件路径；拿不到时为空。 */
  path: string;
}

export interface InstallEntry {
  /** 归一化后的安装目录前缀。 */
  prefix: string;
  /** 应用 ID。 */
  appId: number;
}

export interface InstallIndex {
  /** 安装目录前缀索引。 */
  prefixes: InstallEntry[];
  /** exe 名（小写）→ appid；Windows 上没有全路径时的兜底。 */
  byExeName: Map<string, number>;
}

/** 归一化路径以便跨平台比较：分隔符统一成 /，Windows 下不区分大小写。 */
export function normalizePath(p: string): string {
  const slashed = p.replace(/\\/g, '/');
  return process.platform === 'win32' ? slashed.toLowerCase() : slashed;
}

/** 扫本机正在运行的进程。 */
export async function scanProcesses(): Promise<ProcessInfo[]> {
  if (process.platform === 'win32') return scanWindows();
  if (process.platform === 'linux') return scanLinux();
  if (process.platform === 'darwin') return scanDarwin();
  return [];
}

/** Windows：tasklist 只给镜像名与 PID（没有路径）。 */
function scanWindows(): Promise<ProcessInfo[]> {
  return new Promise((resolve) => {
    execFile(
      'tasklist.exe',
      ['/FO', 'CSV', '/NH'],
      { windowsHide: true, timeout: 8000, maxBuffer: 8 * 1024 * 1024 },
      (err, stdout) => {
        if (err) {
          resolve([]);
          return;
        }
        const out: ProcessInfo[] = [];
        for (const line of stdout.split(/\r?\n/)) {
          if (!line.trim()) continue;
          // "Image Name","PID","Session Name","Session#","Mem Usage"
          const m = /^"([^"]*)","(\d+)"/.exec(line.trim());
          if (!m) continue;
          const name = m[1]!;
          const pid = Number.parseInt(m[2]!, 10);
          if (!Number.isSafeInteger(pid)) continue;
          if (!name.toLowerCase().endsWith('.exe')) continue;
          out.push({ pid, name, path: '' });
        }
        resolve(out);
      },
    );
  });
}

/** Linux：/proc/<pid>/exe 符号链接 → 全路径。 */
function scanLinux(): ProcessInfo[] {
  const out: ProcessInfo[] = [];
  let names: string[];
  try {
    names = readdirSync('/proc');
  } catch {
    return out;
  }
  for (const name of names) {
    const pid = Number.parseInt(name, 10);
    if (!Number.isSafeInteger(pid) || pid <= 0) continue;
    let target: string;
    try {
      target = readlinkSync(join('/proc', name, 'exe'));
    } catch {
      continue; // 权限不足或进程刚退出
    }
    out.push({ pid, name: basename(target), path: target });
  }
  return out;
}

/** macOS：ps 给进程的可执行文件路径。 */
function scanDarwin(): Promise<ProcessInfo[]> {
  return new Promise((resolve) => {
    execFile(
      'ps',
      ['-axo', 'pid=,comm='],
      { timeout: 8000, maxBuffer: 8 * 1024 * 1024 },
      (err, stdout) => {
        if (err) {
          resolve([]);
          return;
        }
        const out: ProcessInfo[] = [];
        for (const line of stdout.split('\n')) {
          const m = /^\s*(\d+)\s+(.+)$/.exec(line);
          if (!m) continue;
          const pid = Number.parseInt(m[1]!, 10);
          const full = m[2]!.trim();
          if (!Number.isSafeInteger(pid) || !full) continue;
          out.push({ pid, name: basename(full), path: full });
        }
        resolve(out);
      },
    );
  });
}

/** 建安装索引：安装目录前缀 + exe 名兜底。 */
export function buildInstallIndex(lib: SteamLibrary): InstallIndex {
  const prefixes: InstallEntry[] = [];
  const byExeName = new Map<string, number>();

  for (const folder of lib.folders) {
    const common = join(folder.path, 'steamapps', 'common');
    for (const [key, m] of Object.entries(lib.installed)) {
      const appId = Number.parseInt(key, 10);
      if (!Number.isSafeInteger(appId)) continue;
      if (m.installDir) {
        prefixes.push({ prefix: normalizePath(join(common, m.installDir)), appId });
      }
      // Windows 上没有全路径，用安装目录里的 exe 名兜底。
      const dir = join(common, m.installDir);
      for (const exe of collectExeNames(dir)) {
        if (!byExeName.has(exe)) byExeName.set(exe, appId);
      }
    }
  }
  return { prefixes, byExeName };
}

/** 收集一个安装目录里的 exe 名（小写）。只看顶层与一层子目录。 */
function collectExeNames(dir: string): string[] {
  const out: string[] = [];
  if (!existsSync(dir)) return out;
  let entries: string[];
  try {
    entries = readdirSync(dir);
  } catch {
    return out;
  }
  const take = (name: string): void => {
    if (name.toLowerCase().endsWith('.exe')) out.push(name.toLowerCase());
  };
  for (const e of entries) {
    take(e);
    if (out.length > 200) return out;
  }
  for (const e of entries) {
    const sub = join(dir, e);
    try {
      if (!readdirSync(sub)) continue;
    } catch {
      continue; // 不是目录
    }
    let subs: string[];
    try {
      subs = readdirSync(sub);
    } catch {
      continue;
    }
    for (const s of subs) {
      take(s);
      if (out.length > 200) return out;
    }
  }
  return out;
}

/** 用进程信息反查 appid；不属于任何 Steam 游戏则返回 null。 */
export function matchGame(index: InstallIndex, p: ProcessInfo): number | null {
  if (p.path) {
    const norm = normalizePath(p.path);
    for (const e of index.prefixes) {
      if (norm.startsWith(e.prefix + '/')) return e.appId;
    }
    return null;
  }
  const hit = index.byExeName.get(p.name.toLowerCase());
  return hit ?? null;
}

/** 找出当前正在运行的游戏（appid → 进程路径）。 */
export function detectRunningGames(index: InstallIndex, procs: ProcessInfo[]): Map<number, string> {
  const out = new Map<number, string>();
  for (const p of procs) {
    const appId = matchGame(index, p);
    if (appId === null) continue;
    if (!out.has(appId)) out.set(appId, p.path || p.name);
  }
  return out;
}
