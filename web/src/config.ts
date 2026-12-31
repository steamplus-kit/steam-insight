/**
 * 服务配置：环境变量 + 设置文件。
 *
 * ★ 安全：默认只监听 127.0.0.1。要远程访问（Docker 映射端口）必须配 token，
 *   没配就自动生成一个并打印出来 —— 绝不裸奔。
 */

import { randomBytes } from 'node:crypto';
import { existsSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';

import type { Store } from './store.ts';

export interface ServerConfig {
  /** 监听地址。 */
  host: string;
  /** 监听端口。 */
  port: number;
  /** 访问令牌（远程访问必须）。 */
  token: string;
  /** 数据目录。 */
  dataDir: string;
  /** Steam 根目录（空 = 自动探测）。 */
  steamRoot: string;
  /** Steam Web API Key（环境变量优先）。 */
  apiKey: string;
  /** 会话检测间隔（秒）。 */
  pollSeconds: number;
  /** 好友轮询间隔（秒）。 */
  friendPollSeconds: number;
  /** 是否监控好友动态。 */
  friendMonitor: boolean;
  /** 强制时区（空 = 跟随系统）。 */
  timeZone: string;
  /** 是否只监听本机。 */
  loopbackOnly: boolean;
}

function intEnv(env: NodeJS.ProcessEnv, key: string, fallback: number): number {
  const raw = (env[key] ?? '').trim();
  if (!raw) return fallback;
  const n = Number.parseInt(raw, 10);
  return Number.isSafeInteger(n) && n > 0 ? n : fallback;
}

function boolEnv(env: NodeJS.ProcessEnv, key: string, fallback: boolean): boolean {
  const raw = (env[key] ?? '').trim().toLowerCase();
  if (!raw) return fallback;
  return raw === '1' || raw === 'true' || raw === 'yes' || raw === 'on';
}

/** 读配置。 */
export function loadConfig(env: NodeJS.ProcessEnv = process.env, dataDir?: string): ServerConfig {
  const dir =
    dataDir ?? ((env.STEAM_INSIGHT_DATA ?? '').trim() || join(process.cwd(), 'data'));
  const host = (env.HOST ?? env.STEAM_INSIGHT_HOST ?? '127.0.0.1').trim();
  const loopbackOnly = host === '127.0.0.1' || host === 'localhost' || host === '::1';

  let token = (env.TOKEN ?? env.STEAM_INSIGHT_TOKEN ?? '').trim();
  const tokenFile = join(dir, 'token');
  if (!token && !loopbackOnly && existsSync(tokenFile)) {
    // 上次生成的令牌复用（重启后链接不变）。
    token = readFileSync(tokenFile, 'utf8').trim();
  }
  if (!token && !loopbackOnly) {
    token = randomBytes(24).toString('base64url');
  }
  if (token && !existsSync(tokenFile)) {
    try {
      // ★ 数据目录可能还不存在 —— 不建目录就写不进去，
      //   令牌就留不下来（重启后会变一个，旧的链接全废）。
      mkdirSync(dir, { recursive: true });
      writeFileSync(tokenFile, token, { mode: 0o600 });
    } catch {
      /* 存不下就只在本次运行有效 */
    }
  }

  return {
    host,
    port: intEnv(env, 'PORT', 8788),
    token,
    dataDir: dir,
    steamRoot: (env.STEAM_ROOT ?? '').trim(),
    apiKey: (env.STEAM_API_KEY ?? '').trim(),
    pollSeconds: intEnv(env, 'POLL_SECONDS', 10),
    friendPollSeconds: intEnv(env, 'FRIEND_POLL_SECONDS', 60),
    friendMonitor: boolEnv(env, 'FRIEND_MONITOR', false),
    timeZone: (env.TIME_ZONE ?? '').trim(),
    loopbackOnly,
  };
}

/** 从设置文件里补上环境变量没有的值。
 *
 * ★ **不碰 API Key** —— Key 的合成规则在引擎里（设置里填的 → 环境变量里的），
 *   这里混一次就会在保存设置时把环境变量的那份丢掉。
 */
export function mergeConfig(cfg: ServerConfig, store: Store): ServerConfig {
  const s = store.loadSettings();
  return {
    ...cfg,
    steamRoot: cfg.steamRoot || s.steamRoot,
    pollSeconds: s.pollSeconds || cfg.pollSeconds,
    friendPollSeconds: s.friendPollSeconds || cfg.friendPollSeconds,
    friendMonitor: s.friendMonitor || cfg.friendMonitor,
    timeZone: cfg.timeZone || s.timeZone,
  };
}
