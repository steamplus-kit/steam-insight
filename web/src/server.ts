/**
 * HTTP 服务：静态页 + JSON 接口 + SSE 实时流。
 *
 * ★ 默认只监听 127.0.0.1。要远程访问（Docker 映射端口）必须带 token ——
 *   没配就自动生成并打印，绝不裸奔。
 */

import { createReadStream, existsSync, statSync } from 'node:fs';
import { createServer, IncomingMessage, ServerResponse } from 'node:http';
import { extname, join, normalize, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

import { Engine } from './engine.ts';
import type { EngineState } from './engine.ts';
import type { ServerConfig } from './config.ts';
import { loadConfig, mergeConfig } from './config.ts';
import type { Settings } from './store.ts';
import { publicSettings } from './store.ts';

const here = fileURLToPath(new URL('.', import.meta.url));
const publicDir = resolve(here, '..', 'public');

const MIME: Record<string, string> = {
  '.html': 'text/html; charset=utf-8',
  '.css': 'text/css; charset=utf-8',
  '.js': 'text/javascript; charset=utf-8',
  '.json': 'application/json; charset=utf-8',
  '.svg': 'image/svg+xml',
  '.ico': 'image/x-icon',
  '.png': 'image/png',
  '.woff2': 'font/woff2',
};

export interface StartedServer {
  port: number;
  url: string;
  /** 访问令牌（没启用时为空串）。 */
  token: string;
  close: () => Promise<void>;
}

/** 启动服务。 */
export async function startServer(cfg?: ServerConfig): Promise<StartedServer> {
  const config = cfg ?? loadConfig();
  const store = new Engine(config).store;
  const merged = mergeConfig(config, store);
  const engine = new Engine(merged);

  const clients = new Set<ServerResponse>();

  const push = (): void => {
    if (clients.size === 0) return;
    const payload = JSON.stringify(engine.state());
    for (const res of clients) {
      try {
        res.write(`event: state\ndata: ${payload}\n\n`);
      } catch {
        clients.delete(res);
      }
    }
  };
  engine.on('update', push);

  await engine.start();

  const server = createServer((req, res) => {
    void handle(req, res).catch((e) => {
      json(res, 500, { error: 'internal', detail: (e as Error).message });
    });
  });

  const handle = async (req: IncomingMessage, res: ServerResponse): Promise<void> => {
    const url = new URL(req.url ?? '/', `http://${req.headers.host ?? 'localhost'}`);
    const path = url.pathname;

    // ── 鉴权：?token= / X-Auth-Token / cookie ──
    if (merged.token) {
      const given =
        url.searchParams.get('token') ??
        (req.headers['x-auth-token'] as string | undefined) ??
        readCookie(req, 'gv_token');
      if (given !== merged.token) {
        if (path === '/' || path.startsWith('/public')) {
          res.writeHead(401, { 'content-type': 'text/plain; charset=utf-8' });
          res.end('需要访问令牌：在地址后加 ?token=…');
          return;
        }
        json(res, 401, { error: 'unauthorized', detail: '缺少或错误的访问令牌' });
        return;
      }
      if (url.searchParams.get('token')) {
        // 把令牌存成 cookie，之后的静态资源不用再带 query。
        res.setHeader('Set-Cookie', `gv_token=${merged.token}; Path=/; HttpOnly; SameSite=Lax`);
      }
    }

    // ── SSE 实时流 ──
    if (path === '/api/stream') {
      res.writeHead(200, {
        'content-type': 'text/event-stream; charset=utf-8',
        'cache-control': 'no-cache, no-transform',
        connection: 'keep-alive',
        'x-accel-buffering': 'no',
      });
      res.write(`event: state\ndata: ${JSON.stringify(engine.state())}\n\n`);
      clients.add(res);
      const ping = setInterval(() => {
        try {
          res.write(': ping\n\n');
        } catch {
          /* 断了就等 close 清理 */
        }
      }, 25_000);
      req.on('close', () => {
        clearInterval(ping);
        clients.delete(res);
      });
      return;
    }

    // ── API ──
    if (path.startsWith('/api/')) {
      if (path === '/api/state') {
        json(res, 200, engine.state());
        return;
      }
      if (path === '/api/health') {
        json(res, 200, { ok: true, uptime: Math.round(process.uptime()), steamRoot: engine.state().steamRoot });
        return;
      }
      if (path === '/api/refresh' && req.method === 'POST') {
        await engine.refreshLocal();
        await engine.refreshCloud();
        json(res, 200, { ok: true });
        return;
      }
      if (path === '/api/settings' && req.method === 'POST') {
        const body = (await readJson(req)) as Partial<Settings> & { clearApiKey?: boolean };
        const cur = engine.store.loadSettings();
        const next: Settings = { ...cur, ...body };
        // ★ API Key 不下发到浏览器，所以界面提交的空串**不是**「清空」而是「没改」。
        //   真要清空要点「清除」按钮（clearApiKey）。
        const typed = String(body.apiKey ?? '').trim();
        if (typed) {
          next.apiKey = typed;
          next.apiKeyCleared = false;
        } else if (body.clearApiKey) {
          next.apiKey = '';
          next.apiKeyCleared = true;
        } else {
          next.apiKey = cur.apiKey;
          next.apiKeyCleared = cur.apiKeyCleared;
        }
        engine.store.saveSettings(next);
        engine.applyConfig(mergeConfig({ ...engine.config, steamRoot: next.steamRoot }, engine.store));
        await engine.refreshLocal();
        await engine.refreshCloud();
        json(res, 200, { ok: true, settings: publicSettings(next) });
        return;
      }
      if (path === '/api/friends' && req.method === 'POST') {
        const body = (await readJson(req)) as { steamId64?: string; note?: string };
        engine.addFriend(body.steamId64 ?? '', body.note ?? '');
        json(res, 200, { ok: true });
        return;
      }
      if (path === '/api/friends/import' && req.method === 'POST') {
        const n = await engine.importSteamFriends();
        json(res, 200, { ok: true, added: n });
        return;
      }
      const m = /^\/api\/friends\/([^/]+)\/tracked$/.exec(path);
      if (m && req.method === 'POST') {
        const body = (await readJson(req)) as { tracked?: boolean };
        engine.setFriendTracked(decodeURIComponent(m[1]!), body.tracked !== false);
        json(res, 200, { ok: true });
        return;
      }
      if (/^\/api\/friends\//.test(path) && req.method === 'DELETE') {
        engine.removeFriend(decodeURIComponent(path.split('/').pop() ?? ''));
        json(res, 200, { ok: true });
        return;
      }
      if (path === '/api/sessions/delete' && req.method === 'POST') {
        const body = (await readJson(req)) as { index?: number };
        engine.deleteSession(Number(body.index ?? -1));
        json(res, 200, { ok: true });
        return;
      }
      if (path === '/api/sessions/clear' && req.method === 'POST') {
        engine.clearSessions();
        json(res, 200, { ok: true });
        return;
      }
      json(res, 404, { error: 'not_found', detail: `没有这个接口：${path}` });
      return;
    }

    // ── 静态文件 ──
    const file = path === '/' ? 'index.html' : path.replace(/^\/+/, '');
    const full = resolve(publicDir, normalize(file));
    if (!full.startsWith(publicDir) || !existsSync(full) || !statSync(full).isFile()) {
      res.writeHead(404, { 'content-type': 'text/plain; charset=utf-8' });
      res.end('404');
      return;
    }
    res.writeHead(200, {
      'content-type': MIME[extname(full)] ?? 'application/octet-stream',
      'cache-control': 'no-cache',
    });
    createReadStream(full).pipe(res);
  };

  await new Promise<void>((resolvePromise) => server.listen(merged.port, merged.host, resolvePromise));
  const addr = server.address();
  const port = typeof addr === 'object' && addr ? addr.port : merged.port;
  const shown = merged.host === '0.0.0.0' ? '127.0.0.1' : merged.host;

  return {
    port,
    url: `http://${shown}:${port}${merged.token ? `?token=${merged.token}` : ''}`,
    token: merged.token,
    close: async () => {
      engine.stop();
      for (const c of clients) {
        try {
          c.end();
        } catch {
          /* 已经断了 */
        }
      }
      await new Promise<void>((r) => server.close(() => r()));
    },
  };
}

function json(res: ServerResponse, status: number, body: unknown): void {
  const text = JSON.stringify(body);
  res.writeHead(status, {
    'content-type': 'application/json; charset=utf-8',
    'content-length': Buffer.byteLength(text),
  });
  res.end(text);
}

async function readJson(req: IncomingMessage): Promise<unknown> {
  const chunks: Buffer[] = [];
  for await (const c of req) chunks.push(c as Buffer);
  const raw = Buffer.concat(chunks).toString('utf8');
  if (!raw.trim()) return {};
  try {
    return JSON.parse(raw);
  } catch {
    return {};
  }
}

function readCookie(req: IncomingMessage, name: string): string | undefined {
  const raw = req.headers.cookie;
  if (!raw) return undefined;
  for (const part of raw.split(';')) {
    const [k, ...v] = part.trim().split('=');
    if (k === name) return decodeURIComponent(v.join('='));
  }
  return undefined;
}

// 直接运行时：起服务。
if (process.argv[1] && resolve(process.argv[1]) === resolve(fileURLToPath(import.meta.url))) {
  const started = await startServer();
  console.log('');
  console.log('  ╭──────────────────────────────────────────────╮');
  console.log('  │  Steam Insight · Web                          │');
  console.log('  ╰──────────────────────────────────────────────╯');
  console.log(`  本机访问：  http://127.0.0.1:${started.port}${started.token ? `?token=${started.token}` : ''}`);
  if (started.token) {
    console.log(`  远程访问：  http://<你的IP>:${started.port}/?token=${started.token}`);
    console.log('  ★ 已启用令牌 —— 没带 token 的请求会被拒绝。');
  }
  console.log(`  数据目录：  ${loadConfig().dataDir}`);
  console.log('');
}
