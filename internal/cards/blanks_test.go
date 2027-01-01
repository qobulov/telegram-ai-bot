package cards

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// A page that knows the catalog's mark gets only the cards held; one that
// does not, or knows an old one, gets them all with the mark.
func TestStateLeavesOutTheBlanksAPageKeeps(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	h := NewHandler(Options{BotToken: testToken, Store: &fakeStore{}, Now: func() time.Time { return now }})
	state := func(known string) map[string]any {
		body, _ := json.Marshal(map[string]any{"init_data": signedInit(7, now), "action": "state", "known": known})
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/cards", strings.NewReader(string(body))))
		var out map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != http.StatusOK {
			t.Fatalf("state = %d %s", rec.Code, rec.Body)
		}
		return out
	}
	all := state("")
	cards, mark := all["cards"].([]any), all["blanks"].(string)
	if mark == "" || all["held_only"] != nil {
		t.Fatalf("a first state = mark %q, held_only %v", mark, all["held_only"])
	}
	held := 0
	for _, c := range cards {
		if c.(map[string]any)["count"].(float64) > 0 {
			held++
		}
	}
	if held == 0 || held == len(cards) {
		t.Fatalf("held %d of %d: the test needs both kinds", held, len(cards))
	}
	if old := state("old"); len(old["cards"].([]any)) != len(cards) || old["held_only"] != nil {
		t.Errorf("an old mark brought %d cards, want all %d", len(old["cards"].([]any)), len(cards))
	}
	if short := state(mark); len(short["cards"].([]any)) != held || short["held_only"] != true || short["blanks"] != mark {
		t.Errorf("a known mark brought %d cards, held_only %v; want the %d held", len(short["cards"].([]any)), short["held_only"], held)
	}
}
