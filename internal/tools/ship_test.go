package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"telegram-ai-bot/internal/ai"
	"telegram-ai-bot/internal/storage"
)

func TestShip(t *testing.T) {
	const otherID = int64(3)
	tool := ShipTool(MemberInfoOptions{Store: fakeMemberInfo{}, Telegram: fakeGroupInfo{},
		Tokens: func(p storage.CardPlayer, _ time.Time) int { return p.Tokens },
		Photo: func(_ context.Context, id int64) ([]byte, string, bool, error) {
			return []byte("JPEG"), "photo", true, nil
		},
		Eyes: &fakeEyes{}})
	replied := WithTurn(context.Background(), Caller{UserID: userID, ChatID: groupA, Human: true, Target: &Target{UserID: otherID}}, &Sink{})
	got, err := tool.Run(replied, json.RawMessage(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	out := got.(map[string]any)
	percent := out["percent"].(int)
	if percent < 0 || percent > 100 {
		t.Errorf("percent = %d", percent)
	}
	if tag, _ := out["second"].(map[string]any)["tag"].(string); tag == "" {
		t.Errorf("no tag in %v", out["second"])
	}
	if out["first"].(map[string]any)["photo"].(map[string]any)["shows"] == nil {
		t.Errorf("no photo in %v", out["first"])
	}
	if shipPercent(userID, otherID, time.Now()) != shipPercent(otherID, userID, time.Now()) {
		t.Error("the percent depends on who comes first")
	}
	day := time.Date(2026, 11, 25, 9, 0, 0, 0, time.UTC)
	if shipPercent(userID, otherID, day) != shipPercent(userID, otherID, day.Add(10*time.Hour)) {
		t.Error("the percent changed within the day")
	}
	alone := WithTurn(context.Background(), Caller{UserID: userID, ChatID: groupA, Human: true}, &Sink{})
	if _, err := tool.Run(alone, json.RawMessage(`{}`)); err == nil {
		t.Error("a match with no one named was answered")
	}
	// At random, the asker is matched with another who wrote lately.
	if got, err := tool.Run(alone, json.RawMessage(`{"random":true}`)); err != nil || got.(map[string]any)["second"] == nil {
		t.Errorf("random = %v, %v", got, err)
	}
	if a, b, err := randomPair(context.Background(), MemberInfoOptions{Store: fakeMemberInfo{}}, Caller{UserID: userID, ChatID: groupA}); err != nil || a != userID || b != 3 {
		t.Errorf("random pair = %d, %d, %v; want the asker and member 3", a, b, err)
	}
	twice := WithTurn(context.Background(), Caller{UserID: userID, ChatID: groupA, Human: true, Mentions: []Mention{{UserID: otherID}, {UserID: otherID}}}, &Sink{})
	if _, err := tool.Run(twice, json.RawMessage(`{}`)); err == nil {
		t.Error("one member matched with themselves")
	}
}

// pairedEyes answers a look only once a second look has begun, or after
// two seconds, so ship is quick only if it looks at both photos at once.
type pairedEyes struct {
	looks *atomic.Int32
	both  chan struct{}
}

func (e pairedEyes) Complete(_ context.Context, _ ai.Request) (ai.Message, error) {
	if e.looks.Add(1) == 2 {
		close(e.both)
	}
	select {
	case <-e.both:
	case <-time.After(2 * time.Second):
	}
	return ai.Message{Content: "A cat."}, nil
}

func TestShipLooksAtBothPhotosAtOnce(t *testing.T) {
	tool := ShipTool(MemberInfoOptions{Store: fakeMemberInfo{}, Telegram: fakeGroupInfo{},
		Tokens: func(p storage.CardPlayer, _ time.Time) int { return p.Tokens },
		Photo: func(_ context.Context, id int64) ([]byte, string, bool, error) {
			return []byte("JPEG"), fmt.Sprint("photo", id), true, nil
		},
		Eyes: pairedEyes{looks: &atomic.Int32{}, both: make(chan struct{})}})
	replied := WithTurn(context.Background(), Caller{UserID: userID, ChatID: groupA, Human: true, Target: &Target{UserID: 3}}, &Sink{})
	start := time.Now()
	if _, err := tool.Run(replied, json.RawMessage(`{}`)); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); took > time.Second {
		t.Errorf("ship took %v: the photos were looked at one after the other", took)
	}
}
