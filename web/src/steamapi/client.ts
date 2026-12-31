/**
 * Steam Web API 只读客户端。
 *
 * ★ 接口路径会变，老路径现在直接 404（不是 400，也不是空响应）。
 *   下面三个常量是对着线上真接口逐个试出来的，别凭记忆改回去。
 * ★ `IPlayerService/GetOwnedGames` **忽略 count / start** —— 一次返回全部游戏，
 *   照老接口那样翻页会无限翻页。
 */

export const BASE_URL = 'https://api.steampowered.com';
export const PATH_OWNED_GAMES = '/IPlayerService/GetOwnedGames/v0001/';
export const PATH_PLAYER_SUMMARIES = '/ISteamUser/GetPlayerSummaries/v0002/';
export const PATH_FRIEND_LIST = '/ISteamUser/GetFriendList/v0001/';

/** 一次批量查询的 SteamID 上限。 */
export const BATCH_LIMIT = 100;

export interface ApiError extends Error {
  code: string;
  status: number;
}

export interface OwnedGame {
  appId: number;
  name: string;
  /** 跨设备累计时长（分钟）。null = 接口没给。 */
  playtimeForever: number | null;
  playtimeWindows: number | null;
  playtimeMac: number | null;
  playtimeLinux: number | null;
  playtimeDeck: number | null;
  /** 最后游玩时间（unix 秒）。null = 没玩过或接口没给。 */
  lastPlayedUnix: number | null;
  imgIconUrl: string;
}

export interface PlayerSummary {
  steamId64: string;
  personaName: string;
  profileUrl: string;
  avatarUrl: string;
  avatarFullUrl: string;
  communityVisibilityState: number;
  /** 0 离线 / 1 在线 / 2 忙碌 / 3 离开 / 4 找交易 / 5 找队友 / 6 隐身 / 7 挂起。 */
  personaState: number;
  personaStateFlags: number;
  /** 正在玩的 appid（空 = 没在玩）。 */
  gameId: string;
  gamesPlayed: string[];
  lastLogoff: number;
  locCountryCode: string;
}

export interface SteamFriend {
  steamId64: string;
  relationship: string;
  friendSince: number;
}

export interface SteamApiOptions {
  apiKey: string;
  baseUrl?: string;
  timeoutMs?: number;
  fetchImpl?: typeof fetch;
}

/** 带错误码的 API 客户端。 */
export class SteamApi {
  private readonly apiKey: string;
  private readonly baseUrl: string;
  private readonly timeoutMs: number;
  private readonly fetchImpl: typeof fetch;

  constructor(opts: SteamApiOptions) {
    this.apiKey = opts.apiKey.trim();
    this.baseUrl = (opts.baseUrl ?? BASE_URL).replace(/\/+$/, '');
    this.timeoutMs = opts.timeoutMs ?? 60_000;
    this.fetchImpl = opts.fetchImpl ?? fetch;
  }

  /** 拉取拥有游戏 + 累计时长。
   *
   * ★ 这个接口慢（一次 4~8 秒），给足超时。
   * ★ 必须带 include_appinfo=1：没有它接口不给游戏名。
   */
  async ownedGames(steamId64: string): Promise<OwnedGame[]> {
    if (!this.apiKey) throw apiError('no_api_key', '还没有配置 Steam Web API Key', 0);
    if (!steamId64.trim()) throw apiError('no_account', '还没有选中 Steam 账号', 0);

    const all: OwnedGame[] = [];
    const seen = new Set<number>();
    for (let start = 0; ; ) {
      const q = new URLSearchParams({
        key: this.apiKey,
        steamid: steamId64,
        include_appinfo: '1',
        include_played_free_games: '1',
      });
      if (start > 0) q.set('start', String(start));

      const resp = await this.get<{
        response: {
          game_count: number;
          games: {
            appid: number;
            name?: string;
            playtime_forever?: number;
            playtime_windows_forever?: number;
            playtime_mac_forever?: number;
            playtime_linux_forever?: number;
            playtime_deck_forever?: number;
            rtime_last_played?: number;
            img_icon_url?: string;
          }[];
        };
      }>(PATH_OWNED_GAMES, q);

      const games = resp.response.games ?? [];
      const total = resp.response.game_count ?? 0;
      let got = 0;
      for (const g of games) {
        if (!g.appid || seen.has(g.appid)) continue;
        seen.add(g.appid);
        const rtime = g.rtime_last_played ?? 0;
        all.push({
          appId: g.appid,
          name: g.name ?? '',
          playtimeForever: g.playtime_forever ?? null,
          playtimeWindows: g.playtime_windows_forever ?? null,
          playtimeMac: g.playtime_mac_forever ?? null,
          playtimeLinux: g.playtime_linux_forever ?? null,
          playtimeDeck: g.playtime_deck_forever ?? null,
          lastPlayedUnix: rtime > 0 ? rtime : null,
          imgIconUrl: g.img_icon_url ?? '',
        });
        got++;
      }
      // 收口：总数收齐了，或这页是空的。兜底上限防无限翻页。
      if (got === 0) break;
      if (total > 0 && all.length >= total) break;
      start += games.length;
      if (start > 200_000) break;
    }
    return all;
  }

  /** 批量查玩家状态（一次最多 100 个 SteamID）。 */
  async playerSummaries(steamIds: string[]): Promise<PlayerSummary[]> {
    if (!this.apiKey) throw apiError('no_api_key', '还没有配置 Steam Web API Key', 0);
    if (steamIds.length === 0) throw apiError('no_account', '没有要查询的 SteamID', 0);

    const out: PlayerSummary[] = [];
    for (let i = 0; i < steamIds.length; i += BATCH_LIMIT) {
      const batch = steamIds.slice(i, i + BATCH_LIMIT);
      const q = new URLSearchParams({ key: this.apiKey, steamids: batch.join(',') });
      const resp = await this.get<{ response: { players: RawPlayer[] } }>(PATH_PLAYER_SUMMARIES, q);
      for (const p of resp.response.players ?? []) {
        out.push({
          steamId64: p.steamid ?? '',
          personaName: p.personaname ?? '',
          profileUrl: p.profileurl ?? '',
          avatarUrl: p.avatarmedium ?? '',
          avatarFullUrl: p.avatarfull ?? '',
          communityVisibilityState: p.communityvisibilitystate ?? 0,
          personaState: p.personastate ?? 0,
          personaStateFlags: p.personastateflags ?? 0,
          gameId: p.gameid ?? '',
          gamesPlayed: p.games_played ?? [],
          lastLogoff: p.lastlogoff ?? 0,
          locCountryCode: p.loccountrycode ?? '',
        });
      }
    }
    return out;
  }

  /** 拉好友列表（只给 SteamID64，昵称要再查 PlayerSummaries）。 */
  async friends(steamId64: string): Promise<SteamFriend[]> {
    if (!this.apiKey) throw apiError('no_api_key', '还没有配置 Steam Web API Key', 0);
    if (!steamId64.trim()) throw apiError('no_account', '还没有选中 Steam 账号', 0);

    const q = new URLSearchParams({
      key: this.apiKey,
      steamid: steamId64,
      relationships: 'all',
    });
    const resp = await this.get<{
      friendslist: { friends: { steamid: string; relationship?: string; friend_since?: number }[] };
    }>(PATH_FRIEND_LIST, q);
    return (resp.friendslist.friends ?? []).map((f) => ({
      steamId64: f.steamid ?? '',
      relationship: f.relationship ?? '',
      friendSince: f.friend_since ?? 0,
    }));
  }

  private async get<T>(path: string, q: URLSearchParams): Promise<T> {
    const url = `${this.baseUrl}${path}?${q.toString()}`;
    const ac = new AbortController();
    const timer = setTimeout(() => ac.abort(), this.timeoutMs);
    try {
      const res = await this.fetchImpl(url, {
        signal: ac.signal,
        headers: { Accept: 'application/json' },
      });
      if (!res.ok) {
        throw apiError(statusCode(res.status), `HTTP ${res.status}${await bodySuffix(res)}`, res.status);
      }
      return (await res.json()) as T;
    } catch (e) {
      if ((e as ApiError).code) throw e;
      const msg = (e as Error).message ?? String(e);
      const code = /abort|timeout/i.test(msg) ? 'timeout' : 'network_error';
      throw apiError(code, msg, 0);
    } finally {
      clearTimeout(timer);
    }
  }
}

interface RawPlayer {
  steamid?: string;
  personaname?: string;
  profileurl?: string;
 avatarmedium?: string;
  avatarfull?: string;
  communityvisibilitystate?: number;
  personastate?: number;
  personastateflags?: number;
  gameid?: string;
  games_played?: string[];
  lastlogoff?: number;
  loccountrycode?: string;
}

function apiError(code: string, detail: string, status: number): ApiError {
  const e = new Error(`${code}: ${detail}`) as ApiError;
  e.code = code;
  e.status = status;
  return e;
}

/** ★ 403 有两种成因：API Key 无效，或该账号的游戏隐私不是「公开」。 */
function statusCode(status: number): string {
  switch (status) {
    case 401:
      return 'unauthorized';
    case 403:
      return 'forbidden';
    case 429:
      return 'rate_limited';
    case 404:
      return 'not_found';
    case 400:
      return 'bad_request';
    default:
      return `http_${status}`;
  }
}

async function bodySuffix(res: Response): Promise<string> {
  try {
    const t = (await res.text()).trim();
    if (!t) return '';
    return `：${t.slice(0, 200)}`;
  } catch {
    return '';
  }
}
