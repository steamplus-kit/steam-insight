/**
 * 应用引擎：把本机文件、Steam Web API、会话追踪、好友监控串起来，
 * 并在数据变化时通知订阅者（SSE 实时流用）。
 */

import { EventEmitter } from 'node:events';
import { readFileSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';

import type { Merged, Summary } from './analytics/index.ts';
import {
  aggregate,
  heatmap,
  hourHistogram,
  merge,
  monthly,
  rank,
  summarize,
  weekly,
} from './analytics/index.ts';
import type { FriendEvent, FriendSnapshot } from './friends/tracker.ts';
import { FriendTracker, clampInterval, pollIntervalMs } from './friends/tracker.ts';
import type { ServerConfig } from './config.ts';
import type { Session } from './session.ts';
import { sessionMinutes } from './session.ts';
import type { SteamLibrary } from './steam/library.ts';
import { loadLibrary } from './steam/library.ts';
import { detectSteamRoot } from './steam/paths.ts';
import type { InstallIndex } from './steam/process.ts';
import { buildInstallIndex, detectRunningGames, scanProcesses } from './steam/process.ts';
import type { OwnedGame } from './steamapi/client.ts';
import { SteamApi } from './steamapi/client.ts';
import type { TrackedFriend, PublicSettings } from './store.ts';
import { Store, publicSettings } from './store.ts';

/** 引擎对外暴露的状态快照。 */
export interface EngineState {
  steamRoot: string | null;
  steamRootSource: string;
  steamRootError: string | null;
  library: SteamLibrary | null;
  cloud: OwnedGame[];
  cloudError: string | null;
  sessions: Session[];
  /** settings 是给界面看的设置（**不含 API Key**）。 */
  settings: PublicSettings;
  friends: TrackedFriend[];
  friendStates: Record<string, FriendSnapshot>;
  events: FriendEvent[];
  /** 正在运行的游戏：appid → 进程路径。 */
  current: Record<number, string>;
  merged: Merged[];
  summary: Summary;
  daily: ReturnType<typeof aggregate>;
  heat: Record<string, number>;
  hours: number[];
  rank: ReturnType<typeof rank>;
  monthly: ReturnType<typeof monthly>;
  weekly: ReturnType<typeof weekly>;
  lastScan: number;
  updatedAt: number;
}

/** 本机会话追踪器（一局游戏只有一个所有者）。 */
class SessionTracker {
  private readonly open = new Map<number, number>();
  private minMinutes: number;

  constructor(minMinutes: number) {
    this.minMinutes = minMinutes;
  }

  setMinMinutes(v: number): void {
    this.minMinutes = v;
  }

  openSessions(): Record<number, number> {
    return Object.fromEntries(this.open);
  }

  restore(open: Record<number, number>): void {
    this.open.clear();
    for (const [k, v] of Object.entries(open ?? {})) {
      const id = Number.parseInt(k, 10);
      if (Number.isSafeInteger(id)) this.open.set(id, v);
    }
  }

  /** 比对当前在跑什么，产出已结束的会话。 */
  observe(now: number, running: Map<number, string>): Session[] {
    const closed: Session[] = [];
    for (const [appId, start] of [...this.open]) {
      if (running.has(appId)) continue;
      this.open.delete(appId);
      if (Math.floor((now - start) / 60_000) < this.minMinutes) continue;
      closed.push({ appId, start, end: now, source: 'process' });
    }
    for (const appId of running.keys()) {
      if (!this.open.has(appId)) this.open.set(appId, now);
    }
    closed.sort((a, b) => b.start - a.start);
    return closed;
  }
}

export class Engine extends EventEmitter {
  store: Store;
  private cfg: ServerConfig;
  private api: SteamApi | null = null;

  private library: SteamLibrary | null = null;
  private installIndex: InstallIndex = { prefixes: [], byExeName: new Map() };
  private cloud: OwnedGame[] = [];
  private cloudError: string | null = null;
  private sessions: Session[] = [];
  private friends: TrackedFriend[] = [];
  private events: FriendEvent[] = [];
  private friendStates: Record<string, FriendSnapshot> = {};
  private current: Record<number, string> = {};
  private steamRoot: string | null = null;
  private steamRootSource = '';
  private steamRootError: string | null = null;
  private lastScan = 0;

  private readonly sessionTracker = new SessionTracker(1);
  private readonly friendTracker = new FriendTracker();
  private readonly nextPoll = new Map<string, number>();
  private timers: NodeJS.Timeout[] = [];

  constructor(cfg: ServerConfig) {
    super();
    this.cfg = cfg;
    this.store = new Store(cfg.dataDir);
    this.restore();
  }

  /** 载入磁盘上的数据。 */
  private restore(): void {
    const s = this.store.loadSettings();
    this.sessions = this.store.loadSessions();
    this.friends = this.store.loadFriends();
    this.events = this.store.loadEvents();
    this.friendTracker.load(this.store.loadTrackerStates());
    this.sessionTracker.setMinMinutes(s.minSessionMinutes);
    this.sessionTracker.restore(
      JSON.parse(readTextSafe(join(this.cfg.dataDir, 'open-sessions.json')) || '{}') as Record<
        number,
        number
      >,
    );
  }

  /** 应用配置（改设置后调用）。 */
  applyConfig(cfg: ServerConfig): void {
    this.cfg = cfg;
    this.store = new Store(cfg.dataDir);
    this.restore();
    this.api = this.buildApi();
  }

  /** 当前配置。 */
  get config(): ServerConfig {
    return this.cfg;
  }

  /** 启动：读本机数据 + 起轮询循环。 */
  async start(): Promise<void> {
    this.api = this.buildApi();
    await this.refreshLocal();
    void this.refreshCloud();
    this.startTimers();
    this.emit('update');
  }

  /**
   * 合成的 API Key：设置里填的优先，其次环境变量里的。
   *
   * ★ 用户明确点过「清除」就两个都不用。
   */
  effectiveApiKey(): string {
    const s = this.store.loadSettings();
    if (s.apiKeyCleared) return '';
    return s.apiKey.trim() || this.cfg.apiKey.trim();
  }

  /** 按当前配置造一个 API 客户端（没有 Key 就返回 null）。 */
  private buildApi(): SteamApi | null {
    const key = this.effectiveApiKey();
    return key ? new SteamApi({ apiKey: key }) : null;
  }

  /** 停掉循环。 */
  stop(): void {
    for (const t of this.timers) clearInterval(t);
    this.timers = [];
  }

  private startTimers(): void {
    this.stop();
    const sessionMs = Math.max(5, this.cfg.pollSeconds) * 1000;
    const friendMs = Math.max(30, this.cfg.friendPollSeconds) * 1000;

    this.timers.push(
      setInterval(() => {
        void this.pollSessions();
      }, sessionMs),
    );
    this.timers.push(
      setInterval(() => {
        void this.pollFriends();
      }, friendMs),
    );
    // 首次也跑一轮好友（不等第一个周期）。
    setTimeout(() => {
      void this.pollFriends();
    }, 1500);
  }

  /** 重新读本机 Steam 数据。 */
  async refreshLocal(): Promise<void> {
    try {
      let root = this.cfg.steamRoot;
      let source = 'manual';
      if (!root) {
        const r = await detectSteamRoot();
        root = r.path;
        source = r.source;
      }
      this.steamRoot = root;
      this.steamRootSource = source;
      this.steamRootError = null;
      this.library = loadLibrary(root);
      this.installIndex = buildInstallIndex(this.library);
    } catch (e) {
      this.steamRootError = (e as Error).message;
      this.library = null;
    }
    this.emit('update');
  }

  /** 重新拉云端时长。 */
  async refreshCloud(): Promise<void> {
    const api = this.api;
    const steamId = this.activeSteamId();
    if (!api || !steamId) {
      this.cloud = [];
      this.cloudError = api ? null : '没有配置 Steam Web API Key';
      this.emit('update');
      return;
    }
    try {
      this.cloud = await api.ownedGames(steamId);
      this.cloudError = null;
      // 记住游戏名，好友动态里能显示。
      for (const g of this.cloud) this.friendTracker.setName(g.appId, g.name);
    } catch (e) {
      this.cloudError = (e as Error).message;
    }
    this.emit('update');
  }

  /** 扫一次进程，结算会话。 */
  async pollSessions(): Promise<void> {
    if (!this.library) {
      await this.refreshLocal();
      if (!this.library) return;
    }
    const procs = await scanProcesses();
    const running = detectRunningGames(this.installIndex, procs);
    const now = Date.now();
    const closed = this.sessionTracker.observe(now, running);
    for (const s of closed) this.store.appendSession(s);
    if (closed.length) {
      this.sessions = this.store.loadSessions();
      this.store.saveSettings(this.store.loadSettings()); // 保持设置文件存在
    }
    this.current = Object.fromEntries(running);
    this.lastScan = now;
    writeTextSafe(
      join(this.cfg.dataDir, 'open-sessions.json'),
      JSON.stringify(this.sessionTracker.openSessions()),
    );
    this.emit('update');
  }

  /** 轮询好友状态，产出动态。 */
  async pollFriends(): Promise<void> {
    if (!this.cfg.friendMonitor) return;
    const api = this.api;
    const tracked = this.friends.filter((f) => f.tracked);
    if (!api || tracked.length === 0) return;

    const now = Date.now();
    const due = tracked.filter((f) => {
      const next = this.nextPoll.get(f.steamId64);
      return next === undefined || next <= now;
    });
    if (due.length === 0) return;

    let players;
    try {
      players = await api.playerSummaries(due.map((f) => f.steamId64));
    } catch {
      return; // 网络失败 ≠ 没有动态
    }

    const snapshots: FriendSnapshot[] = players.map((p) => ({
      steamId64: p.steamId64,
      personaName: p.personaName,
      avatarUrl: p.avatarFullUrl || p.avatarUrl,
      online: p.personaState !== 0,
      gameId: Number.parseInt(p.gameId, 10) || 0,
      gameName: p.gameId ? this.friendTracker.name(Number.parseInt(p.gameId, 10)) : '',
      lastLogoff: p.lastLogoff,
    }));

    const events = this.friendTracker.observe(now, snapshots);
    if (events.length) {
      this.store.appendEvents(events);
      this.events = this.store.loadEvents();
    }
    this.store.saveTrackerStates(this.friendTracker.snapshot());

    for (const s of snapshots) {
      this.friendStates[s.steamId64] = s;
      const next = now + clampInterval(pollIntervalMs(s, now));
      this.nextPoll.set(s.steamId64, next);
    }
    this.emit('update');
  }

  /** 当前正在玩的账号。 */
  private activeSteamId(): string {
    const s = this.store.loadSettings();
    if (s.accountId64) return s.accountId64;
    return this.library?.active?.steamId64 ?? '';
  }

  /** 把一个账号加入监控名单。 */
  addFriend(steamId64: string, note: string): void {
    const id = steamId64.trim();
    if (!id) throw new Error('SteamID64 不能为空');
    const list = [...this.friends];
    const hit = list.find((f) => f.steamId64 === id);
    if (hit) {
      hit.note = note.trim();
      hit.tracked = true;
    } else {
      list.push({ steamId64: id, note: note.trim(), tracked: true, addedAt: Date.now() });
    }
    this.friends = list;
    this.store.saveFriends(list);
    this.emit('update');
  }

  /** 移出监控名单。 */
  removeFriend(steamId64: string): void {
    this.friends = this.friends.filter((f) => f.steamId64 !== steamId64);
    this.store.saveFriends(this.friends);
    this.emit('update');
  }

  /** 开关某个账号的监控。 */
  setFriendTracked(steamId64: string, tracked: boolean): void {
    for (const f of this.friends) if (f.steamId64 === steamId64) f.tracked = tracked;
    this.store.saveFriends(this.friends);
    this.emit('update');
  }

  /** 从 Steam 好友列表导入（默认不监控）。 */
  async importSteamFriends(): Promise<number> {
    const api = this.api;
    const steamId = this.activeSteamId();
    if (!api) throw new Error('还没有配置 Steam Web API Key');
    if (!steamId) throw new Error('还没有选中 Steam 账号');

    const remote = await api.friends(steamId);
    const known = new Set(this.friends.map((f) => f.steamId64));
    let added = 0;
    for (const r of remote) {
      if (!r.steamId64 || known.has(r.steamId64)) continue;
      this.friends.push({ steamId64: r.steamId64, note: '', tracked: false, addedAt: Date.now() });
      known.add(r.steamId64);
      added++;
    }
    this.store.saveFriends(this.friends);
    this.emit('update');
    return added;
  }

  /** 删除一条会话。 */
  deleteSession(index: number): void {
    if (index < 0 || index >= this.sessions.length) throw new Error('会话序号越界');
    this.sessions.splice(index, 1);
    this.store.replaceSessions(this.sessions);
    this.emit('update');
  }

  /** 清空全部会话。 */
  clearSessions(): void {
    this.sessions = [];
    this.store.replaceSessions([]);
    this.emit('update');
  }

  /** 状态快照（给 API 与 SSE 用）。 */
  state(): EngineState {
    const merged = merge(this.sessions, this.cloud, this.library ?? emptyLibrary());
    return {
      steamRoot: this.steamRoot,
      steamRootSource: this.steamRootSource,
      steamRootError: this.steamRootError,
      library: this.library,
      cloud: this.cloud,
      cloudError: this.cloudError,
      sessions: this.sessions,
      settings: publicSettings(this.store.loadSettings(), this.effectiveApiKey()),
      friends: this.friends,
      friendStates: this.friendStates,
      events: this.events,
      current: this.current,
      merged,
      summary: summarize(merged),
      daily: aggregate(this.sessions, this.cfg.timeZone || undefined),
      heat: heatmap(this.sessions, this.cfg.timeZone || undefined),
      hours: hourHistogram(this.sessions, this.cfg.timeZone || undefined),
      rank: rank(this.sessions),
      monthly: monthly(this.sessions, this.cfg.timeZone || undefined),
      weekly: weekly(this.sessions, this.cfg.timeZone || undefined),
      lastScan: this.lastScan,
      updatedAt: Date.now(),
    };
  }
}

function emptyLibrary(): SteamLibrary {
  return {
    root: '',
    folders: [],
    accounts: [],
    active: null,
    installed: {},
    playtime: {},
    owned: [],
    notes: [],
  };
}

function joinPath(...parts: string[]): string {
  return join(...parts);
}

function readTextSafe(p: string): string {
  try {
    return readFileSync(p, 'utf8');
  } catch {
    return '';
  }
}

function writeTextSafe(p: string, text: string): void {
  try {
    writeFileSync(p, text, { mode: 0o600 });
  } catch {
    /* 存不下就算了 */
  }
}
