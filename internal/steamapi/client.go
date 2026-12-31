// Package steamapi 是 Steam Web API 的只读客户端。
//
// 口径：接口没给的值一律 nil（界面显示「未知」），绝不补 0；
// 网络失败与「确实没有」严格区分 —— 临时失败不写负缓存。
//
// ★ 接口路径会变：Steam 把接口在不同命名空间之间搬过家，
//
//	老的路径现在直接 404（不是 400，也不是空响应）。下面的路径常量是
//	对着线上真接口逐个试出来的，别凭记忆改回去。
package steamapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// BaseURL 是 Steam Web API 的根地址。
const BaseURL = "https://api.steampowered.com"

// 接口路径（对着线上真接口验证过）。
const (
	// PathOwnedGames 是「拥有游戏 + 累计时长」的接口。
	//
	// ★ 曾经是 ISteamUserStats/GetOwnedGames/v0001/ —— 那个路径现在 404，
	//   现行路径在 IPlayerService 命名空间下。
	PathOwnedGames = "/IPlayerService/GetOwnedGames/v0001/"
	// PathPlayerSummaries 是「玩家状态」批量查询的接口。
	//
	// ★ 曾经是 ISteamUserStats/GetPlayerSummaries/v0002/ —— 那个路径现在 404，
	//   现行路径在 ISteamUser 命名空间下。
	//   必须显式传 steamids（最多 100 个一批）；不传 steamids 会 400。
	PathPlayerSummaries = "/ISteamUser/GetPlayerSummaries/v0002/"
	// PathFriendList 是「好友列表」的接口（只给 SteamID64，不给昵称）。
	PathFriendList = "/ISteamUser/GetFriendList/v0001/"
)

// BatchLimit 是一次批量查询的 SteamID 上限。
const BatchLimit = 100

const (
	defaultTimeout = 20 * time.Second
	// slowDefaultTimeout 是慢接口的超时（GetOwnedGames 一次要 4~8 秒）。
	slowDefaultTimeout = 60 * time.Second
	maxBodyBytes       = 24 << 20
)

// Error 是带错误码的 API 错误（界面按 code 分支，不解析自由文本）。
type Error struct {
	// Code 是错误码：unauthorized / forbidden / rate_limited / network_error …
	Code string
	// Detail 是给人看的细节。
	Detail string
	// Status 是 HTTP 状态码（0 = 没有响应）。
	Status int
}

func (e *Error) Error() string {
	if e.Detail == "" {
		return e.Code
	}
	return e.Code + ": " + e.Detail
}

// AsError 把任意 error 转成 *Error（不是则返回 nil）。
func AsError(err error) *Error {
	var e *Error
	if errors.As(err, &e) {
		return e
	}
	return nil
}

// Client 是 Steam Web API 的只读客户端。
type Client struct {
	// APIKey 是用户的 Steam Web API Key（只存本机钥匙串，绝不入库）。
	APIKey string
	// HTTP 可注入（测试用）。
	HTTP *http.Client
	// Timeout 是单次请求超时。
	Timeout time.Duration
	// BaseURL 可注入（测试用假服务器）。
	BaseURL string
}

// New 构造客户端。
func New(apiKey string) *Client { return &Client{APIKey: strings.TrimSpace(apiKey)} }

func (c *Client) baseURL() string {
	if c.BaseURL != "" {
		return strings.TrimRight(c.BaseURL, "/")
	}
	return BaseURL
}

func (c *Client) timeout() time.Duration {
	if c.Timeout > 0 {
		return c.Timeout
	}
	return defaultTimeout
}

// slowTimeout 是慢接口（GetOwnedGames）的超时：它一次要几秒到几十秒。
func (c *Client) slowTimeout() time.Duration {
	if c.Timeout > 0 {
		return c.Timeout
	}
	return slowDefaultTimeout
}

func (c *Client) httpClient() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: c.timeout()}
}

// OwnedGame 是 GetOwnedGames 返回的一个游戏。
type OwnedGame struct {
	// AppID 是应用 ID。
	AppID uint32 `json:"appid"`
	// Name 是商店里的游戏名。
	Name string `json:"name"`
	// PlaytimeForever 是跨设备累计时长（分钟）。nil = 接口没给。
	PlaytimeForever *uint64 `json:"playtime_forever,omitempty"`
	// PlaytimeWindows 是 Windows 累计时长（分钟）。
	PlaytimeWindows *uint64 `json:"playtime_windows_forever,omitempty"`
	// PlaytimeMac 是 macOS 累计时长（分钟）。
	PlaytimeMac *uint64 `json:"playtime_mac_forever,omitempty"`
	// PlaytimeLinux 是 Linux 累计时长（分钟）。
	PlaytimeLinux *uint64 `json:"playtime_linux_forever,omitempty"`
	// PlaytimeDeck 是 Steam Deck 累计时长（分钟）。
	PlaytimeDeck *uint64 `json:"playtime_deck_forever,omitempty"`
	// LastPlayed 是最后游玩时间。nil = 没玩过或接口没给。
	LastPlayed *time.Time `json:"-"`
	// RtimeLastPlayed 是接口给的最后游玩 unix 秒。0 = 没有。
	RtimeLastPlayed int64 `json:"rtime_last_played,omitempty"`
	// ImgIconURL 是图标地址。
	ImgIconURL string `json:"img_icon_url,omitempty"`
}

// ownedGameRaw 是接口的原始形状（秒与分钟的字段类型不同，必须分开收）。
type ownedGameRaw struct {
	AppID           uint32  `json:"appid"`
	Name            string  `json:"name"`
	PlaytimeForever *uint64 `json:"playtime_forever"`
	PlaytimeWindows *uint64 `json:"playtime_windows_forever"`
	PlaytimeMac     *uint64 `json:"playtime_mac_forever"`
	PlaytimeLinux   *uint64 `json:"playtime_linux_forever"`
	PlaytimeDeck    *uint64 `json:"playtime_deck_forever"`
	RtimeLastPlayed int64   `json:"rtime_last_played"`
	ImgIconURL      string  `json:"img_icon_url"`
}

type ownedGamesResponse struct {
	Response struct {
		GameCount int            `json:"game_count"`
		Games     []ownedGameRaw `json:"games"`
	} `json:"response"`
}

// OwnedGames 调用 IPlayerService/GetOwnedGames。
//
// 需要：API Key + 该账号的游戏隐私设置设为「公开」。
//
// ★ 这个接口**忽略 count / start**：实测一次就返回全部游戏
//
//	（本机 2677 款，带 appinfo 时 842KB，单次要 4~8 秒）。
//	照老接口那样按 count/start 翻页会**无限翻页**（每页都返回全部，
//	永远达不到「少于 1000 就停」的条件）—— 所以这里按 game_count 收敛。
//
// ★ 必须带 include_appinfo=1：没有它接口**不给游戏名**（只有 appid 与时长）。
func (c *Client) OwnedGames(ctx context.Context, steamID64 string) ([]OwnedGame, error) {
	if strings.TrimSpace(c.APIKey) == "" {
		return nil, &Error{Code: "no_api_key", Detail: "还没有配置 Steam Web API Key"}
	}
	if strings.TrimSpace(steamID64) == "" {
		return nil, &Error{Code: "no_account", Detail: "还没有选中 Steam 账号"}
	}

	// 这个接口慢：给足超时（默认 60 秒）。
	ctx, cancel := context.WithTimeout(ctx, c.slowTimeout())
	defer cancel()

	var all []OwnedGame
	for start := 0; ; {
		q := url.Values{}
		q.Set("key", c.APIKey)
		q.Set("steamid", steamID64)
		q.Set("include_appinfo", "1")
		q.Set("include_played_free_games", "1")
		if start > 0 {
			q.Set("start", strconv.Itoa(start))
		}

		var resp ownedGamesResponse
		if err := c.get(ctx, PathOwnedGames, q, &resp); err != nil {
			return nil, err
		}
		games := make([]OwnedGame, 0, len(resp.Response.Games))
		for _, g := range resp.Response.Games {
			og := OwnedGame{
				AppID:           g.AppID,
				Name:            g.Name,
				PlaytimeForever: g.PlaytimeForever,
				PlaytimeWindows: g.PlaytimeWindows,
				PlaytimeMac:     g.PlaytimeMac,
				PlaytimeLinux:   g.PlaytimeLinux,
				PlaytimeDeck:    g.PlaytimeDeck,
				RtimeLastPlayed: g.RtimeLastPlayed,
				ImgIconURL:      g.ImgIconURL,
			}
			if g.RtimeLastPlayed > 0 {
				t := time.Unix(g.RtimeLastPlayed, 0).UTC()
				og.LastPlayed = &t
			}
			games = append(games, og)
		}
		all = append(all, games...)

		// 收口条件：接口报的总数收齐了，或这页是空的。
		total := resp.Response.GameCount
		if len(games) == 0 {
			break
		}
		if total > 0 && len(all) >= total {
			break
		}
		start += len(games)
		// 兜底：接口行为再变也不能无限翻页。
		if start > 200000 {
			break
		}
	}
	return all, nil
}

// PlayerSummary 是 GetPlayerSummaries 返回的一个玩家。
type PlayerSummary struct {
	// SteamID64 是 64 位 Steam ID。
	SteamID64 string `json:"steamid"`
	// PersonaName 是昵称。
	PersonaName string `json:"personaname"`
	// ProfileURL 是个人资料页地址。
	ProfileURL string `json:"profileurl"`
	// AvatarURL 是头像地址（medium）。
	AvatarURL string `json:"avatarmedium"`
	// AvatarFullURL 是大头像地址。
	AvatarFullURL string `json:"avatarfull"`
	// CommunityVisibilityState 是社区可见性（3 = 公开）。
	CommunityVisibilityState int `json:"communityvisibilitystate"`
	// PersonaState 是在线状态（0 离线 / 1 在线 / 2 忙碌 / 3 离开 / 4 找交易 / 5 找队友 / 6 隐身 / 7 挂起）。
	PersonaState int `json:"personastate"`
	// PersonaStateFlags 是状态附加标志。
	PersonaStateFlags int `json:"personastateflags"`
	// GameID 是当前正在玩的 appid（空 = 没在玩）。
	GameID string `json:"gameid"`
	// GamesPlayed 是这个玩家玩过的 appid 列表。
	GamesPlayed []string `json:"games_played"`
	// LastLogoff 是最后下线时间。0 = 未知。
	LastLogoff int64 `json:"lastlogoff"`
	// LocCountryCode 是所在国家码。
	LocCountryCode string `json:"loccountrycode"`
}

// CurrentGame 返回当前正在玩的 appid；没在玩则返回 0。
func (p PlayerSummary) CurrentGame() uint32 {
	id, err := strconv.ParseUint(p.GameID, 10, 32)
	if err != nil {
		return 0
	}
	return uint32(id)
}

// Online 判断是否在线（personastate 0 = 离线）。
func (p PlayerSummary) Online() bool { return p.PersonaState != 0 }

// PlayerSummaries 调用 ISteamUser/GetPlayerSummaries 批量查询玩家状态。
//
// steamIDs 为空时返回错误（Steam 不接受「不带 steamids」的请求，会 400）。
// 每批最多 100 个 SteamID。
func (c *Client) PlayerSummaries(ctx context.Context, steamIDs []string) ([]PlayerSummary, error) {
	if strings.TrimSpace(c.APIKey) == "" {
		return nil, &Error{Code: "no_api_key", Detail: "还没有配置 Steam Web API Key"}
	}
	if len(steamIDs) == 0 {
		return nil, &Error{Code: "no_account", Detail: "没有要查询的 SteamID"}
	}

	var out []PlayerSummary
	for i := 0; i < len(steamIDs); i += BatchLimit {
		end := i + BatchLimit
		if end > len(steamIDs) {
			end = len(steamIDs)
		}
		q := url.Values{}
		q.Set("key", c.APIKey)
		q.Set("steamids", strings.Join(steamIDs[i:end], ","))

		var resp playerSummariesResponse
		if err := c.get(ctx, PathPlayerSummaries, q, &resp); err != nil {
			return nil, err
		}
		out = append(out, resp.Response.Players...)
	}
	return out, nil
}

// Friend 是好友列表里的一项（接口不给昵称，要昵称得再查 PlayerSummaries）。
type Friend struct {
	// SteamID64 是 64 位 Steam ID。
	SteamID64 string `json:"steamid"`
	// Relationship 是关系类型（friend / topfriend 等）。
	Relationship string `json:"relationship"`
	// FriendSince 是成为好友的时间（unix 秒）。
	FriendSince int64 `json:"friend_since"`
}

type friendListResponse struct {
	FriendsList struct {
		Friends []Friend `json:"friends"`
	} `json:"friendslist"`
}

// Friends 调用 ISteamUser/GetFriendList 取本账号的好友列表。
func (c *Client) Friends(ctx context.Context, steamID64 string) ([]Friend, error) {
	if strings.TrimSpace(c.APIKey) == "" {
		return nil, &Error{Code: "no_api_key", Detail: "还没有配置 Steam Web API Key"}
	}
	if strings.TrimSpace(steamID64) == "" {
		return nil, &Error{Code: "no_account", Detail: "还没有选中 Steam 账号"}
	}
	q := url.Values{}
	q.Set("key", c.APIKey)
	q.Set("steamid", steamID64)
	q.Set("relationships", "all")

	var resp friendListResponse
	if err := c.get(ctx, PathFriendList, q, &resp); err != nil {
		return nil, err
	}
	return resp.FriendsList.Friends, nil
}

type playerSummariesResponse struct {
	Response struct {
		Players []PlayerSummary `json:"players"`
	} `json:"response"`
}

// get 发一次 GET 请求并把 JSON 解到 out。
func (c *Client) get(ctx context.Context, path string, q url.Values, out any) error {
	if strings.TrimSpace(c.APIKey) == "" {
		return &Error{Code: "no_api_key", Detail: "还没有配置 Steam Web API Key"}
	}
	// ★ 调用方给了更长的截止时间就别用短的把它压回去
	//   （慢接口自己会包 60 秒的 context）。
	if _, has := ctx.Deadline(); !has {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, c.timeout())
		defer cancel()
	}

	u := c.baseURL() + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return &Error{Code: "invalid", Detail: err.Error()}
	}
	req.Header.Set("Accept", "application/json")
	res, err := c.httpClient().Do(req)
	if err != nil {
		code := "network_error"
		if errors.Is(err, context.DeadlineExceeded) {
			code = "timeout"
		}
		if errors.Is(err, context.Canceled) {
			code = "canceled"
		}
		return &Error{Code: code, Detail: err.Error()}
	}
	defer res.Body.Close()

	body, err := io.ReadAll(io.LimitReader(res.Body, maxBodyBytes+1))
	if err != nil {
		return &Error{Code: "network_error", Detail: err.Error()}
	}
	if len(body) > maxBodyBytes {
		return &Error{Code: "invalid_response", Detail: "响应体超过 24MB 上限"}
	}
	if res.StatusCode != http.StatusOK {
		return &Error{
			Code:   statusCode(res.StatusCode),
			Detail: fmt.Sprintf("HTTP %d%s", res.StatusCode, bodySuffix(body)),
			Status: res.StatusCode,
		}
	}
	if err := json.Unmarshal(body, out); err != nil {
		return &Error{Code: "invalid_response", Detail: "响应不是合法 JSON：" + err.Error()}
	}
	return nil
}

// bodySuffix 截一小段响应体放进错误详情（空响应体就不加）。
func bodySuffix(body []byte) string {
	s := strings.TrimSpace(string(body))
	if s == "" {
		return ""
	}
	if len(s) > 200 {
		s = s[:200]
	}
	return "：" + s
}

// statusCode 把 HTTP 状态码翻译成错误码。
//
// ★ 403 有两种成因：API Key 无效，或该账号的游戏隐私不是「公开」；
//
//	Steam 对这两种都回 403 且不区分，所以提示里两种都要写。
func statusCode(status int) string {
	switch status {
	case http.StatusUnauthorized:
		return "unauthorized"
	case http.StatusForbidden:
		return "forbidden"
	case http.StatusTooManyRequests:
		return "rate_limited"
	case http.StatusNotFound:
		return "not_found"
	case http.StatusBadRequest:
		return "bad_request"
	default:
		return fmt.Sprintf("http_%d", status)
	}
}
