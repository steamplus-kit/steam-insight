/**
 * VDF 解析的边界情况 + 好友状态机 + 分析口径。
 */

import assert from 'node:assert/strict';
import { test } from 'node:test';

import { aggregate, hourHistogram, merge, rank, summarize } from '../src/analytics/index.ts';
import { FriendTracker, clampInterval, pollIntervalMs } from '../src/friends/tracker.ts';
import { parseVDF } from '../src/steam/vdf.ts';
import type { Session } from '../src/session.ts';
import type { SteamLibrary } from '../src/steam/library.ts';

test('VDF：括号不闭合要报错', () => {
  assert.throws(() => parseVDF('"k" { "a" "b"'), /VDF/);
});

test('VDF：重复键都保留', () => {
  const root = parseVDF('"apps" { "1" { "a" "x" } "1" { "b" "y" } }');
  assert.equal(root.children[0]?.children.length, 2);
});

test('VDF：BOM 会被去掉', () => {
  const root = parseVDF('\uFEFF"k" { "a" "b" }');
  assert.equal(root.children[0]?.key, 'k');
});

const ID = '76561197960296929';

function snap(online: boolean, gameId: number, at: number) {
  return {
    steamId64: ID,
    personaName: 'SHO',
    avatarUrl: '',
    online,
    gameId,
    gameName: gameId ? 'Counter-Strike 2' : '',
    lastLogoff: 0,
    at,
  };
}

test('好友状态机：第一次见到只建基线', () => {
  const tr = new FriendTracker();
  const events = tr.observe(0, [snap(true, 730, 0)]);
  assert.equal(events.length, 0, '第一次见到不该有事件');
});

test('好友状态机：开始游戏', () => {
  const tr = new FriendTracker();
  tr.observe(0, [snap(true, 0, 0)]);
  const events = tr.observe(60_000, [snap(true, 730, 60_000)]);
  assert.equal(events.length, 1);
  assert.equal(events[0]?.kind, 'game_start');
  assert.equal(events[0]?.appId, 730);
});

test('好友状态机：退出游戏要过确认窗', () => {
  const tr = new FriendTracker();
  tr.observe(0, [snap(true, 730, 0)]);
  assert.equal(tr.observe(60_000, [snap(true, 0, 60_000)]).length, 0, '刚没在玩不该发事件');
  assert.equal(tr.observe(120_000, [snap(true, 0, 120_000)]).length, 0, '确认窗内不该发事件');
  const events = tr.observe(300_000, [snap(true, 0, 300_000)]);
  assert.equal(events.length, 1);
  assert.equal(events[0]?.kind, 'game_stop');
  assert.equal(events[0]?.minutes, 5);
});

test('好友状态机：假退出不重复推', () => {
  const tr = new FriendTracker();
  tr.observe(0, [snap(true, 730, 0)]);
  tr.observe(60_000, [snap(true, 0, 60_000)]); // 进入待确认
  assert.equal(tr.observe(120_000, [snap(true, 730, 120_000)]).length, 0, '假退出不该发事件');
  tr.observe(180_000, [snap(true, 0, 180_000)]);
  const events = tr.observe(400_000, [snap(true, 0, 400_000)]);
  assert.equal(events.length, 1);
  assert.equal(events[0]?.kind, 'game_stop');
});

test('好友状态机：切游戏立即结算上一局', () => {
  const tr = new FriendTracker();
  tr.observe(0, [snap(true, 730, 0)]);
  const events = tr.observe(600_000, [snap(true, 440, 600_000)]);
  assert.equal(events.length, 2);
  assert.equal(events[0]?.kind, 'game_stop');
  assert.equal(events[0]?.appId, 730);
  assert.equal(events[1]?.kind, 'game_start');
  assert.equal(events[1]?.appId, 440);
});

test('好友状态机：下线要过确认窗，窗内上线不算', () => {
  const tr = new FriendTracker();
  tr.observe(0, [snap(true, 0, 0)]);
  assert.equal(tr.observe(60_000, [snap(false, 0, 60_000)]).length, 0);
  assert.equal(tr.observe(120_000, [snap(true, 0, 120_000)]).length, 0, '窗内重新上线不该发事件');
  tr.observe(180_000, [snap(false, 0, 180_000)]);
  const events = tr.observe(400_000, [snap(false, 0, 400_000)]);
  assert.equal(events.length, 1);
  assert.equal(events[0]?.kind, 'offline');
});

test('智能轮询间隔表', () => {
  const now = Date.UTC(2026, 11, 30, 20, 0, 0);
  assert.equal(pollIntervalMs(snap(true, 730, now), now), 60_000, '游戏里 1 分钟');
  const off = (agoMs: number) => ({
    ...snap(false, 0, now),
    lastLogoff: Math.floor((now - agoMs) / 1000),
  });
  assert.equal(pollIntervalMs(off(5 * 60_000), now), 3 * 60_000);
  assert.equal(pollIntervalMs(off(60 * 60_000), now), 5 * 60_000);
  assert.equal(pollIntervalMs(off(12 * 3_600_000), now), 10 * 60_000);
  assert.equal(pollIntervalMs(off(36 * 3_600_000), now), 20 * 60_000);
  assert.equal(pollIntervalMs(off(72 * 3_600_000), now), 30 * 60_000);
  assert.equal(clampInterval(1000), 30_000);
  assert.equal(clampInterval(3_600_000), 1_800_000);
});

function sess(appId: number, day: number, minutes: number): Session {
  const start = Date.UTC(2026, 11, day, 12, 0, 0);
  return { appId, start, end: start + minutes * 60_000, source: 'process' };
}

test('分析：按自然日聚合', () => {
  const daily = aggregate(
    [sess(730, 30, 60), sess(730, 30, 30), sess(440, 31, 45)],
    'UTC',
  );
  assert.equal(daily.length, 2);
  assert.equal(daily[0]?.date, '2026-12-30');
  assert.equal(daily[0]?.minutes, 90);
  assert.equal(daily[0]?.games, 1);
  assert.equal(daily[1]?.date, '2026-12-31');
});

test('分析：时段分布', () => {
  const h = hourHistogram([sess(730, 30, 60)], 'UTC');
  assert.equal(h[12], 60);
  assert.equal(h[0], 0);
});

test('分析：排行按分钟排序', () => {
  const r = rank([sess(440, 30, 30), sess(730, 30, 90), sess(730, 31, 30)]);
  assert.equal(r[0]?.appId, 730);
  assert.equal(r[0]?.minutes, 120);
  assert.equal(r[1]?.appId, 440);
});

test('三源对账：本机超过云端 = 云端滞后', () => {
  const lib: SteamLibrary = {
    root: '',
    folders: [],
    accounts: [],
    active: null,
    installed: {},
    playtime: { '730': { appId: 730, playtimeMinutes: 2000, lastPlayedUnix: null } },
    owned: [730],
    notes: [],
  };
  const merged = merge([], [{ appId: 730, name: 'CS2', playtimeForever: 1500, playtimeWindows: null, playtimeMac: null, playtimeLinux: null, playtimeDeck: null, lastPlayedUnix: null, imgIconUrl: '' }], lib);
  assert.equal(merged.length, 1);
  assert.equal(merged[0]?.status, 'diverged');
  assert.equal(merged[0]?.delta, 500);

  const s = summarize(merged);
  assert.equal(s.diverged, 1);
});

test('三源对账：两边都有且不超 = both', () => {
  const lib: SteamLibrary = {
    root: '',
    folders: [],
    accounts: [],
    active: null,
    installed: {},
    playtime: { '730': { appId: 730, playtimeMinutes: 1000, lastPlayedUnix: null } },
    owned: [730],
    notes: [],
  };
  const merged = merge([], [{ appId: 730, name: 'CS2', playtimeForever: 1200, playtimeWindows: null, playtimeMac: null, playtimeLinux: null, playtimeDeck: null, lastPlayedUnix: null, imgIconUrl: '' }], lib);
  assert.equal(merged[0]?.status, 'both');
  assert.equal(merged[0]?.delta, -200);
});

test('三源对账：什么都没有 = unknown（不是 0）', () => {
  const merged = merge([], [], {
    root: '',
    folders: [],
    accounts: [],
    active: null,
    installed: {},
    playtime: {},
    owned: [],
    notes: [],
  });
  assert.equal(merged.length, 0);
});
