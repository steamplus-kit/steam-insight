/**
 * 好友动态的会话状态机。
 *
 * ★ 与 Go 版（internal/friends/tracker.go）**逐条对齐**（同一套语义）：
 *   - 一局游戏只有一个所有者：切到另一款游戏立即结算上一局；
 *   - 同一游戏在确认窗内「假退出」不推结束事件；
 *   - 下线也要过确认窗，窗内重新上线不算下线；
 *   - 第一次见到只建基线，不发事件（重启后不重复播报陈旧变化）。
 *
 * 纯函数层：不读文件、不出网、不碰 goroutine。
 */

export type EventKind = 'online' | 'offline' | 'game_start' | 'game_stop';

export interface FriendEvent {
  kind: EventKind;
  steamId64: string;
  personaName: string;
  appId: number;
  gameName: string;
  /** 发生时刻（unix 毫秒）。 */
  at: number;
  /** 这一局的时长（毫秒）；只有结束时才有。 */
  durationMs: number;
  /** 这一局的时长（分钟）；只有结束时才有。 */
  minutes: number;
}

export interface FriendSnapshot {
  steamId64: string;
  personaName: string;
  avatarUrl: string;
  online: boolean;
  /** 正在玩的 appid（0 = 没在玩）。 */
  gameId: number;
  gameName: string;
  lastLogoff: number;
}

export interface PendingQuit {
  game: number;
  gameName: string;
  since: number;
  gameSince: number;
}

export interface PendingOffline {
  since: number;
  onlineSince: number;
}

export interface TrackerState {
  known: boolean;
  online: boolean;
  game: number;
  inGame: boolean;
  gameSince: number;
  onlineSince: number;
  personaName: string;
  avatarUrl: string;
  lastLogoff: number;
  pendingQuit: PendingQuit | null;
  pendingOffline: PendingOffline | null;
}

/** 「假退出」的确认窗。 */
export const DEFAULT_QUIT_WINDOW_MS = 180_000;
/** 下线的确认窗。 */
export const DEFAULT_OFFLINE_WINDOW_MS = 180_000;

export class FriendTracker {
  private readonly states = new Map<string, TrackerState>();
  private readonly names = new Map<number, string>();
  private readonly quitWindowMs: number;
  private readonly offlineWindowMs: number;

  constructor(quitWindowMs: number = DEFAULT_QUIT_WINDOW_MS, offlineWindowMs: number = DEFAULT_OFFLINE_WINDOW_MS) {
    this.quitWindowMs = quitWindowMs;
    this.offlineWindowMs = offlineWindowMs;
  }

  /** 载入上次的状态机快照。 */
  load(states: Record<string, TrackerState>): void {
    for (const [id, st] of Object.entries(states ?? {})) this.states.set(id, st);
  }

  /** 导出状态机快照。 */
  snapshot(): Record<string, TrackerState> {
    const out: Record<string, TrackerState> = {};
    for (const [id, st] of this.states) out[id] = st;
    return out;
  }

  /** 记住一个游戏名。 */
  setName(appId: number, name: string): void {
    if (appId && name) this.names.set(appId, name);
  }

  /** 取游戏名。 */
  name(appId: number): string {
    return this.names.get(appId) ?? '';
  }

  /** 某账号的状态机。 */
  state(steamId64: string): TrackerState | undefined {
    return this.states.get(steamId64);
  }

  /** 比对一轮观测，返回这一轮产生的动态。 */
  observe(now: number, snapshots: FriendSnapshot[]): FriendEvent[] {
    const events: FriendEvent[] = [];
    for (const snap of snapshots) {
      if (!snap.steamId64) continue;
      events.push(...this.observeOne(now, snap));
    }
    return events;
  }

  private observeOne(now: number, snap: FriendSnapshot): FriendEvent[] {
    const events: FriendEvent[] = [];
    let st = this.states.get(snap.steamId64);
    if (!st) {
      st = emptyState();
      this.states.set(snap.steamId64, st);
    }

    if (snap.personaName) st.personaName = snap.personaName;
    if (snap.avatarUrl) st.avatarUrl = snap.avatarUrl;
    if (snap.lastLogoff) st.lastLogoff = snap.lastLogoff;

    // ── 第一次见到：只建基线 ──
    if (!st.known) {
      st.known = true;
      st.online = snap.online;
      st.game = snap.gameId;
      st.inGame = snap.gameId > 0;
      if (snap.gameId > 0) {
        st.gameSince = now;
        if (snap.gameName) this.setName(snap.gameId, snap.gameName);
      }
      if (snap.online) st.onlineSince = now;
      return events;
    }

    // ── 待确认的退出 ──
    if (st.pendingQuit) {
      const pq = st.pendingQuit;
      if (snap.gameId === pq.game) {
        // 同一局又出现了 → 假退出，取消确认，不发事件。
        st.pendingQuit = null;
        st.inGame = true;
      } else if (snap.gameId > 0) {
        // 换成了另一款游戏 → 立即结算上一局，不等确认窗。
        events.push(this.stopEvent(st, snap.steamId64, pq.game, pq.gameName, now));
        st.pendingQuit = null;
        st.inGame = false;
        st.gameSince = 0;
      } else if (now - pq.since >= this.quitWindowMs) {
        // 确认退出 → 结算这一局。
        events.push(this.stopEvent(st, snap.steamId64, pq.game, pq.gameName, now));
        st.pendingQuit = null;
        st.inGame = false;
        st.gameSince = 0;
      }
    }

    // ── 待确认的下线 ──
    if (st.pendingOffline) {
      const po = st.pendingOffline;
      if (snap.online) {
        st.pendingOffline = null;
      } else if (now - po.since >= this.offlineWindowMs) {
        events.push({
          kind: 'offline',
          steamId64: snap.steamId64,
          personaName: st.personaName,
          appId: 0,
          gameName: '',
          at: now,
          durationMs: Math.max(0, now - po.onlineSince),
          minutes: Math.floor(Math.max(0, now - po.onlineSince) / 60_000),
        });
        st.pendingOffline = null;
        st.online = false;
      }
    }

    // ── 在线状态 ──
    if (snap.online && !st.online) {
      st.online = true;
      st.onlineSince = now;
      events.push({
        kind: 'online',
        steamId64: snap.steamId64,
        personaName: st.personaName,
        appId: 0,
        gameName: '',
        at: now,
        durationMs: 0,
        minutes: 0,
      });
    } else if (!snap.online && st.online && !st.pendingOffline) {
      st.pendingOffline = { since: now, onlineSince: st.onlineSince };
    }

    // ── 游戏状态 ──
    if (snap.gameId > 0) {
      if (snap.gameName) this.setName(snap.gameId, snap.gameName);
      if (!st.inGame) {
        st.gameSince = now;
        st.game = snap.gameId;
        st.inGame = true;
        events.push(this.startEvent(st, snap.steamId64, snap.gameId, snap.gameName, now));
      } else if (st.game !== snap.gameId) {
        // 切换游戏：立即结算上一局，再开新的一局。
        events.push(this.stopEvent(st, snap.steamId64, st.game, this.name(st.game), now));
        st.gameSince = now;
        st.game = snap.gameId;
        events.push(this.startEvent(st, snap.steamId64, snap.gameId, snap.gameName, now));
      }
    } else if (st.inGame) {
      // 游戏没了 → 进入待确认（确认窗内又出现就不算退出）。
      st.pendingQuit = {
        game: st.game,
        gameName: this.name(st.game),
        since: now,
        gameSince: st.gameSince,
      };
      st.inGame = false;
    }

    return events;
  }

  private startEvent(
    st: TrackerState,
    steamId64: string,
    appId: number,
    gameName: string,
    now: number,
  ): FriendEvent {
    return {
      kind: 'game_start',
      steamId64,
      personaName: st.personaName,
      appId,
      gameName: gameName || this.name(appId),
      at: now,
      durationMs: 0,
      minutes: 0,
    };
  }

  private stopEvent(
    st: TrackerState,
    steamId64: string,
    appId: number,
    gameName: string,
    now: number,
  ): FriendEvent {
    const since = st.pendingQuit && st.pendingQuit.gameSince ? st.pendingQuit.gameSince : st.gameSince;
    const dur = Math.max(0, now - since);
    return {
      kind: 'game_stop',
      steamId64,
      personaName: st.personaName,
      appId,
      gameName: gameName || this.name(appId),
      at: now,
      durationMs: dur,
      minutes: Math.floor(dur / 60_000),
    };
  }
}

function emptyState(): TrackerState {
  return {
    known: false,
    online: false,
    game: 0,
    inGame: false,
    gameSince: 0,
    onlineSince: 0,
    personaName: '',
    avatarUrl: '',
    lastLogoff: 0,
    pendingQuit: null,
    pendingOffline: null,
  };
}

/**
 * 建议的下次轮询间隔（智能轮询）。
 *
 * 参考 astrbot_plugin_steam_status_monitor 的间隔表：
 * 在游戏里 1 分钟；12 分钟内 3 分钟；3 小时内 5 分钟；
 * 24 小时内 10 分钟；48 小时内 20 分钟；更久 30 分钟。
 */
export function pollIntervalMs(snap: FriendSnapshot, now: number): number {
  if (snap.gameId > 0) return 60_000;
  if (!snap.online) {
    if (!snap.lastLogoff) return 30 * 60_000;
    const age = now - snap.lastLogoff * 1000;
    if (age < 12 * 60_000) return 3 * 60_000;
    if (age < 3 * 3_600_000) return 5 * 60_000;
    if (age < 24 * 3_600_000) return 10 * 60_000;
    if (age < 48 * 3_600_000) return 20 * 60_000;
    return 30 * 60_000;
  }
  return 3 * 60_000;
}

/** 轮询间隔的上下限（防止把接口打爆）。 */
export const MIN_POLL_INTERVAL_MS = 30_000;
export const MAX_POLL_INTERVAL_MS = 30 * 60_000;

/** 把间隔夹到 [MIN, MAX]。 */
export function clampInterval(ms: number): number {
  if (ms < MIN_POLL_INTERVAL_MS) return MIN_POLL_INTERVAL_MS;
  if (ms > MAX_POLL_INTERVAL_MS) return MAX_POLL_INTERVAL_MS;
  return ms;
}
