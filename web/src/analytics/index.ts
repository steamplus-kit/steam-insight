/**
 * 分析口径：每日聚合、时段分布、排行、三源对账。
 *
 * ★ 与 Go 版（internal/analytics）逐条对齐。
 *   拿不到就是 null（未知 ≠ 0），没有数据就报错，不返回 mock。
 */

import type { OwnedGame } from '../steamapi/client.ts';
import type { SteamLibrary } from '../steam/library.ts';
import type { Session } from '../session.ts';
import { sessionMinutes } from '../session.ts';

export interface Daily {
  /** 日期（YYYY-MM-DD）。 */
  date: string;
  /** 当天总时长（分钟）。 */
  minutes: number;
  /** 当天的会话数。 */
  sessions: number;
  /** 当天玩过的不同游戏数。 */
  games: number;
}

export interface Bucket {
  /** 区间标签（如 "2026-12" 或 "2026-W50"）。 */
  label: string;
  /** 区间起点（unix 毫秒）。 */
  start: number;
  /** 区间总时长（分钟）。 */
  minutes: number;
  /** 区间的会话数。 */
  sessions: number;
}

export interface AppStat {
  appId: number;
  minutes: number;
  sessions: number;
  /** 最后游玩时间（unix 毫秒）。null = 未知。 */
  lastPlayed: number | null;
}

export type MergeStatus =
  | 'unknown'
  | 'cloud_only'
  | 'library_only'
  | 'local_only'
  | 'both'
  | 'diverged';

export interface Merged {
  appId: number;
  name: string;
  /** Steam 官方云端累计（分钟）。null = 没拿到。 */
  cloudMinutes: number | null;
  /** 本机 Steam 客户端记的累计（分钟）。null = 没拿到。 */
  libraryMinutes: number | null;
  /** 本应用记的会话合计（分钟）。 */
  localMinutes: number;
  /** 本应用的会话数。 */
  localSessions: number;
  /** 云端的分平台时长（分钟）。 */
  byPlatform: Record<string, number>;
  /** 最后游玩时间（unix 毫秒）。null = 未知。 */
  lastPlayed: number | null;
  status: MergeStatus;
  /** 本机累计减去云端累计（分钟）。只有两边都有时才有意义。 */
  delta: number;
}

export interface Summary {
  cloudMinutes: number;
  cloudGames: number;
  libraryMinutes: number;
  libraryGames: number;
  localMinutes: number;
  localSessions: number;
  games: number;
  diverged: number;
  unknown: number;
}

/** 把时间戳格式化成当地日期（YYYY-MM-DD）。 */
export function localDate(ms: number, timeZone?: string): string {
  if (timeZone) {
    try {
      return new Intl.DateTimeFormat('en-CA', {
        timeZone,
        year: 'numeric',
        month: '2-digit',
        day: '2-digit',
      }).format(new Date(ms));
    } catch {
      /* 落到本地时区 */
    }
  }
  const d = new Date(ms);
  const p = (n: number): string => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}`;
}

/** 按自然日聚合会话。 */
export function aggregate(sessions: Session[], timeZone?: string): Daily[] {
  const buckets = new Map<string, Daily>();
  const games = new Map<string, Set<number>>();
  for (const s of sessions) {
    const date = localDate(s.start, timeZone);
    let d = buckets.get(date);
    if (!d) {
      d = { date, minutes: 0, sessions: 0, games: 0 };
      buckets.set(date, d);
      games.set(date, new Set());
    }
    d.minutes += sessionMinutes(s);
    d.sessions++;
    games.get(date)!.add(s.appId);
  }
  const out = [...buckets.values()];
  for (const d of out) d.games = games.get(d.date)?.size ?? 0;
  out.sort((a, b) => (a.date < b.date ? -1 : a.date > b.date ? 1 : 0));
  return out;
}

/** 日期 → 分钟数（热力图用）。 */
export function heatmap(sessions: Session[], timeZone?: string): Record<string, number> {
  const out: Record<string, number> = {};
  for (const d of aggregate(sessions, timeZone)) out[d.date] = d.minutes;
  return out;
}

/** 24 个时段（0..23 点）的时长分布（分钟）。 */
export function hourHistogram(sessions: Session[], timeZone?: string): number[] {
  const out = new Array<number>(24).fill(0);
  for (const s of sessions) {
    const h = Number(
      new Intl.DateTimeFormat('en-GB', {
        timeZone,
        hour: '2-digit',
        hour12: false,
      }).format(new Date(s.start)),
    );
    out[h % 24] = (out[h % 24] ?? 0) + sessionMinutes(s);
  }
  return out;
}

/** 按总时长给游戏排序。 */
export function rank(sessions: Session[]): AppStat[] {
  const stats = new Map<number, AppStat>();
  for (const s of sessions) {
    let st = stats.get(s.appId);
    if (!st) {
      st = { appId: s.appId, minutes: 0, sessions: 0, lastPlayed: null };
      stats.set(s.appId, st);
    }
    st.minutes += sessionMinutes(s);
    st.sessions++;
    if (st.lastPlayed === null || s.end > st.lastPlayed) st.lastPlayed = s.end;
  }
  return [...stats.values()].sort((a, b) =>
    a.minutes !== b.minutes ? b.minutes - a.minutes : a.appId - b.appId,
  );
}

/** 按月汇总。 */
export function monthly(sessions: Session[], timeZone?: string): Bucket[] {
  return bucketBy(sessions, timeZone, (d) => `${d.getFullYear()}-${pad2(d.getMonth() + 1)}`);
}

/** 按自然周汇总（周一为一周之始）。 */
export function weekly(sessions: Session[], timeZone?: string): Bucket[] {
  return bucketBy(sessions, timeZone, (d) => {
    const t = new Date(Date.UTC(d.getFullYear(), d.getMonth(), d.getDate()));
    const day = t.getUTCDay() === 0 ? 7 : t.getUTCDay();
    t.setUTCDate(t.getUTCDate() - (day - 1));
    const y = t.getUTCFullYear();
    const first = new Date(Date.UTC(y, 0, 1));
    const week = Math.ceil(((t.getTime() - first.getTime()) / 86_400_000 + 1) / 7);
    return `${y}-W${pad2(week)}`;
  });
}

function bucketBy(sessions: Session[], timeZone: string | undefined, label: (d: Date) => string): Bucket[] {
  const buckets = new Map<string, Bucket>();
  for (const s of sessions) {
    const d = new Date(s.start);
    const key = label(d);
    let b = buckets.get(key);
    if (!b) {
      b = { label: key, start: s.start, minutes: 0, sessions: 0 };
      buckets.set(key, b);
    }
    b.minutes += sessionMinutes(s);
    b.sessions++;
    if (s.start < b.start) b.start = s.start;
  }
  return [...buckets.values()].sort((a, b) => a.start - b.start);
}

function pad2(v: number): string {
  return String(v).padStart(2, '0');
}

/**
 * 把三个来源合成一张表。
 *
 * - 云端累计（Steam Web API，跨设备）
 * - 本机客户端累计（localconfig.vdf）
 * - 本应用会话明细
 *
 * ★ 两边累计都有时：本地不超过云端是正常（本地是云端的一部分）；
 *   本地超过云端说明云端滞后，标 diverged 并给出差值。
 */
export function merge(local: Session[], cloud: OwnedGame[], lib: SteamLibrary): Merged[] {
  const localStats = rank(local);
  const localById = new Map(localStats.map((s) => [s.appId, s]));
  const cloudById = new Map(cloud.map((g) => [g.appId, g]));

  const ids = new Set<number>();
  for (const id of localById.keys()) ids.add(id);
  for (const id of cloudById.keys()) ids.add(id);
  for (const id of lib.owned) ids.add(id);
  for (const id of Object.keys(lib.installed)) ids.add(Number.parseInt(id, 10));
  for (const id of Object.keys(lib.playtime)) ids.add(Number.parseInt(id, 10));

  const out: Merged[] = [];
  for (const id of ids) {
    if (!Number.isSafeInteger(id)) continue;
    const m: Merged = {
      appId: id,
      name: '',
      cloudMinutes: null,
      libraryMinutes: null,
      localMinutes: 0,
      localSessions: 0,
      byPlatform: {},
      lastPlayed: null,
      status: 'unknown',
      delta: 0,
    };

    const ls = localById.get(id);
    if (ls) {
      m.localMinutes = ls.minutes;
      m.localSessions = ls.sessions;
      m.lastPlayed = ls.lastPlayed;
    }

    const cg = cloudById.get(id);
    if (cg) {
      m.name = cg.name;
      m.cloudMinutes = cg.playtimeForever;
      if (cg.playtimeWindows !== null) m.byPlatform['windows'] = cg.playtimeWindows;
      if (cg.playtimeMac !== null) m.byPlatform['mac'] = cg.playtimeMac;
      if (cg.playtimeLinux !== null) m.byPlatform['linux'] = cg.playtimeLinux;
      if (cg.lastPlayedUnix !== null && (m.lastPlayed === null || cg.lastPlayedUnix * 1000 > m.lastPlayed)) {
        m.lastPlayed = cg.lastPlayedUnix * 1000;
      }
    }

    const pt = lib.playtime[String(id)];
    if (pt) {
      m.libraryMinutes = pt.playtimeMinutes;
      if (pt.lastPlayedUnix !== null && (m.lastPlayed === null || pt.lastPlayedUnix * 1000 > m.lastPlayed)) {
        m.lastPlayed = pt.lastPlayedUnix * 1000;
      }
    }
    if (!m.name) {
      const man = lib.installed[String(id)];
      if (man) m.name = man.name;
    }

    const localTotal = Math.max(m.localMinutes, m.libraryMinutes ?? 0);
    if (m.cloudMinutes !== null && localTotal > 0) {
      m.delta = localTotal - m.cloudMinutes;
      m.status = m.delta > 0 ? 'diverged' : 'both';
    } else if (m.cloudMinutes !== null) {
      m.status = 'cloud_only';
    } else if (m.libraryMinutes !== null) {
      m.status = 'library_only';
    } else if (m.localSessions > 0) {
      m.status = 'local_only';
    } else {
      m.status = 'unknown';
    }
    out.push(m);
  }

  out.sort((a, b) => {
    const ta = totalMinutes(a);
    const tb = totalMinutes(b);
    return ta !== tb ? tb - ta : a.appId - b.appId;
  });
  return out;
}

/** 可比较的总时长（云端优先，其次本机客户端，最后本应用会话）。 */
export function totalMinutes(m: Merged): number {
  if (m.cloudMinutes !== null) return m.cloudMinutes;
  if (m.libraryMinutes !== null) return m.libraryMinutes;
  return m.localMinutes;
}

/** 汇总合并结果。 */
export function summarize(merged: Merged[]): Summary {
  const s: Summary = {
    cloudMinutes: 0,
    cloudGames: 0,
    libraryMinutes: 0,
    libraryGames: 0,
    localMinutes: 0,
    localSessions: 0,
    games: 0,
    diverged: 0,
    unknown: 0,
  };
  for (const m of merged) {
    s.games++;
    s.localMinutes += m.localMinutes;
    s.localSessions += m.localSessions;
    if (m.cloudMinutes !== null) {
      s.cloudGames++;
      s.cloudMinutes += m.cloudMinutes;
    }
    if (m.libraryMinutes !== null) {
      s.libraryGames++;
      s.libraryMinutes += m.libraryMinutes;
    }
    if (m.status === 'diverged') s.diverged++;
    if (m.status === 'unknown') s.unknown++;
  }
  return s;
}
