// Package steamapi 是 Steam Web API 的只读客户端。
//
// 口径：接口没给的值一律 nil（界面显示「未知」），绝不补 0；
// 网络失败与「确实没有」严格区分 —— 临时失败不写负缓存。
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

const (
	defaultTimeout = 20 * time.Second
	maxBodyBytes   = 24 << 20
)

// Error 是带错误码的 API 错误（界面按 code 分支，不解析自由文本）。
type Error struct {
	// Code 是错误码：unauthorized / privacy / invalid_key / rate_limited / network_error …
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
	// LastPlayed 是最后游玩时间。nil = 没玩过或接口没给。
	LastPlayed *time.Time `json:"-"`
	// RtimeLastPlayed 是接口给的最后游玩 unix 秒。0 = 没有。
	RtimeLastPlayed int64 `json:"rtime_last_played,omitempty"`
	// LastPlayedUnix 是接口给的最后游玩 unix 秒（另一字段名）。0 = 没有。
	LastPlayedUnix int64 `json:"last_played,omitempty"`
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
	RtimeLastPlayed int64   `json:"rtime_last_played"`
	LastPlayed      int64   `json:"last_played"`
	ImgIconURL      string  `json:"img_icon_url"`
}

type ownedGamesResponse struct {
	Response struct {
		GameCount int            `json:"game_count"`
		Games     []ownedGameRaw `json:"games"`
	} `json:"response"`
}

// OwnedGames 调用 ISteamUserStats/GetOwnedGames。
//
// 需要：API Key + 该账号的游戏隐私设置设为「公开」。
// 分页：接口一次最多给 1000 个游戏，超过时用 count/start 分批取。
func (c *Client) OwnedGames(ctx context.Context, steamID64 string) ([]OwnedGame, error) {
	if strings.TrimSpace(c.APIKey) == "" {
		return nil, &Error{Code: "no_api_key", Detail: "还没有配置 Steam Web API Key"}
	}
	if strings.TrimSpace(steamID64) == "" {
		return nil, &Error{Code: "no_account", Detail: "还没有选中 Steam 账号"}
	}

	var all []OwnedGame
	for start := 0; ; start += 1000 {
		q := url.Values{}
		q.Set("key", c.APIKey)
		q.Set("steamid", steamID64)
		q.Set("include_appinfo", "1")
		q.Set("include_played_free_games", "1")
		q.Set("count", "1000")
		q.Set("start", strconv.Itoa(start))

		var resp ownedGamesResponse
		if err := c.get(ctx, "/ISteamUserStats/GetOwnedGames/v0001/", q, &resp); err != nil {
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
				RtimeLastPlayed: g.RtimeLastPlayed,
				LastPlayedUnix:  g.LastPlayed,
				ImgIconURL:      g.ImgIconURL,
			}
			sec := g.RtimeLastPlayed
			if sec == 0 {
				sec = g.LastPlayed
			}
			if sec > 0 {
				t := time.Unix(sec, 0).UTC()
				og.LastPlayed = &t
			}
			games = append(games, og)
		}
		all = append(all, games...)
		if len(games) < 1000 {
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
	// Personastate 是在线状态（0 离线 / 1 在线 / 2 忙碌 …）。
	Personastate int `json:"personastate"`
	// GameID 是当前正在玩的 appid（空 = 没在玩）。
	GameID string `json:"gameid"`
	// GamesPlayed 是这个玩家玩过的 appid 列表。
	GamesPlayed []string `json:"games_played"`
	// LastLogoff 是最后下线时间。0 = 未知。
	LastLogoff int64 `json:"lastlogoff"`
}

// CurrentGame 返回当前正在玩的 appid；没在玩则返回 0。
func (p PlayerSummary) CurrentGame() uint32 {
	id, err := strconv.ParseUint(p.GameID, 10, 32)
	if err != nil {
		return 0
	}
	return uint32(id)
}

type playerSummariesResponse struct {
	Response struct {
		Players []PlayerSummary `json:"players"`
	} `json:"response"`
}

// PlayerSummaries 调用 ISteamUserStats/GetPlayerSummaries。
func (c *Client) PlayerSummaries(ctx context.Context, steamID64 string) ([]PlayerSummary, error) {
	if strings.TrimSpace(c.APIKey) == "" {
		return nil, &Error{Code: "no_api_key", Detail: "还没有配置 Steam Web API Key"}
	}
	q := url.Values{}
	q.Set("key", c.APIKey)
	if steamID64 != "" {
		q.Set("steamid", steamID64)
	}
	var resp playerSummariesResponse
	if err := c.get(ctx, "/ISteamUserStats/GetPlayerSummaries/v0002/", q, &resp); err != nil {
		return nil, err
	}
	return resp.Response.Players, nil
}

// get 发一次 GET 请求并把 JSON 解到 out。
func (c *Client) get(ctx context.Context, path string, q url.Values, out any) error {
	if strings.TrimSpace(c.APIKey) == "" {
		return &Error{Code: "no_api_key", Detail: "还没有配置 Steam Web API Key"}
	}
	ctx, cancel := context.WithTimeout(ctx, c.timeout())
	defer cancel()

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
			Detail: fmt.Sprintf("HTTP %d：%s", res.StatusCode, strings.TrimSpace(string(body))),
			Status: res.StatusCode,
		}
	}
	if err := json.Unmarshal(body, out); err != nil {
		return &Error{Code: "invalid_response", Detail: "响应不是合法 JSON：" + err.Error()}
	}
	return nil
}

// statusCode 把 HTTP 状态码翻译成错误码。
func statusCode(status int) string {
	switch status {
	case http.StatusUnauthorized:
		return "unauthorized"
	case http.StatusForbidden:
		return "privacy"
	case http.StatusTooManyRequests:
		return "rate_limited"
	case http.StatusNotFound:
		return "not_found"
	default:
		return fmt.Sprintf("http_%d", status)
	}
}
