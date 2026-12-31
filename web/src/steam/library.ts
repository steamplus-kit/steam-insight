/**
 * 本机 Steam 库、账号与游玩记录的解析。
 *
 * ★ 口径与 Go 版（internal/steam/library.go）一致：拿不到就是 null（未知 ≠ 0），
 *   没有数据就报错，不返回 mock。
 */

import { existsSync, readFileSync, readdirSync } from 'node:fs';
import { join } from 'node:path';

import type { VNode } from './vdf.ts';
import { atPath, child, int, parseVDF, path, str } from './vdf.ts';

/** SteamID64 的基数：账号序号 = SteamID64 - 该值。 */
export const STEAMID64_BASE = 76561197960265728n;

export interface LibraryFolder {
  /** 库目录（含 steamapps）。 */
  path: string;
  /** 这个库里登记的 appid。 */
  apps: number[];
}

export interface Account {
  /** 64 位 Steam ID。 */
  steamId64: string;
  /** 登录名。 */
  accountName: string;
  /** 昵称。 */
  personaName: string;
  /** 是否最近使用的账号。 */
  mostRecent: boolean;
  /** 账号序号（userdata 目录名）。 */
  accountId32: string;
}

export interface PlaytimeEntry {
  /** 应用 ID。 */
  appId: number;
  /** 累计时长（分钟）。null = 本机没有这条记录（未知 ≠ 0）。 */
  playtimeMinutes: number | null;
  /** 最后游玩时间（unix 秒）。null = 未知。 */
  lastPlayedUnix: number | null;
}

export interface Manifest {
  /** 应用 ID。 */
  appId: number;
  /** 本机记录的游戏名（英文名）。 */
  name: string;
  /** steamapps/common 下的安装目录名。 */
  installDir: string;
  /** 最后游玩时间（unix 秒）。null = 未知。 */
  lastPlayedUnix: number | null;
  /** 磁盘占用（字节）。0 = 未知。 */
  sizeOnDisk: number;
  /** Steam 的安装状态位。 */
  stateFlags: number;
}

export interface SteamLibrary {
  /** Steam 根目录。 */
  root: string;
  /** 所有库目录。 */
  folders: LibraryFolder[];
  /** 本机登录过的账号。 */
  accounts: Account[];
  /** 最近使用的账号。 */
  active: Account | null;
  /** 已安装游戏的清单。 */
  installed: Record<string, Manifest>;
  /** 当前账号的本机游玩记录。 */
  playtime: Record<string, PlaytimeEntry>;
  /** 所有库登记的 appid。 */
  owned: number[];
  /** 读取过程中的部分失败（某个文件读不到不等于整体失败）。 */
  notes: string[];
}

/** 解析 libraryfolders.vdf。 */
export function parseLibraryFolders(input: string): LibraryFolder[] {
  const root = parseVDF(input);
  const node = child(root, 'libraryfolders');
  if (!node) throw new Error('libraryfolders.vdf 缺少 libraryfolders 节点');

  const out: LibraryFolder[] = [];
  for (const folder of node.children) {
    const p = str(folder, 'path');
    if (!p || !p.trim()) continue;
    const apps: number[] = [];
    const appsNode = child(folder, 'apps');
    if (appsNode) {
      for (const app of appsNode.children) {
        const id = Number.parseInt(app.key, 10);
        if (Number.isSafeInteger(id)) apps.push(id);
      }
    }
    out.push({ path: p.trim(), apps });
  }
  return out;
}

/** 解析 loginusers.vdf。 */
export function parseLoginUsers(input: string): Account[] {
  const root = parseVDF(input);
  const users = child(root, 'users');
  if (!users) throw new Error('loginusers.vdf 缺少 users 节点');

  const out: Account[] = [];
  for (const u of users.children) {
    const id = BigInt(u.key);
    const most = int(u, 'MostRecent');
    const accountId32 = id >= STEAMID64_BASE ? (id - STEAMID64_BASE).toString() : '';
    out.push({
      steamId64: u.key,
      accountName: str(u, 'AccountName') ?? '',
      personaName: str(u, 'PersonaName') ?? '',
      mostRecent: most !== null && most !== 0,
      accountId32,
    });
  }
  return out;
}

/** 解析 localconfig.vdf 的游玩记录。
 *
 * 路径：UserLocalConfigStore → Software → Valve → Steam → apps → <appid> →
 * {Playtime(分钟), LastPlayed(unix 秒)}。
 */
export function parseLocalConfig(input: string): Record<string, PlaytimeEntry> {
  const root = parseVDF(input);
  const apps = path(root, 'UserLocalConfigStore', 'Software', 'Valve', 'Steam', 'apps');
  if (!apps) return {}; // 没有这个节点 = 本机没有记录（不是错误）

  const out: Record<string, PlaytimeEntry> = {};
  for (const app of apps.children) {
    const id = Number.parseInt(app.key, 10);
    if (!Number.isSafeInteger(id)) continue;
    const minutes = int(app, 'Playtime');
    const last = int(app, 'LastPlayed');
    out[app.key] = {
      appId: id,
      playtimeMinutes: minutes,
      lastPlayedUnix: last !== null && last > 0 ? last : null,
    };
  }
  return out;
}

/** 解析 appmanifest_<appid>.acf。 */
export function parseManifest(input: string): Manifest {
  const root = parseVDF(input);
  const state = child(root, 'AppState');
  if (!state) throw new Error('appmanifest 缺少 AppState 节点');
  const last = int(state, 'LastPlayed');
  return {
    appId: int(state, 'appid') ?? 0,
    name: str(state, 'name') ?? '',
    installDir: str(state, 'installdir') ?? '',
    lastPlayedUnix: last !== null && last > 0 ? last : null,
    sizeOnDisk: int(state, 'SizeOnDisk') ?? 0,
    stateFlags: int(state, 'StateFlags') ?? 0,
  };
}

function readIfExists(path: string): string | null {
  try {
    return existsSync(path) ? readFileSync(path, 'utf8') : null;
  } catch {
    return null;
  }
}

/** 读取 Steam 根目录下的整体快照。 */
export function loadLibrary(root: string): SteamLibrary {
  const lib: SteamLibrary = {
    root,
    folders: [],
    accounts: [],
    active: null,
    installed: {},
    playtime: {},
    owned: [],
    notes: [],
  };

  const foldersRaw = readIfExists(join(root, 'config', 'libraryfolders.vdf'));
  if (foldersRaw === null) {
    lib.notes.push('读不到 config/libraryfolders.vdf');
  } else {
    try {
      lib.folders = parseLibraryFolders(foldersRaw);
    } catch (e) {
      lib.notes.push(`libraryfolders.vdf: ${(e as Error).message}`);
    }
  }

  const owned = new Set<number>();
  for (const f of lib.folders) for (const a of f.apps) owned.add(a);
  lib.owned = [...owned].sort((a, b) => a - b);

  const usersRaw = readIfExists(join(root, 'config', 'loginusers.vdf'));
  if (usersRaw === null) {
    lib.notes.push('读不到 config/loginusers.vdf');
  } else {
    try {
      lib.accounts = parseLoginUsers(usersRaw);
      lib.active = lib.accounts.find((a) => a.mostRecent) ?? lib.accounts[0] ?? null;
    } catch (e) {
      lib.notes.push(`loginusers.vdf: ${(e as Error).message}`);
    }
  }

  // 每个库目录下的 appmanifest_*.acf = 已安装的游戏。
  for (const folder of lib.folders) {
    const appsDir = join(folder.path, 'steamapps');
    let names: string[];
    try {
      names = readdirSync(appsDir);
    } catch {
      continue;
    }
    for (const name of names) {
      if (!name.startsWith('appmanifest_') || !name.endsWith('.acf')) continue;
      const raw = readIfExists(join(appsDir, name));
      if (raw === null) continue;
      try {
        const m = parseManifest(raw);
        if (!m.appId) {
          const id = Number.parseInt(name.slice('appmanifest_'.length, -'.acf'.length), 10);
          m.appId = Number.isSafeInteger(id) ? id : 0;
        }
        if (m.appId) lib.installed[String(m.appId)] = m;
      } catch (e) {
        lib.notes.push(`${name}: ${(e as Error).message}`);
      }
    }
  }

  // 当前账号的 localconfig.vdf = 本机游玩记录。
  if (lib.active?.accountId32) {
    const lc = readIfExists(
      join(root, 'userdata', lib.active.accountId32, 'config', 'localconfig.vdf'),
    );
    if (lc === null) {
      lib.notes.push('读不到 userdata 下的 localconfig.vdf');
    } else {
      try {
        lib.playtime = parseLocalConfig(lc);
      } catch (e) {
        lib.notes.push(`localconfig.vdf: ${(e as Error).message}`);
      }
    }
  }

  return lib;
}

/** 按点号路径从 VDF 树取值（测试与诊断用）。 */
export function lookup(root: VNode | null, dotPath: string): VNode | null {
  return atPath(root, dotPath);
}
