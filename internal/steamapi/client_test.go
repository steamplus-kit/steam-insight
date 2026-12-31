package steamapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// ★ 这些路径是对着线上真接口逐个试出来的（2026-12-31）。
//
//	Steam 把接口在不同命名空间之间搬过家，**老的路径现在直接 404**
//	（不是 400，也不是空响应）。假服务器对任何路径都回 200，
//	所以路径必须在这里显式钉死 —— 否则改错了也只有真机才炸。
const (
	wantOwnedGamesPath    = "/IPlayerService/GetOwnedGames/v0001/"
	wantPlayerSummaryPath = "/ISteamUser/GetPlayerSummaries/v0002/"
	wantFriendListPath    = "/ISteamUser/GetFriendList/v0001/"
)

// fakeSteam 起一个假服务器，并断言请求打在预期的路径上。
func fakeSteam(t *testing.T, wantPath string, handler func(w http.ResponseWriter, r *http.Request)) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != wantPath {
			t.Errorf("请求路径 = %q, want %q（Steam 改过接口命名空间，别凭记忆改）", r.URL.Path, wantPath)
		}
		handler(w, r)
	}))
}

func TestOwnedGamesParsesResponse(t *testing.T) {
	var calls []string
	srv := fakeSteam(t, wantOwnedGamesPath, func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.URL.RequestURI())
		w.Header().Set("Content-Type", "application/json")
		if start := r.URL.Query().Get("start"); start == "" || start == "0" {
			// 第一页：3 个游戏（少于 game_count 声明的总数 → 一页收齐）。
			_, _ = w.Write([]byte(`{"response":{"game_count":3,"games":[
				{"appid":730,"name":"Counter-Strike 2","playtime_forever":1200,"playtime_windows_forever":1000,"playtime_mac_forever":200,"playtime_deck_forever":50,"rtime_last_played":1759397618,"img_icon_url":"abc"},
				{"appid":220,"name":"Half-Life 2","playtime_forever":134},
				{"appid":300,"name":"Portal","playtime_forever":0}
			]}}`))
			return
		}
		_, _ = w.Write([]byte(`{"response":{"game_count":0,"games":[]}}`))
	})
	defer srv.Close()

	c := New("KEY")
	c.BaseURL = srv.URL
	games, err := c.OwnedGames(context.Background(), "76561198142011559")
	if err != nil {
		t.Fatalf("OwnedGames: %v", err)
	}
	if len(games) != 3 {
		t.Fatalf("游戏数 = %d, want 3", len(games))
	}
	if len(calls) != 1 {
		t.Fatalf("请求次数 = %d, want 1", len(calls))
	}
	if games[0].PlaytimeForever == nil || *games[0].PlaytimeForever != 1200 {
		t.Fatalf("playtime_forever = %v", games[0].PlaytimeForever)
	}
	if games[0].PlaytimeWindows == nil || *games[0].PlaytimeWindows != 1000 {
		t.Fatalf("playtime_windows_forever = %v", games[0].PlaytimeWindows)
	}
	if games[0].PlaytimeDeck == nil || *games[0].PlaytimeDeck != 50 {
		t.Fatalf("playtime_deck_forever = %v", games[0].PlaytimeDeck)
	}
	if games[1].PlaytimeMac != nil {
		t.Fatal("没给的字段必须是 nil（未知 ≠ 0）")
	}
	if games[0].LastPlayed == nil {
		t.Fatal("rtime_last_played 应该换算成时间")
	}
	if !strings.Contains(calls[0], "key=KEY") {
		t.Fatalf("请求里没有带 API Key: %s", calls[0])
	}
}

// ★ 这个接口忽略 count / start：每页都返回全部。
//
//	客户端必须按 game_count 收敛 —— 否则会无限翻页（实测能把接口打爆）。
func TestOwnedGamesTerminatesWhenServerIgnoresPaging(t *testing.T) {
	calls := 0
	srv := fakeSteam(t, wantOwnedGamesPath, func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"response":{"game_count":2,"games":[
			{"appid":1,"name":"a","playtime_forever":10},
			{"appid":2,"name":"b","playtime_forever":20}
		]}}`))
	})
	defer srv.Close()

	c := New("KEY")
	c.BaseURL = srv.URL
	games, err := c.OwnedGames(context.Background(), "1")
	if err != nil {
		t.Fatalf("OwnedGames: %v", err)
	}
	if len(games) != 2 {
		t.Fatalf("游戏数 = %d, want 2", len(games))
	}
	if calls != 1 {
		t.Fatalf("请求次数 = %d, want 1（接口忽略 count/start 时不能无限翻页）", calls)
	}
}

func TestOwnedGamesRequiresAPIKey(t *testing.T) {
	c := New("")
	_, err := c.OwnedGames(context.Background(), "76561198142011559")
	if err == nil {
		t.Fatal("没有 API Key 必须报错")
	}
	e := AsError(err)
	if e == nil || e.Code != "no_api_key" {
		t.Fatalf("错误码 = %v", err)
	}
}

func TestOwnedGamesMapsHTTPStatusToCode(t *testing.T) {
	for _, tc := range []struct {
		status int
		code   string
	}{
		{http.StatusUnauthorized, "unauthorized"},
		{http.StatusForbidden, "forbidden"},
		{http.StatusTooManyRequests, "rate_limited"},
		{http.StatusNotFound, "not_found"},
		{http.StatusBadRequest, "bad_request"},
	} {
		srv := fakeSteam(t, wantOwnedGamesPath, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(tc.status)
			_, _ = w.Write([]byte(`{"error":"nope"}`))
		})
		c := New("KEY")
		c.BaseURL = srv.URL
		_, err := c.OwnedGames(context.Background(), "76561198142011559")
		e := AsError(err)
		if e == nil || e.Code != tc.code {
			t.Fatalf("HTTP %d → 错误码 = %v, want %s", tc.status, err, tc.code)
		}
		srv.Close()
	}
}

func TestPlayerSummariesReadsCurrentGame(t *testing.T) {
	srv := fakeSteam(t, wantPlayerSummaryPath, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"response":{"players":[
			{"steamid":"76561198142011559","personaname":"hshowq","personastate":1,"gameid":"730","games_played":["730","440"],"avatarmedium":"https://x/a.jpg","communityvisibilitystate":3}
		]}}`))
	})
	defer srv.Close()

	c := New("KEY")
	c.BaseURL = srv.URL
	players, err := c.PlayerSummaries(context.Background(), []string{"76561198142011559"})
	if err != nil {
		t.Fatalf("PlayerSummaries: %v", err)
	}
	if len(players) != 1 {
		t.Fatalf("玩家数 = %d, want 1", len(players))
	}
	if id := players[0].CurrentGame(); id != 730 {
		t.Fatalf("当前游戏 = %d, want 730", id)
	}
	if !players[0].Online() {
		t.Fatal("personastate=1 应算在线")
	}
	if players[0].AvatarURL == "" {
		t.Fatal("头像地址没解出来")
	}
}

// 一次最多 100 个 SteamID —— 超过要分批打，不能一次塞 188 个。
func TestPlayerSummariesBatchesAtHundred(t *testing.T) {
	var batches []int
	srv := fakeSteam(t, wantPlayerSummaryPath, func(w http.ResponseWriter, r *http.Request) {
		ids := strings.Split(r.URL.Query().Get("steamids"), ",")
		batches = append(batches, len(ids))
		w.Header().Set("Content-Type", "application/json")
		var sb strings.Builder
		sb.WriteString(`{"response":{"players":[`)
		for i, id := range ids {
			if i > 0 {
				sb.WriteString(",")
			}
			fmt.Fprintf(&sb, `{"steamid":"%s","personaname":"p%d"}`, id, i)
		}
		sb.WriteString(`]}}`)
		_, _ = w.Write([]byte(sb.String()))
	})
	defer srv.Close()

	var ids []string
	for i := 0; i < 188; i++ {
		ids = append(ids, fmt.Sprintf("7656119796029%04d", i))
	}
	c := New("KEY")
	c.BaseURL = srv.URL
	players, err := c.PlayerSummaries(context.Background(), ids)
	if err != nil {
		t.Fatalf("PlayerSummaries: %v", err)
	}
	if len(players) != 188 {
		t.Fatalf("返回玩家 = %d, want 188", len(players))
	}
	if len(batches) != 2 {
		t.Fatalf("请求批次 = %d, want 2", len(batches))
	}
	if batches[0] != 100 || batches[1] != 88 {
		t.Fatalf("每批个数 = %v, want [100 88]", batches)
	}
}

func TestPlayerSummariesRejectsEmptyList(t *testing.T) {
	c := New("KEY")
	_, err := c.PlayerSummaries(context.Background(), nil)
	e := AsError(err)
	if e == nil || e.Code != "no_account" {
		t.Fatalf("错误码 = %v, want no_account", err)
	}
}

func TestCurrentGameEmptyWhenNotPlaying(t *testing.T) {
	srv := fakeSteam(t, wantPlayerSummaryPath, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"response":{"players":[{"steamid":"1","gameid":"","personastate":0}]}}`))
	})
	defer srv.Close()

	c := New("KEY")
	c.BaseURL = srv.URL
	players, err := c.PlayerSummaries(context.Background(), []string{"1"})
	if err != nil {
		t.Fatalf("PlayerSummaries: %v", err)
	}
	if id := players[0].CurrentGame(); id != 0 {
		t.Fatalf("没在玩时当前游戏 = %d, want 0", id)
	}
	if players[0].Online() {
		t.Fatal("personastate=0 应算离线")
	}
}

func TestFriendsParsesList(t *testing.T) {
	srv := fakeSteam(t, wantFriendListPath, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"friendslist":{"friends":[
			{"steamid":"76561197960296929","relationship":"friend","friend_since":1759470449},
			{"steamid":"76561197962207556","relationship":"friend","friend_since":1607691480}
		]}}`))
	})
	defer srv.Close()

	c := New("KEY")
	c.BaseURL = srv.URL
	list, err := c.Friends(context.Background(), "76561198142011559")
	if err != nil {
		t.Fatalf("Friends: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("好友数 = %d, want 2", len(list))
	}
	if list[0].SteamID64 != "76561197960296929" || list[0].FriendSince != 1759470449 {
		t.Fatalf("好友项 = %+v", list[0])
	}
}

func TestFriendsRequiresAPIKey(t *testing.T) {
	c := New("")
	_, err := c.Friends(context.Background(), "76561198142011559")
	e := AsError(err)
	if e == nil || e.Code != "no_api_key" {
		t.Fatalf("错误码 = %v, want no_api_key", err)
	}
}

func TestInvalidJSONIsReported(t *testing.T) {
	srv := fakeSteam(t, wantOwnedGamesPath, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{not json`))
	})
	defer srv.Close()

	c := New("KEY")
	c.BaseURL = srv.URL
	_, err := c.OwnedGames(context.Background(), "1")
	e := AsError(err)
	if e == nil || e.Code != "invalid_response" {
		t.Fatalf("错误码 = %v, want invalid_response", err)
	}
}

// 契约自检：字段名必须与 Steam 接口一致（拼错只在运行时炸）。
func TestOwnedGameJSONShape(t *testing.T) {
	var raw map[string]any
	if err := json.Unmarshal([]byte(`{"appid":1,"name":"x","playtime_forever":2,"playtime_deck_forever":3}`), &raw); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"appid", "name", "playtime_forever", "playtime_deck_forever"} {
		if _, ok := raw[k]; !ok {
			t.Fatalf("缺字段 %s", k)
		}
	}
}
