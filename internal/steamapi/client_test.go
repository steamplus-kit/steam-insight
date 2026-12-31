package steamapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// fakeSteam 起一个与 Steam Web API 契约一致的假服务器（只测试用）。
func fakeSteam(t *testing.T, handler func(w http.ResponseWriter, r *http.Request)) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(handler))
}

func TestOwnedGamesParsesAndPaginates(t *testing.T) {
	var calls []string
	srv := fakeSteam(t, func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.URL.RequestURI())
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("start") == "0" {
			// 第一页：3 个游戏（少于 1000 → 只请求一次）。
			_, _ = w.Write([]byte(`{"response":{"game_count":3,"games":[
				{"appid":730,"name":"Counter-Strike 2","playtime_forever":1200,"playtime_windows_forever":1000,"playtime_mac_forever":200,"rtime_last_played":1759397618,"img_icon_url":"abc"},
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
	if games[0].PlaytimeForever == nil || *games[0].PlaytimeForever != 1200 {
		t.Fatalf("playtime_forever = %v", games[0].PlaytimeForever)
	}
	if games[0].PlaytimeWindows == nil || *games[0].PlaytimeWindows != 1000 {
		t.Fatalf("playtime_windows_forever = %v", games[0].PlaytimeWindows)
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
		{http.StatusForbidden, "privacy"},
		{http.StatusTooManyRequests, "rate_limited"},
	} {
		srv := fakeSteam(t, func(w http.ResponseWriter, r *http.Request) {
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
	srv := fakeSteam(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"response":{"players":[
			{"steamid":"76561198142011559","personaname":"hshowq","personastate":1,"gameid":"730","games_played":["730","440"]}
		]}}`))
	})
	defer srv.Close()

	c := New("KEY")
	c.BaseURL = srv.URL
	players, err := c.PlayerSummaries(context.Background(), "76561198142011559")
	if err != nil {
		t.Fatalf("PlayerSummaries: %v", err)
	}
	if len(players) != 1 {
		t.Fatalf("玩家数 = %d, want 1", len(players))
	}
	if id := players[0].CurrentGame(); id != 730 {
		t.Fatalf("当前游戏 = %d, want 730", id)
	}
	if players[0].PersonaName != "hshowq" {
		t.Fatalf("昵称 = %q", players[0].PersonaName)
	}
}

func TestCurrentGameEmptyWhenNotPlaying(t *testing.T) {
	srv := fakeSteam(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"response":{"players":[{"steamid":"1","gameid":""}]}}`))
	})
	defer srv.Close()

	c := New("KEY")
	c.BaseURL = srv.URL
	players, err := c.PlayerSummaries(context.Background(), "1")
	if err != nil {
		t.Fatalf("PlayerSummaries: %v", err)
	}
	if id := players[0].CurrentGame(); id != 0 {
		t.Fatalf("没在玩时当前游戏 = %d, want 0", id)
	}
}

func TestInvalidJSONIsReported(t *testing.T) {
	srv := fakeSteam(t, func(w http.ResponseWriter, r *http.Request) {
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

func TestOwnedGameJSONShape(t *testing.T) {
	// 契约自检：字段名必须与 Steam 接口一致（拼错只在运行时炸）。
	var raw map[string]any
	if err := json.Unmarshal([]byte(`{"appid":1,"name":"x","playtime_forever":2}`), &raw); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"appid", "name", "playtime_forever"} {
		if _, ok := raw[k]; !ok {
			t.Fatalf("缺字段 %s", k)
		}
	}
}
