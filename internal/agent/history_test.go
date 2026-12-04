package agent

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"telegram-ai-bot/internal/ai"
	"telegram-ai-bot/internal/storage"
)

func user(content string) ai.Message {
	return ai.Message{Role: ai.RoleUser, Content: content}
}

func result(id string) ai.Message {
	return ai.Message{Role: ai.RoleTool, ToolCallID: id, Content: "{}"}
}

func TestSanitize(t *testing.T) {
	cases := map[string]struct {
		history []ai.Message
		want    []ai.Message
	}{
		"empty": {},
		"plain conversation is kept": {
			history: []ai.Message{user("q"), text("a")},
			want:    []ai.Message{user("q"), text("a")},
		},
		"leading assistant message is dropped": {
			history: []ai.Message{text("a0"), user("q"), text("a")},
			want:    []ai.Message{user("q"), text("a")},
		},
		"leading tool results are dropped": {
			history: []ai.Message{result("x"), text("a0"), user("q")},
			want:    []ai.Message{user("q")},
		},
		"leading tool exchange without its question is dropped": {
			history: []ai.Message{toolCall("x"), result("x"), text("a0"), user("q")},
			want:    []ai.Message{user("q")},
		},
		"complete tool exchange is kept": {
			history: []ai.Message{user("q"), toolCall("x", "y"), result("x"), result("y"), text("a")},
			want:    []ai.Message{user("q"), toolCall("x", "y"), result("x"), result("y"), text("a")},
		},
		"tool exchange missing a result is dropped with its partial results": {
			history: []ai.Message{user("q"), toolCall("x", "y"), result("x"), text("a"), user("q2")},
			want:    []ai.Message{user("q"), text("a"), user("q2")},
		},
		"tool exchange with a mismatched result is dropped": {
			history: []ai.Message{user("q"), toolCall("x"), result("other"), text("a")},
			want:    []ai.Message{user("q"), text("a")},
		},
		"orphan tool result in the middle is dropped": {
			history: []ai.Message{user("q"), result("x"), text("a")},
			want:    []ai.Message{user("q"), text("a")},
		},
		"tool call at the very end without results is dropped": {
			history: []ai.Message{user("q"), toolCall("x")},
			want:    []ai.Message{user("q")},
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got := sanitize(tc.history)
			if len(got) == 0 && len(tc.want) == 0 {
				return
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("sanitize = %+v\nwant       %+v", got, tc.want)
			}
		})
	}
}

// A long tool result is cut in the history, the same way each time, and a
// short one is kept whole.
func TestSanitizeCutsLongToolResults(t *testing.T) {
	long := result("x")
	long.Content = strings.Repeat("ж", maxHistoryResultRunes+500)
	short := result("y")
	history := []ai.Message{user("q"), toolCall("x"), long, text("a"), user("q2"), toolCall("y"), short, text("b")}

	got := sanitize(history)

	cut := got[2].Content
	if utf8.RuneCountInString(cut) != maxHistoryResultRunes+utf8.RuneCountInString(cutResultNote) || !strings.HasSuffix(cut, cutResultNote) {
		t.Errorf("long result kept %d runes", utf8.RuneCountInString(cut))
	}
	if got[6].Content != "{}" {
		t.Errorf("short result = %q", got[6].Content)
	}
	if again := sanitize(history); again[2].Content != cut {
		t.Error("the cut differs from one load to the next, which would break the cache")
	}
	if history[2].Content == cut {
		t.Error("the stored message itself was changed")
	}
}

func TestMarkGapsMarksTheFirstQuestionAfterASilence(t *testing.T) {
	start := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	history := []ai.Message{user("q1"), text("a1"), user("q2"), text("a2"), user("q3"), text("a3")}
	saved := []time.Time{
		start, start,
		start.Add(3*24*time.Hour + 5*time.Hour), start.Add(3*24*time.Hour + 5*time.Hour),
		start.Add(3*24*time.Hour + 12*time.Hour), start.Add(3*24*time.Hour + 12*time.Hour),
	}

	got := markGaps(history, saved)
	want := []string{"q1", "a1", "[3 days later]\nq2", "a2", "[7 hours later]\nq3", "a3"}
	for i, content := range want {
		if got[i].Content != content {
			t.Errorf("message %d = %q, want %q", i, got[i].Content, content)
		}
	}
	if history[2].Content != "q2" {
		t.Errorf("markGaps changed the history it was given: %q", history[2].Content)
	}
}

func TestMarkGapsLeavesHistoryWithoutGapsAlone(t *testing.T) {
	history := []ai.Message{user("q1"), text("a1"), user("q2"), text("a2")}
	start := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	cases := map[string][]time.Time{
		"same time":     {start, start, start, start},
		"a short pause": {start, start, start.Add(5 * time.Hour), start.Add(5 * time.Hour)},
		"no times":      nil,
	}
	for name, saved := range cases {
		if got := markGaps(history, saved); !reflect.DeepEqual(got, history) {
			t.Errorf("%s: history = %+v", name, got)
		}
	}
}

func TestMarkedHistoryBeginsTheSameWayInTheNextTurn(t *testing.T) {
	f := newFixture(text("ok"))
	old := time.Now().Add(-4 * 24 * time.Hour)
	f.store.history[testScope] = []ai.Message{user("q1"), text("a1"), user("q2"), text("a2")}
	f.store.saved = map[storage.Scope][]time.Time{testScope: {old, old, old.Add(2 * 24 * time.Hour), old.Add(2 * 24 * time.Hour)}}

	for update := int64(1); update <= 2; update++ {
		if _, err := f.agent.Reply(context.Background(), request(update, "hi")); err != nil {
			t.Fatalf("Reply %d: %v", update, err)
		}
	}
	first, second := f.model.requests[0].Messages, f.model.requests[1].Messages
	// The system prompt and the four stored messages are the cached prefix.
	if !reflect.DeepEqual(first[:5], second[:5]) {
		t.Errorf("the prompt began differently in the next turn:\n%+v\n%+v", first[:5], second[:5])
	}
	if first[3].Content != "[2 days later]\nq2" {
		t.Errorf("marked question = %q", first[3].Content)
	}
	if saved := f.store.turns[0].Messages[0].Content; saved != "hi" {
		t.Errorf("saved question = %q, want it unmarked", saved)
	}
}

func TestPrivateTurnIsToldHowLongAgoTheLastExchangeWas(t *testing.T) {
	cases := []struct {
		name  string
		ago   time.Duration
		group bool
		want  string
	}{
		{"a day and more", 30 * time.Hour, false, "[Your last exchange here was 30 hours ago; treat this message as new unless it clearly continues it.]"},
		{"days", 5*24*time.Hour + time.Hour, false, "[Your last exchange here was 5 days ago;"},
		{"recent", time.Hour, false, ""},
		{"a group", 5 * 24 * time.Hour, true, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(text("ok"))
			req := request(1, "Hmm")
			req.Context = "[Now: Friday]\n\n[Answer in Uzbek.]"
			if tc.group {
				req.Scope, req.Group = storage.Scope{ChatID: -100500}, true
			}
			at := time.Now().Add(-tc.ago)
			f.store.history[req.Scope] = []ai.Message{user("q1"), text("a1")}
			f.store.saved = map[storage.Scope][]time.Time{req.Scope: {at, at}}

			if _, err := f.agent.Reply(context.Background(), req); err != nil {
				t.Fatalf("Reply: %v", err)
			}
			messages := f.model.requests[0].Messages
			question := messages[len(messages)-1].Content
			// The language to answer in still comes right before the
			// message, the note in front of the context.
			if !strings.Contains(question, "[Now: Friday]") || !strings.HasSuffix(question, "[Answer in Uzbek.]\n\nHmm") {
				t.Errorf("question = %q, want the context, then the language and the message last", question)
			}
			if tc.want != "" && !strings.HasPrefix(question, "[Your last exchange here was") {
				t.Errorf("question = %q, want the note in front", question)
			}
			if got := strings.Contains(question, "last exchange"); got != (tc.want != "") || !strings.Contains(question, tc.want) {
				t.Errorf("question = %q, want it to hold %q", question, tc.want)
			}
		})
	}
}
