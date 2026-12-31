/**
 * 本机存储：会话日志（JSONL 追加写）、好友名单、动态流水、设置。
 *
 * 数据只留在本机，不上传。
 */

import { appendFileSync, existsSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';

import type { FriendEvent, TrackerState } from './friends/tracker.ts';
import type { Session } from './session.ts';

/** 被监控的好友。 */
export interface TrackedFriend {
  steamId64: string;
  /** 用户给的备注名（空 = 用 Steam 昵称）。 */
  note: string;
  /** 是否监控。 */
  tracked: boolean;
  addedAt: number;
}

/** 设置（存在 dataDir/settings.json）。 */
export interface Settings {
  steamRoot: string;
  accountId64: string;
  /** apiKey 是界面里填的 Key（可能为空 —— 那时用环境变量里的）。 */
  apiKey: string;
  /** apiKeyCleared 表示用户明确清掉了 Key（这时连环境变量里的也不用）。 */
  apiKeyCleared: boolean;
  theme: 'dark' | 'light';
  pollSeconds: number;
  minSessionMinutes: number;
  friendMonitor: boolean;
  friendPollSeconds: number;
  pushEnabled: boolean;
  pushOnline: boolean;
  pushOffline: boolean;
  pushGame: boolean;
  quietStartHour: number;
  quietEndHour: number;
  timeZone: string;
}

/**
 * 给界面看的设置：**不含 API Key**。
 *
 * ★ Key 绝不下发到浏览器 —— 界面只需要知道「配没配」。
 */
export interface PublicSettings extends Omit<Settings, 'apiKey'> {
  /** apiKeySet 表示是否已配置 API Key。 */
  apiKeySet: boolean;
}

/** 把设置转成可以安全下发的形状。
 *
 * effectiveKey 是**实际生效**的 Key（设置里填的或环境变量里的）——
 * 只有它才能说明「配没配」，只看设置文件会漏掉环境变量那一份。
 */
export function publicSettings(s: Settings, effectiveKey = ''): PublicSettings {
  const { apiKey, ...rest } = s;
  return { ...rest, apiKeySet: (effectiveKey || apiKey).trim() !== '' };
}

export const DEFAULT_SETTINGS: Settings = {
  steamRoot: '',
  accountId64: '',
  apiKey: '',
  apiKeyCleared: false,
  theme: 'dark',
  pollSeconds: 10,
  minSessionMinutes: 1,
  friendMonitor: false,
  friendPollSeconds: 60,
  pushEnabled: true,
  pushOnline: true,
  pushOffline: true,
  pushGame: true,
  quietStartHour: -1,
  quietEndHour: -1,
  timeZone: '',
};

/** 存储根目录下的文件操作。 */
export class Store {
  readonly dir: string;

  constructor(dir: string) {
    this.dir = dir;
    mkdirSync(dir, { recursive: true });
  }

  private file(name: string): string {
    return join(this.dir, name);
  }

  /** 读设置（读不到就是默认值）。 */
  loadSettings(): Settings {
    const p = this.file('settings.json');
    if (!existsSync(p)) return { ...DEFAULT_SETTINGS };
    try {
      const raw = JSON.parse(readFileSync(p, 'utf8')) as Partial<Settings>;
      return { ...DEFAULT_SETTINGS, ...raw };
    } catch {
      return { ...DEFAULT_SETTINGS };
    }
  }

  /** 写设置（文件权限收紧到仅本人可读写）。 */
  saveSettings(s: Settings): void {
    writeFileSync(this.file('settings.json'), JSON.stringify(s, null, 2), { mode: 0o600 });
  }

  /** 读会话日志（新的在前）。 */
  loadSessions(): Session[] {
    const p = this.file('sessions.jsonl');
    if (!existsSync(p)) return [];
    const out: Session[] = [];
    for (const line of readFileSync(p, 'utf8').split('\n')) {
      if (!line.trim()) continue;
      try {
        out.push(JSON.parse(line) as Session);
      } catch {
        // 跳过坏行
      }
    }
    out.sort((a, b) => b.start - a.start);
    return out;
  }

  /** 追加一个会话。 */
  appendSession(s: Session): void {
    appendFileSync(this.file('sessions.jsonl'), `${JSON.stringify(s)}\n`, { mode: 0o600 });
  }

  /** 用给定列表覆盖会话日志。 */
  replaceSessions(list: Session[]): void {
    writeFileSync(this.file('sessions.jsonl'), list.map((s) => `${JSON.stringify(s)}\n`).join(''), {
      mode: 0o600,
    });
  }

  /** 读好友名单。 */
  loadFriends(): TrackedFriend[] {
    const p = this.file('friends.json');
    if (!existsSync(p)) return [];
    try {
      const list = JSON.parse(readFileSync(p, 'utf8')) as TrackedFriend[];
      return Array.isArray(list) ? list : [];
    } catch {
      return [];
    }
  }

  /** 写好友名单。 */
  saveFriends(list: TrackedFriend[]): void {
    writeFileSync(this.file('friends.json'), JSON.stringify(list, null, 2), { mode: 0o600 });
  }

  /** 读动态流水（新的在前）。 */
  loadEvents(): FriendEvent[] {
    const p = this.file('friend-events.jsonl');
    if (!existsSync(p)) return [];
    const out: FriendEvent[] = [];
    for (const line of readFileSync(p, 'utf8').split('\n')) {
      if (!line.trim()) continue;
      try {
        out.push(JSON.parse(line) as FriendEvent);
      } catch {
        // 跳过坏行
      }
    }
    out.sort((a, b) => b.at - a.at);
    return out;
  }

  /** 追加动态到流水。 */
  appendEvents(events: FriendEvent[]): void {
    if (events.length === 0) return;
    appendFileSync(
      this.file('friend-events.jsonl'),
      events.map((e) => `${JSON.stringify(e)}\n`).join(''),
      { mode: 0o600 },
    );
  }

  /** 读好友状态机快照。 */
  loadTrackerStates(): Record<string, TrackerState> {
    const p = this.file('friend-states.json');
    if (!existsSync(p)) return {};
    try {
      const raw = JSON.parse(readFileSync(p, 'utf8')) as Record<string, TrackerState>;
      return raw && typeof raw === 'object' ? raw : {};
    } catch {
      return {};
    }
  }

  /** 写好友状态机快照。 */
  saveTrackerStates(states: Record<string, TrackerState>): void {
    writeFileSync(this.file('friend-states.json'), JSON.stringify(states, null, 2), { mode: 0o600 });
  }
}
