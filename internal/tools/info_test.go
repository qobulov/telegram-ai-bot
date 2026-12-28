package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"telegram-ai-bot/internal/ranks"
	"telegram-ai-bot/internal/storage"
	"telegram-ai-bot/internal/telegram"
)

type fakeGroupInfo struct{}

func (fakeGroupInfo) GetChat(context.Context, int64) (telegram.Chat, error) {
	return telegram.Chat{Title: "BS news", Username: "bsnews", Description: "Brawl Stars yangiliklari",
		Permissions:   &telegram.ChatPermissions{CanSendMessages: true, CanSendPhotos: true},
		PinnedMessage: &telegram.Message{Text: "Qoidalar: reklama yo'q"}}, nil
}
func (fakeGroupInfo) GetChatMemberCount(context.Context, int64) (int, error) { return 1234, nil }
func (fakeGroupInfo) GetChatMember(_ context.Context, _, userID int64) (telegram.ChatMember, error) {
	if userID == rulesBotID {
		return telegram.ChatMember{Status: "administrator", CanDeleteMessages: true, CanRestrictMembers: true}, nil
	}
	return telegram.ChatMember{Status: "administrator", CustomTitle: "Moderator", User: &telegram.User{ID: userID, FirstName: "Abu", Username: "abu"}}, nil
}
func (fakeGroupInfo) GetChatAdministrators(context.Context, int64) ([]telegram.ChatMember, error) {
	return make([]telegram.ChatMember, 3), nil
}

// group_info reads the group's bio, link, size, permissions, pin and the
// bot's own rights.
func TestGroupInfo(t *testing.T) {
	tool := GroupInfoTool(fakeGroupInfo{}, rulesBotID, &fakeRanks{overrides: map[string]int{"ban": 3, "access": ranks.Above}})
	ctx := WithTurn(context.Background(), Caller{UserID: userID, ChatID: groupA, Human: true}, &Sink{})
	got, err := tool.Run(ctx, json.RawMessage(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(got)
	for _, want := range []string{`"description":"Brawl Stars yangiliklari"`, `"link":"https://t.me/bsnews"`, `"members":1234`, `"admins":3`, `"pinned_message":"Qoidalar`, `"photos"`, `"can_restrict_members"`,
		`{"rank":1,"opens":["Guruhdan chiqarish (kik)","Mut va mutdan chiqarish"`, `{"rank":3,"opens":["Ban va bandan chiqarish","Xabarni o'chirish"`, `{"rank":6,"opens":["Buyruqlar darajasini o'zgartirish"]}`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("group_info = %s, want %s", b, want)
		}
	}
}

type fakeMemberInfo struct{}

func (fakeMemberInfo) MemberActivityOf(context.Context, int64, int64, time.Time) (storage.MemberActivity, error) {
	return storage.MemberActivity{MessagesToday: 12, MessagesWeek: 80, Muted: 1, BroughtBy: "Aziz", JoinedAt: time.Now()}, nil
}
func (fakeMemberInfo) RankOf(context.Context, int64, int64) (int, error) { return 2, nil }
func (fakeMemberInfo) Warns(context.Context, int64, int64, int) ([]storage.MemberWarn, error) {
	return []storage.MemberWarn{{Count: 1, Reason: "spam"}}, nil
}
func (fakeMemberInfo) InviteTop(_ context.Context, _ int64, q storage.InviteQuery) ([]storage.InviterCount, error) {
	return []storage.InviterCount{{UserID: q.Inviter, Added: 5, Stayed: 4}}, nil
}

// GroupMessagesSince: the asker, member 3 twice and a post with no author
// wrote lately.
func (fakeMemberInfo) GroupMessagesSince(context.Context, int64, time.Time, int) ([]storage.GroupMessage, error) {
	return []storage.GroupMessage{{AuthorID: userID}, {AuthorID: 3}, {AuthorID: 3}, {AuthorID: 0}}, nil
}
func (fakeMemberInfo) AuthorByUsername(context.Context, int64, string) (int64, error) {
	return memberID, nil
}
func (fakeMemberInfo) CardCounts(context.Context, int64) (map[int]int, map[int]int, int64, error) {
	return nil, map[int]int{0: 3, 4: 1}, 7000, nil
}
func (fakeMemberInfo) CardPlayerOf(context.Context, int64) (storage.CardPlayer, time.Time, error) {
	return storage.CardPlayer{Tokens: 4}, time.Time{}, nil
}
func (fakeMemberInfo) FarosatOf(context.Context, int64, int64) (int, int, error) {
	return 970, 1, nil
}
func (fakeMemberInfo) InFarosatElite(context.Context, int64, int64) (bool, error) {
	return true, nil
}
func (fakeMemberInfo) CardWallet(context.Context, int64) (int, error) {
	return 30, nil
}
func (fakeMemberInfo) CardTop(context.Context, int) ([]storage.CardPlayer, error) {
	return []storage.CardPlayer{{UserID: 1}, {UserID: userID}}, nil
}

// member_info tells the asker about themselves, and about a tagged member;
// a tag names no one when there is none.
func TestMemberInfo(t *testing.T) {
	tool := MemberInfoTool(MemberInfoOptions{Store: fakeMemberInfo{}, Telegram: fakeGroupInfo{},
		Tokens: func(p storage.CardPlayer, _ time.Time) int { return p.Tokens }})
	ctx := WithTurn(context.Background(), Caller{UserID: userID, ChatID: groupA, Human: true}, &Sink{})
	got, err := tool.Run(ctx, json.RawMessage(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(got)
	for _, want := range []string{`"about":"the asker"`, `"rank":2`, `"warnings":1`, `"last_warning_reason":"spam"`, `"messages_today":12`,
		`"brought_in_by":"Aziz"`, `"people_brought":5`, `"admin_title":"Moderator"`, `"points":7000`, `"place":2`, `"tokens":4`, `"crystals":30`, `"farosat":{"grams":970,"in_elite":true,"place":1}`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("member_info = %s, want %s", b, want)
		}
	}
	tagged := WithTurn(context.Background(), Caller{UserID: userID, ChatID: groupA, Human: true, Mentions: []Mention{{Username: "bek"}}}, &Sink{})
	if got, err := tool.Run(tagged, json.RawMessage(`{"whose":"tagged"}`)); err != nil || got.(map[string]any)["about"] != "another member" {
		t.Errorf("tagged = %v, %v", got, err)
	}
	if _, err := tool.Run(ctx, json.RawMessage(`{"whose":"tagged"}`)); err == nil {
		t.Error("a tag with no one tagged was answered")
	}
}

func TestMemberInfoPhoto(t *testing.T) {
	asked := map[int64]int{}
	const otherID = int64(3)
	photos := map[int64][]byte{otherID: []byte("JPEG")}
	eyes := &fakeEyes{}
	tool := MemberInfoTool(MemberInfoOptions{Store: fakeMemberInfo{}, Telegram: fakeGroupInfo{},
		Tokens: func(p storage.CardPlayer, _ time.Time) int { return p.Tokens },
		Photo: func(_ context.Context, id int64) ([]byte, string, bool, error) {
			asked[id]++
			return photos[id], fmt.Sprint("photo-", id), photos[id] != nil, nil
		},
		Eyes: eyes})
	replied := WithTurn(context.Background(), Caller{UserID: userID, ChatID: groupA, Human: true, Target: &Target{UserID: otherID}}, &Sink{})
	for range 2 {
		got, err := tool.Run(replied, json.RawMessage(`{"whose":"replied","photo":true}`))
		if err != nil {
			t.Fatal(err)
		}
		photo := got.(map[string]any)["photo"].(map[string]any)
		if photo["has"] != true || photo["shows"] != "A girl with pink hair, anime style." {
			t.Errorf("photo = %v", photo)
		}
		if note := got.(map[string]any)["note"].(string); !strings.Contains(note, "never a real person's body") {
			t.Errorf("note = %q, want the kindness rule", note)
		}
	}
	if eyes.looked.Load() != 1 {
		t.Errorf("the same photo was looked at %d times, want once", eyes.looked.Load())
	}
	mine := WithTurn(context.Background(), Caller{UserID: userID, ChatID: groupA, Human: true}, &Sink{})
	got, err := tool.Run(mine, json.RawMessage(`{"photo":true}`))
	if err != nil || got.(map[string]any)["photo"].(map[string]any)["has"] != false {
		t.Errorf("no photo = %v, %v", got, err)
	}
	if got, _ := tool.Run(mine, json.RawMessage(`{}`)); got.(map[string]any)["photo"] != nil || asked[userID] != 1 {
		t.Errorf("a photo was fetched unasked: %v, %d", got, asked[userID])
	}
}
