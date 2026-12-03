package cards

import (
	"fmt"
	"testing"
	"time"
)

// The running poll shows in the state; a vote counts once a player and can
// be changed; a vote outside the poll's answers, for another poll or after
// it ends is refused.
func TestPollVote(t *testing.T) {
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, Location)
	store := &fakeStore{day: PeriodStart(now), pollVotes: map[int64]int{9: 1}}
	h := NewHandler(Options{BotToken: testToken, Store: store, Now: func() time.Time { return now }})

	state := postBody(t, h, map[string]any{"init_data": signedInit(7, now), "action": "state"})
	poll, _ := state["poll"].(map[string]any)
	if poll["key"] != "seasonal-limited" || fmt.Sprint(poll["counts"]) != "[0 1 0]" || poll["mine"] != float64(-1) {
		t.Fatalf("poll = %v", state["poll"])
	}

	vote := func(key string, choice int) map[string]any {
		return postBody(t, h, map[string]any{"init_data": signedInit(7, now), "action": "poll_vote", "event": key, "count": choice})
	}
	vote("seasonal-limited", 0)
	out := vote("seasonal-limited", 2)
	if poll, _ := out["poll"].(map[string]any); fmt.Sprint(poll["counts"]) != "[0 1 1]" || poll["mine"] != float64(2) {
		t.Fatalf("after a changed vote poll = %v", out)
	}
	for _, bad := range []struct {
		key    string
		choice int
	}{{"seasonal-limited", 3}, {"seasonal-limited", -1}, {"other", 0}} {
		if out := vote(bad.key, bad.choice); out["error"] != "bad_request" {
			t.Errorf("vote %v = %v", bad, out)
		}
	}

	now = Polls[0].Ends
	if out := vote("seasonal-limited", 0); out["error"] != "bad_request" {
		t.Errorf("vote after the end = %v", out)
	}
	if state := postBody(t, h, map[string]any{"init_data": signedInit(7, now), "action": "state"}); state["poll"] != nil {
		t.Errorf("ended poll shown: %v", state["poll"])
	}
}
