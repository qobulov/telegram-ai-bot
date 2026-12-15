package tools

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"telegram-ai-bot/internal/telegram"
)

// fakePoster records what is posted; it knows one group and refuses others.
type fakePoster struct {
	sent []telegram.Outgoing
}

func (f *fakePoster) GetChat(_ context.Context, chatID int64) (telegram.Chat, error) {
	if chatID != -1001234567 {
		return telegram.Chat{}, errors.New("chat not found")
	}
	return telegram.Chat{ID: chatID, Title: "Чат BS news & donat"}, nil
}

func (f *fakePoster) SendMessage(_ context.Context, msg telegram.Outgoing) (int64, error) {
	f.sent = append(f.sent, msg)
	return 77, nil
}

// An owner has their words posted in a group by its id, from a private
// chat, as written, and is told where with the link (2026-12-15: "gin ga
// ozor berishma" to the BS news chat).
func TestPostToGroupPostsAnOwnersWords(t *testing.T) {
	poster := &fakePoster{}
	ctx := WithTurn(context.Background(), Caller{UserID: 1, ChatID: 1, Owner: true, Human: true}, &Sink{})
	got, err := postToGroup(ctx, poster, json.RawMessage(`{"chat_id": -1001234567, "text": " gin ga ozor berishma "}`))
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	if len(poster.sent) != 1 || poster.sent[0].ChatID != -1001234567 || poster.sent[0].Text != "gin ga ozor berishma" {
		t.Errorf("sent = %+v", poster.sent)
	}
	if r := got.(postResult); r.Group != "Чат BS news & donat" || r.Link != "https://t.me/c/1234567/77" {
		t.Errorf("result = %+v", r)
	}
}

// Anyone but an owner, a private chat's id, no text, or a group the bot
// cannot reach is refused, and nothing is posted.
func TestPostToGroupRefusals(t *testing.T) {
	owner := Caller{UserID: 1, ChatID: 1, Owner: true, Human: true}
	member := Caller{UserID: 2, ChatID: -1001234567, Human: true}
	for _, c := range []struct {
		name   string
		caller Caller
		args   string
		want   string
	}{
		{"member", member, `{"chat_id": -1001234567, "text": "salom"}`, postNotOwner},
		{"private chat", owner, `{"chat_id": 5, "text": "salom"}`, postNoGroup},
		{"no text", owner, `{"chat_id": -1001234567, "text": "  "}`, postNoText},
		{"unknown group", owner, `{"chat_id": -100999, "text": "salom"}`, postUnavailable},
	} {
		poster := &fakePoster{}
		_, err := postToGroup(WithTurn(context.Background(), c.caller, &Sink{}), poster, json.RawMessage(c.args))
		var denied *DeniedError
		if !errors.As(err, &denied) || denied.Message != c.want || len(poster.sent) != 0 {
			t.Errorf("%s: err %v, sent %+v", c.name, err, poster.sent)
		}
	}
}
