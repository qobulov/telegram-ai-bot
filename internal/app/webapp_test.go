package app

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"telegram-ai-bot/internal/config"
	"telegram-ai-bot/internal/game"
	"telegram-ai-bot/internal/miniapp"
	"telegram-ai-bot/internal/storage"
)

type fakeMenuSetter struct {
	chats    []int64
	defaults int
}

func (f *fakeMenuSetter) SetChatMenuCommands(_ context.Context, chatID int64) error {
	f.chats = append(f.chats, chatID)
	return nil
}

func (f *fakeMenuSetter) SetMenuCommands(context.Context) error {
	f.defaults++
	return nil
}

// Every private chat's menu button shows the commands, the owners' too:
// theirs no longer opens the dashboard.
func TestSetMenuApp(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	setter := &fakeMenuSetter{}
	SetMenuApp(context.Background(), setter, config.Config{WebAppURL: "https://maria.example", OwnerIDs: map[int64]bool{7: true}}, logger)
	if setter.defaults != 1 || len(setter.chats) != 1 || setter.chats[0] != 7 {
		t.Errorf("menu = %+v", setter)
	}
}

// Without WEBAPP_URL the pages' functions refuse to start, naming it.
func TestPagesNeedTheirAddress(t *testing.T) {
	if _, err := NewGame(context.Background(), config.Config{TelegramToken: "1:test"}, slog.Default()); !errors.Is(err, errNoPages) {
		t.Errorf("NewGame: %v", err)
	}
	if _, err := NewStats(context.Background(), config.Config{TelegramToken: "1:test"}, slog.Default()); !errors.Is(err, errNoPages) || !strings.Contains(err.Error(), "WEBAPP_URL") {
		t.Errorf("NewStats: %v", err)
	}
}

// A serverless instance builds every handler on its one store and closes a
// handler a minute after the owners' settings replace it: what is built on
// a store it was given must leave that store open for the next handler.
func TestBuiltOnAStoreLeavesItOpen(t *testing.T) {
	env := startWebhook(t)
	env.baseEnv["WEBAPP_URL"] = "https://maria.example"
	env.baseEnv["CRON_SECRET"] = "cron-test-secret-0123"
	cfg := env.config(t)
	ctx := context.Background()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	hook, err := NewWebhookOn(ctx, cfg, env.store, logger)
	if err != nil {
		t.Fatalf("NewWebhookOn: %v", err)
	}
	hook.Close()
	job, err := NewCleanupOn(cfg, env.store, logger)
	if err != nil {
		t.Fatalf("NewCleanupOn: %v", err)
	}
	job.Close()
	// NewMeOn is left out: it starts the process's profile refresher.
	pages := map[string]func(context.Context, config.Config, *storage.Store, *slog.Logger) (*Endpoint, error){
		"stats": NewStatsOn, "game": NewGameOn, "cards": NewCardsOn, "kassa": NewKassaOn,
		"farosat": NewFarosatOn, "raid": NewRaidOn, "mafia": NewMafiaOn,
	}
	for name, build := range pages {
		endpoint, err := build(ctx, cfg, env.store, logger)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		endpoint.Close()
	}
	if err := env.store.Ping(ctx); err != nil {
		t.Fatalf("the store was closed with a handler built on it: %v", err)
	}
}

// The game's function deals a play for the link a Play press opened, which
// the webhook's service made with the same token.
func TestGameEndpointDealsAPlay(t *testing.T) {
	cfg := config.Config{TelegramToken: "1:test", TelegramAPIURL: "http://127.0.0.1:1", WebAppURL: "https://maria.example"}
	handler := gameHandler(cfg, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	for _, play := range []struct{ game, path, dealt string }{
		{game.OtinchiShortName, "/game/otinchi/", `"drain_cap":`},
	} {
		page, _ := newGame(cfg).PlayURL(play.game, game.Player{UserID: hookUser, ChatID: hookGroup, MessageID: 5})
		link, err := url.Parse(page)
		if err != nil || link.Path != play.path {
			t.Fatalf("%s: link %v, %v", play.game, link, err)
		}
		body := `{"action":"start","session":"` + link.Query().Get("s") + `"}`
		resp := httptest.NewRecorder()
		handler.ServeHTTP(resp, httptest.NewRequest(http.MethodPost, "/api/game", strings.NewReader(body)))
		if resp.Code != http.StatusOK || !strings.Contains(resp.Body.String(), play.dealt) {
			t.Errorf("%s start: %d %s", play.game, resp.Code, resp.Body.String())
		}
	}
}

// signedInitData is init data as Telegram signs it for a Mini App opened by
// userID from a link naming startParam.
func signedInitData(token string, userID int64, startParam string) string {
	fields := url.Values{
		"auth_date":   {strconv.FormatInt(time.Now().Unix(), 10)},
		"user":        {`{"id":` + strconv.FormatInt(userID, 10) + `,"first_name":"Bek"}`},
		"start_param": {startParam},
	}
	check := "auth_date=" + fields.Get("auth_date") + "\nstart_param=" + startParam + "\nuser=" + fields.Get("user")
	secret := hmac.New(sha256.New, []byte("WebAppData"))
	secret.Write([]byte(token))
	h := hmac.New(sha256.New, secret.Sum(nil))
	h.Write([]byte(check))
	fields.Set("hash", hex.EncodeToString(h.Sum(nil)))
	return fields.Encode()
}

// The dashboard's function, against the database and a Telegram that says
// the user is a member, counts the group named in the link for an owner,
// and shows it to nobody else.
func TestStatsEndpointShowsAGroupToOwners(t *testing.T) {
	env := startWebhook(t)
	env.baseEnv["WEBAPP_URL"] = "https://maria.example"
	env.baseEnv["BOT_OWNER_IDS"] = strconv.FormatInt(hookUser, 10)
	env.baseEnv["BOT_OWNER_USERNAME"] = "bek_owner"
	env.deliver(groupUpdate("920001", "salom hammaga"), hookSecret)

	endpoint, err := NewStats(context.Background(), env.config(t), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatalf("NewStats: %v", err)
	}
	defer endpoint.Close()
	body := `{"init_data":"` + signedInitData("1:test", hookUser, miniapp.GroupParam(hookGroup)) + `"}`
	resp := httptest.NewRecorder()
	endpoint.Handler.ServeHTTP(resp, httptest.NewRequest(http.MethodPost, "/api/stats", strings.NewReader(body)))
	if resp.Code != http.StatusOK || !strings.Contains(resp.Body.String(), `"messages":`) || !strings.Contains(resp.Body.String(), `"hours":[`) {
		t.Errorf("stats: %d %s", resp.Code, resp.Body.String())
	}
	member := `{"init_data":"` + signedInitData("1:test", hookUser+1, miniapp.GroupParam(hookGroup)) + `"}`
	resp = httptest.NewRecorder()
	endpoint.Handler.ServeHTTP(resp, httptest.NewRequest(http.MethodPost, "/api/stats", strings.NewReader(member)))
	if resp.Code != http.StatusForbidden {
		t.Errorf("stats for a member who is no owner: %d %s, want 403", resp.Code, resp.Body.String())
	}

	forged := `{"init_data":"` + signedInitData("2:other", hookUser, miniapp.GroupParam(hookGroup)) + `"}`
	resp = httptest.NewRecorder()
	endpoint.Handler.ServeHTTP(resp, httptest.NewRequest(http.MethodPost, "/api/stats", strings.NewReader(forged)))
	if resp.Code != http.StatusUnauthorized {
		t.Errorf("signed with another token: %d %s", resp.Code, resp.Body.String())
	}
}
