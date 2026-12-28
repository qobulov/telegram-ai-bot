package cards

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"telegram-ai-bot/internal/storage"
)

func postBody(t *testing.T, h http.Handler, body map[string]any) map[string]any {
	t.Helper()
	raw, _ := json.Marshal(body)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/cards", strings.NewReader(string(raw))))
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return out
}

// A letter's boxes go to the inventory once; each box opens once, its
// prize drawn by the box's odds; the state counts both for the 🎒 badge.
func TestInboxMailAndBoxes(t *testing.T) {
	now := time.Now()
	store := &fakeStore{mail: []storage.CardMail{{ID: 5, UserID: 7, Note: "Sovg'a", Box: "box", Boxes: 2, Tokens: 3}}}
	h := NewHandler(Options{BotToken: testToken, Store: store, Now: func() time.Time { return now }, BoxRoll: func(n int) int { return n - 1 }})
	init := signedInit(7, now)

	state := postBody(t, h, map[string]any{"init_data": init, "action": "state"})
	if inbox, _ := state["inbox"].(map[string]any); inbox["mail"] != 1.0 || inbox["boxes"] != 0.0 {
		t.Fatalf("state inbox = %v", state["inbox"])
	}
	in := postBody(t, h, map[string]any{"init_data": init, "action": "inbox"})
	if mail := in["mail"].([]any); len(mail) != 1 || mail[0].(map[string]any)["note"] != "Sovg'a" {
		t.Fatalf("inbox = %v", in)
	}
	claim := postBody(t, h, map[string]any{"init_data": init, "action": "mail_claim", "offer": 5})
	if claim["boxes"] != 2.0 || claim["tokens_given"] != 3.0 {
		t.Fatalf("claim = %v", claim)
	}
	if again := postBody(t, h, map[string]any{"init_data": init, "action": "mail_claim", "offer": 5}); again["refused"] != "claimed" {
		t.Fatalf("a second claim = %v", again)
	}
	open := postBody(t, h, map[string]any{"init_data": init, "action": "box_open", "item": "box"})
	if open["won"] != 5000.0 || open["left"] != 1.0 || open["least"] != 1800.0 {
		t.Fatalf("open = %v", open)
	}
	postBody(t, h, map[string]any{"init_data": init, "action": "box_open", "item": "box"})
	if none := postBody(t, h, map[string]any{"init_data": init, "action": "box_open", "item": "box"}); none["refused"] != "none" {
		t.Fatalf("a third open = %v", none)
	}
	if bad := postBody(t, h, map[string]any{"init_data": init, "action": "box_open", "item": "c300"}); bad["error"] == nil {
		t.Fatalf("a plain pack opened as a box: %v", bad)
	}
}

// Every letter waiting is claimed with one request, its answer the gifts
// together; with none waiting it is refused.
func TestMailClaimAll(t *testing.T) {
	now := time.Now()
	store := &fakeStore{mail: []storage.CardMail{
		{ID: 5, UserID: 7, Box: "box", Boxes: 2, Tokens: 3},
		{ID: 6, UserID: 7, Tokens: 4, Crystals: 100},
	}}
	h := NewHandler(Options{BotToken: testToken, Store: store, Now: func() time.Time { return now }})
	body := map[string]any{"init_data": signedInit(7, now), "action": "mail_claim_all"}
	got := postBody(t, h, body)
	if got["letters"] != 2.0 || got["boxes"] != 2.0 || got["tokens_given"] != 7.0 || got["crystals_given"] != 100.0 {
		t.Fatalf("claim all = %v", got)
	}
	if again := postBody(t, h, body); again["refused"] != "claimed" {
		t.Fatalf("a second claim of all = %v", again)
	}
}

// All boxes held open with one request, each prize drawn by itself; with
// none left it is refused.
func TestBoxOpenAll(t *testing.T) {
	now := time.Now()
	store := &fakeStore{boxes: map[string]int{"box": 3}}
	rolls := 0
	h := NewHandler(Options{BotToken: testToken, Store: store, Now: func() time.Time { return now }, BoxRoll: func(n int) int {
		rolls++
		if rolls == 2 {
			return n - 1
		}
		return 0
	}})
	body := map[string]any{"init_data": signedInit(7, now), "action": "box_open_all", "item": "box"}
	got := postBody(t, h, body)
	if won, _ := got["won"].([]any); len(won) != 3 || won[0] != 1800.0 || won[1] != 5000.0 || won[2] != 1800.0 || got["shards"] != 8600.0 {
		t.Fatalf("open all = %v", got)
	}
	if again := postBody(t, h, body); again["refused"] != "none" {
		t.Fatalf("a second open of all = %v", again)
	}
	body["item"] = "c300"
	if bad := postBody(t, h, body); bad["error"] == nil {
		t.Fatalf("a plain pack opened as a box: %v", bad)
	}
}

// Opening the app while an event runs mails its gift, so a player who
// begins during the event gets it too; an event over or with no gift
// mails none.
func TestStateGivesRunningEventsGifts(t *testing.T) {
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, Location) // Dragon Ball runs, Black Clover is over
	store := &fakeStore{day: PeriodStart(now)}
	h := NewHandler(Options{BotToken: testToken, Store: store, Now: func() time.Time { return now }})
	postBody(t, h, map[string]any{"init_data": signedInit(7, now), "action": "state"})
	if len(store.eventGifts) != 1 {
		t.Fatalf("gifts mailed = %v", store.eventGifts)
	}
	gift := store.eventGifts["dragon-ball"]
	if gift.UserID != 7 || gift.Box != "box" || gift.Boxes != 2 || gift.Note == "" {
		t.Fatalf("Dragon Ball's gift = %+v", gift)
	}
}
