/**
 * 跨平台 Steam 根目录探测。
 *
 * 顺序：STEAM_ROOT 环境变量 → 平台注册表/默认路径 → 用户目录下的常见位置。
 * 判据是「目录里同时有 steamapps 与 userdata」，只看目录存在不算数。
 */

import { execFile } from 'node:child_process';
import { existsSync, statSync } from 'node:fs';
import { homedir } from 'node:os';
import { join } from 'node:path';

export interface SteamRoot {
  /** Steam 根目录（含 steamapps / userdata 的那一层）。 */
  path: string;
  /** 来源：env / registry / platform / user。 */
  source: string;
}

/** 没找到 Steam 根时抛出的错误。 */
export class SteamRootNotFoundError extends Error {
  readonly checked: string[];

  constructor(checked: string[]) {
    super(
      checked.length > 0
        ? `没有找到 Steam 根目录（试过 ${checked.join('、')}）`
        : '没有找到 Steam 根目录',
    );
    this.checked = checked;
  }
}

/** 探测 Steam 根目录。 */
export async function detectSteamRoot(env: NodeJS.ProcessEnv = process.env): Promise<SteamRoot> {
  const checked: string[] = [];

  const envRoot = (env.STEAM_ROOT ?? '').trim();
  if (envRoot) {
    checked.push(envRoot);
    if (await looksLikeRoot(envRoot)) return { path: envRoot, source: 'env' };
  }

  for (const p of await platformRoots()) {
    checked.push(p);
    if (await looksLikeRoot(p)) return { path: p, source: process.platform === 'win32' ? 'registry' : 'platform' };
  }

  for (const p of userRoots()) {
    checked.push(p);
    if (await looksLikeRoot(p)) return { path: p, source: 'user' };
  }

  throw new SteamRootNotFoundError(checked);
}

/** 判断一个目录是不是 Steam 根（steamapps 与 userdata 都在）。 */
export async function looksLikeRoot(path: string): Promise<boolean> {
  if (!path.trim()) return false;
  const apps = join(path, 'steamapps');
  const user = join(path, 'userdata');
  try {
    if (!statSync(apps).isDirectory()) return false;
    if (!statSync(user).isDirectory()) return false;
  } catch {
    return false;
  }
  return true;
}

/** 用户目录下的常见 Steam 位置（按可信度排序）。 */
export function userRoots(): string[] {
  const home = homedir();
  if (!home) return [];
  return [
    join(home, '.steam', 'steam'),
    join(home, '.local', 'share', 'Steam'),
    join(home, '.var', 'app', 'com.valvesoftware.Steam', '.local', 'share', 'Steam'),
    join(home, 'Library', 'Application Support', 'Steam'),
  ];
}

/** 平台特有的 Steam 位置（按可信度排序）。 */
export async function platformRoots(): Promise<string[]> {
  if (process.platform === 'win32') {
    const out: string[] = [];
    for (const [key, name] of [
      ['HKCU\\Software\\Valve\\Steam', 'SteamPath'],
      ['HKLM\\SOFTWARE\\WOW6432Node\\Valve\\Steam', 'InstallPath'],
      ['HKLM\\SOFTWARE\\Valve\\Steam', 'InstallPath'],
    ] as const) {
      const v = await readRegistryString(key, name);
      if (v) out.push(v);
    }
    out.push('C:\\Program Files (x86)\\Steam', 'C:\\Program Files\\Steam');
    return out;
  }
  if (process.platform === 'darwin') {
    return ['/Applications/Steam.app/Contents/MacOS', '/Applications/Steam.app'];
  }
  if (process.platform === 'linux') {
    const home = homedir();
    const out: string[] = [];
    if (home) {
      out.push(
        join(home, '.local', 'share', 'Steam'),
        join(home, '.var', 'app', 'com.valvesoftware.Steam', '.local', 'share', 'Steam'),
        join(home, '.steam', 'steam'),
        join(home, 'snap', 'steam', 'common', '.local', 'share', 'Steam'),
      );
    }
    out.push('/usr/local/share/Steam', '/usr/share/Steam');
    return out;
  }
  return [];
}

/**
 * 读注册表里的字符串值；读不到返回空串。
 *
 * 用 `reg.exe query` —— Node 没有内建的注册表访问。
 * ★ `windowsHide: true`：GUI 进程不能闪黑框（AGENTS.md 同一条纪律）。
 */
export function readRegistryString(keyPath: string, valueName: string): Promise<string> {
  if (process.platform !== 'win32') return Promise.resolve('');
  return new Promise((resolve) => {
    try {
      execFile(
        'reg.exe',
        ['query', keyPath, '/v', valueName],
        { windowsHide: true, timeout: 5000 },
        (err, stdout) => {
          if (err) {
            resolve('');
            return;
          }
          const m = /REG_SZ\s+(.+)\r?$/m.exec(stdout);
          resolve(m ? m[1]!.trim() : '');
        },
      );
    } catch {
      resolve('');
    }
  });
}

/** 目录是否存在。 */
export function dirExists(path: string): boolean {
  try {
    return existsSync(path) && statSync(path).isDirectory();
  } catch {
    return false;
  }
}
