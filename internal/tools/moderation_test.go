package tools

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"telegram-ai-bot/internal/storage"
	"telegram-ai-bot/internal/telegram"
)

// fakeChat answers getChatMember as Telegram would: anyone it was not told
// about is a plain member.
type fakeChat struct {
	mu      sync.Mutex
	members map[int64]telegram.ChatMember
	// failing are the users whose lookup fails.
	failing map[int64]bool
	asked   []int64
}

func (f *fakeChat) GetChatMember(_ context.Context, _, userID int64) (telegram.ChatMember, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked = append(f.asked, userID)
	if f.failing[userID] {
		return telegram.ChatMember{}, errors.New("telegram: 502 Bad Gateway")
	}
	if member, ok := f.members[userID]; ok {
		return member, nil
	}
	return telegram.ChatMember{Status: "member"}, nil
}

func (f *fakeChat) set(userID int64, member telegram.ChatMember) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.members[userID] = member
}

func (f *fakeChat) lookups() []int64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]int64(nil), f.asked...)
}

// fakeTelegram records the moderation calls it is asked to make.
type fakeTelegram struct {
	mu           sync.Mutex
	calls        []string
	restrictions []telegram.Restriction
	err          error
	// failing is a method refused even when err is nil.
	failing string
	// failAfter is how many deleteMessages batches succeed before err.
	failAfter int
	// groupPermissions are the group's defaults, which getChat gives and
	// setChatPermissions replaces; chat is the rest getChat gives, kept up
	// to date by the calls that change it.
	groupPermissions *telegram.ChatPermissions
	chat             telegram.Chat
	// invites are the invite links asked for, made or edited.
	invites []telegram.InviteLink
}

func (f *fakeTelegram) do(method string, chatID, id int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, fmt.Sprintf("%s %d %d", method, chatID, id))
	if method == f.failing {
		return &telegram.APIError{Code: 400, Description: "Bad Request: refused"}
	}
	return f.err
}

func (f *fakeTelegram) DeleteMessage(_ context.Context, chatID, messageID int64) error {
	return f.do("deleteMessage", chatID, messageID)
}

// DeleteMessages is noted with the batch's first ID and its size.
func (f *fakeTelegram) DeleteMessages(_ context.Context, chatID int64, messageIDs []int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, fmt.Sprintf("deleteMessages %d %d+%d", chatID, messageIDs[0], len(messageIDs)))
	if f.failAfter > 0 {
		f.failAfter--
		return nil
	}
	return f.err
}

func (f *fakeTelegram) BanChatSenderChat(_ context.Context, chatID, senderChatID int64) error {
	return f.do("banChatSenderChat", chatID, senderChatID)
}

func (f *fakeTelegram) UnbanChatSenderChat(_ context.Context, chatID, senderChatID int64) error {
	return f.do("unbanChatSenderChat", chatID, senderChatID)
}

func (f *fakeTelegram) RestrictChatMember(_ context.Context, r telegram.Restriction) error {
	f.mu.Lock()
	f.restrictions = append(f.restrictions, r)
	f.mu.Unlock()
	return f.do("restrictChatMember", r.ChatID, r.UserID)
}

func (f *fakeTelegram) BanChatMember(_ context.Context, chatID, userID int64) error {
	return f.do("banChatMember", chatID, userID)
}

func (f *fakeTelegram) UnbanChatMember(_ context.Context, chatID, userID int64) error {
	return f.do("unbanChatMember", chatID, userID)
}

func (f *fakeTelegram) PinChatMessage(_ context.Context, chatID, messageID int64) error {
	return f.do("pinChatMessage", chatID, messageID)
}

func (f *fakeTelegram) UnpinChatMessage(_ context.Context, chatID, messageID int64) error {
	return f.do("unpinChatMessage", chatID, messageID)
}

func (f *fakeTelegram) GetChat(_ context.Context, chatID int64) (telegram.Chat, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	chat := f.chat
	chat.ID, chat.Permissions = chatID, f.groupPermissions
	return chat, nil
}

func (f *fakeTelegram) SetChatPermissions(_ context.Context, chatID int64, permissions telegram.ChatPermissions) error {
	f.mu.Lock()
	f.groupPermissions = &permissions
	f.mu.Unlock()
	return f.do("setChatPermissions", chatID, 0)
}

func (f *fakeTelegram) SetChatTitle(_ context.Context, chatID int64, title string) error {
	f.mu.Lock()
	f.chat.Title = title
	f.mu.Unlock()
	return f.do("setChatTitle "+title, chatID, 0)
}

func (f *fakeTelegram) SetChatDescription(_ context.Context, chatID int64, description string) error {
	f.mu.Lock()
	f.chat.Description = description
	f.mu.Unlock()
	return f.do("setChatDescription "+description, chatID, 0)
}

func (f *fakeTelegram) SetChatPhoto(_ context.Context, chatID int64, jpeg []byte) error {
	f.mu.Lock()
	f.chat.Photo = &telegram.ChatPhoto{BigFileID: fmt.Sprintf("photo-%d", len(jpeg))}
	f.mu.Unlock()
	return f.do(fmt.Sprintf("setChatPhoto %d bytes", len(jpeg)), chatID, 0)
}

func (f *fakeTelegram) DeleteChatPhoto(_ context.Context, chatID int64) error {
	f.mu.Lock()
	f.chat.Photo = nil
	f.mu.Unlock()
	return f.do("deleteChatPhoto", chatID, 0)
}

func (f *fakeTelegram) SetChatStickerSet(_ context.Context, chatID int64, name string) error {
	f.mu.Lock()
	f.chat.StickerSetName = name
	f.mu.Unlock()
	return f.do("setChatStickerSet "+name, chatID, 0)
}

func (f *fakeTelegram) DeleteChatStickerSet(_ context.Context, chatID int64) error {
	f.mu.Lock()
	f.chat.StickerSetName = ""
	f.mu.Unlock()
	return f.do("deleteChatStickerSet", chatID, 0)
}

func (f *fakeTelegram) RevokeChatInviteLink(_ context.Context, chatID int64, link string) error {
	return f.do("revokeChatInviteLink "+link, chatID, 0)
}

// DownloadFile gives back three bytes for any file, as a photo's.
func (f *fakeTelegram) DownloadFile(_ context.Context, fileID string, _ int64) ([]byte, error) {
	return []byte("old"), f.do("downloadFile "+fileID, 0, 0)
}

func (f *fakeTelegram) CreateChatInviteLink(_ context.Context, l telegram.InviteLink) (string, error) {
	f.mu.Lock()
	f.invites = append(f.invites, l)
	f.mu.Unlock()
	if err := f.do("createChatInviteLink "+l.Name, l.ChatID, l.Expires.Unix()); err != nil {
		return "", err
	}
	return "https://t.me/+abc", nil
}

func (f *fakeTelegram) EditChatInviteLink(_ context.Context, link string, l telegram.InviteLink) error {
	f.mu.Lock()
	f.invites = append(f.invites, l)
	f.mu.Unlock()
	return f.do("editChatInviteLink "+link, l.ChatID, 0)
}

func (f *fakeTelegram) UnpinAllChatMessages(_ context.Context, chatID int64) error {
	return f.do("unpinAllChatMessages", chatID, 0)
}

func (f *fakeTelegram) PromoteChatMember(_ context.Context, chatID, userID int64, rights telegram.AdminRights) error {
	return f.do(fmt.Sprintf("promoteChatMember %+v", rights), chatID, userID)
}

func (f *fakeTelegram) SetChatAdministratorCustomTitle(_ context.Context, chatID, userID int64, title string) error {
	return f.do("setChatAdministratorCustomTitle "+title, chatID, userID)
}

func (f *fakeTelegram) SetChatMemberTag(_ context.Context, chatID, userID int64, tag string) error {
	return f.do("setChatMemberTag "+tag, chatID, userID)
}

func (f *fakeTelegram) made() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.calls...)
}

func (f *fakeTelegram) restricted() []telegram.Restriction {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]telegram.Restriction(nil), f.restrictions...)
}

// fakeAudit keeps the audit in memory the way the store does, without the
// times: every action counts as recent.
type fakeAudit struct {
	mu      sync.Mutex
	actions []storage.ModerationAction
	// lastID numbers the records; undone are those put back.
	lastID int64
	undone map[int64]bool
	// since is what the tool asked the store for.
	since []time.Time
	// forgetErr makes ForgetModeration fail and keep the record; countErr
	// makes ModerationBy fail.
	forgetErr, countErr error
}

func (f *fakeAudit) RecordModeration(_ context.Context, a storage.ModerationAction) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if slices.ContainsFunc(f.actions, func(old storage.ModerationAction) bool {
		return old.UpdateID == a.UpdateID && old.Action == a.Action
	}) {
		return false, nil
	}
	f.lastID++
	a.ID = f.lastID
	f.actions = append(f.actions, a)
	return true, nil
}

// plainAudit is a record without what the store adds or undo keeps, to
// compare with what a test expects.
func plainAudit(a storage.ModerationAction) storage.ModerationAction {
	a.ID, a.Undo = 0, nil
	return a
}

func (f *fakeAudit) SetModerationUndo(_ context.Context, updateID int64, action string, undo json.RawMessage) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i, a := range f.actions {
		if a.UpdateID == updateID && a.Action == action {
			f.actions[i].Undo = undo
		}
	}
	return nil
}

func (f *fakeAudit) LastUndoable(_ context.Context, chatID int64) (storage.ModerationAction, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := len(f.actions) - 1; i >= 0; i-- {
		if a := f.actions[i]; a.ChatID == chatID && len(a.Undo) > 0 && !f.undone[a.ID] {
			return a, true, nil
		}
	}
	return storage.ModerationAction{}, false, nil
}

func (f *fakeAudit) MarkUndone(_ context.Context, id int64) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.undone == nil {
		f.undone = map[int64]bool{}
	}
	if f.undone[id] {
		return false, nil
	}
	f.undone[id] = true
	return true, nil
}

func (f *fakeAudit) ForgetModeration(_ context.Context, updateID int64, action string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.forgetErr != nil {
		return f.forgetErr
	}
	f.actions = slices.DeleteFunc(f.actions, func(a storage.ModerationAction) bool {
		return a.UpdateID == updateID && a.Action == action
	})
	return nil
}

func (f *fakeAudit) ModerationBy(_ context.Context, requesterID int64, since time.Time) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.countErr != nil {
		return 0, f.countErr
	}
	f.since = append(f.since, since)
	count := 0
	for _, a := range f.actions {
		if a.RequesterID == requesterID && a.Action != "poll" {
			count++
		}
	}
	return count, nil
}

func (f *fakeAudit) recorded() []storage.ModerationAction {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]storage.ModerationAction(nil), f.actions...)
}

// fakeRightsBook records what the tool learned about the bot's rights.
type fakeRightsBook struct {
	mu    sync.Mutex
	saved []string
}

func (f *fakeRightsBook) SetBotRights(_ context.Context, chatID int64, status string, rights []string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.saved = append(f.saved, fmt.Sprintf("%d %s %v", chatID, status, rights))
	return nil
}

func (f *fakeRightsBook) all() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.saved...)
}

// admin is an administrator holding the given rights.
func admin(rights ...string) telegram.ChatMember {
	member := telegram.ChatMember{Status: "administrator"}
	for _, right := range rights {
		switch right {
		case telegram.RightDeleteMessages:
			member.CanDeleteMessages = true
		case telegram.RightRestrictMembers:
			member.CanRestrictMembers = true
		case telegram.RightPinMessages:
			member.CanPinMessages = true
		case telegram.RightChangeInfo:
			member.CanChangeInfo = true
		case telegram.RightInviteUsers:
			member.CanInviteUsers = true
		case telegram.RightPromoteMembers:
			member.CanPromoteMembers = true
		case telegram.RightManageTags:
			member.CanManageTags = true
		}
	}
	return member
}

var moderationRights = []string{telegram.RightDeleteMessages, telegram.RightRestrictMembers, telegram.RightPinMessages}

type moderationEnv struct {
	chat       *fakeChat
	telegram   *fakeTelegram
	audit      *fakeAudit
	rights     *fakeRightsBook
	opts       ModerationOptions
	moderation *Moderation
	registry   *Registry
}

// newModerationEnv is groupA, where the bot and the person asking (userID)
// are admins holding every right moderation uses, and Bek (memberID) is a
// member.
func newModerationEnv(t *testing.T) *moderationEnv {
	t.Helper()
	env := &moderationEnv{
		chat: &fakeChat{
			members: map[int64]telegram.ChatMember{rulesBotID: admin(moderationRights...), userID: admin(moderationRights...)},
			failing: map[int64]bool{},
		},
		telegram: &fakeTelegram{},
		audit:    &fakeAudit{},
		rights:   &fakeRightsBook{},
	}
	env.opts = ModerationOptions{
		BotID:      rulesBotID,
		Members:    env.chat,
		Telegram:   env.telegram,
		Store:      env.audit,
		Rights:     env.rights,
		Location:   tashkent,
		Now:        func() time.Time { return rulesNow },
		OwnersByID: true,
	}
	env.moderation = NewModeration(env.opts)
	env.registry = mustRegistry(t, env.moderation.Tool())
	return env
}

func (env *moderationEnv) moderate(ctx context.Context, args string) envelope {
	caller, _ := CallerFrom(ctx)
	var result envelope
	_ = json.Unmarshal([]byte(env.registry.Execute(ctx, caller.UserID, "moderate", args)), &result)
	return result
}

// nothingActed fails the test if Telegram was asked to act or anything was
// recorded.
func (env *moderationEnv) nothingActed(t *testing.T) {
	t.Helper()
	if calls := env.telegram.made(); len(calls) != 0 {
		t.Errorf("Telegram was asked to %q", calls)
	}
	if actions := env.audit.recorded(); len(actions) != 0 {
		t.Errorf("recorded %+v", actions)
	}
}

// act has the tool asked for args in ctx, expects it done, and returns what
// it says was done.
func (env *moderationEnv) act(t *testing.T, ctx context.Context, args string) string {
	t.Helper()
	got := env.moderate(ctx, args)
	var result struct {
		Done bool   `json:"done"`
		Said string `json:"said"`
	}
	if !got.OK || json.Unmarshal(got.Result, &result) != nil || !result.Done {
		t.Fatalf("moderate %s = %+v %s, want it done", args, got, got.Result)
	}
	return result.Said
}

// askingForAll is a request in words for the usual actions.
const askingForAll = "Maria, buni o'chir, mute qil, unmute, ban, unban, pin qil"

// asking is userID's turn in groupA, in update updateID, replying to target.
func asking(updateID int64, target *Target) context.Context {
	return WithTurn(context.Background(), Caller{UserID: userID, ChatID: groupA, Human: true, UpdateID: updateID, MessageID: 50, Target: target, Words: askingForAll}, &Sink{})
}

// ownerAsking is asking, by one of the bot's owners.
func ownerAsking(updateID int64, target *Target) context.Context {
	return WithTurn(context.Background(), Caller{UserID: userID, ChatID: groupA, Owner: true, Human: true, UpdateID: updateID, MessageID: 50, Target: target, Words: askingForAll}, &Sink{})
}

// botMessage is a message the bot itself wrote.
func botMessage() *Target {
	return &Target{MessageID: 28, UserID: rulesBotID, Name: "Maria @maria_bot", IsBot: true, Text: "salom"}
}

func expectRefusal(t *testing.T, got envelope, code, reason string) {
	t.Helper()
	if got.OK || got.Error.Code != code || !strings.Contains(got.Error.Message, reason) {
		t.Errorf("result = %+v, want %s containing %q", got, code, reason)
	}
}

// The owners asked for no question to confirm: one call does it.
func TestModerateActsAtOnce(t *testing.T) {
	env := newModerationEnv(t)

	got := env.moderate(asking(100, bekTarget()), `{"action":"mute","minutes":10080,"reason":"spam"}`)

	// The said line is the bot's own words, and the model's reason is not
	// in it.
	want := `{"done":true,"note":"` + doneNote + `","said":"Bajarildi: Bek @bek 23.10 15:04 gacha yoza olmaydi."}`
	if !got.OK || string(got.Result) != want {
		t.Fatalf("mute = %+v %s\nwant %s", got, got.Result, want)
	}
	restrictions := env.telegram.restricted()
	if len(restrictions) != 1 {
		t.Fatalf("restrictions = %+v, want one", restrictions)
	}
	if r := restrictions[0]; r.ChatID != groupA || r.UserID != memberID || r.Permissions != telegram.NoPermissions() || !r.Until.Equal(rulesNow.Add(7*24*time.Hour)) {
		t.Errorf("restriction = %+v, want Bek muted for a week", r)
	}
	wantAudit := storage.ModerationAction{ChatID: groupA, Action: "mute", RequesterID: userID, TargetUserID: memberID, TargetMessageID: 29, Minutes: 10080, Reason: "spam", UpdateID: 100}
	if got := env.audit.recorded(); len(got) != 1 || !reflect.DeepEqual(plainAudit(got[0]), wantAudit) {
		t.Errorf("audit = %+v\nwant    [%+v]", got, wantAudit)
	}
	if saved, want := env.rights.all(), fmt.Sprintf("%d administrator %v", groupA, moderationRights); len(saved) != 1 || saved[0] != want {
		t.Errorf("stored rights = %q, want [%q] from the one check", saved, want)
	}
}

// What was asked is the model's to understand: the action is done whatever
// words the person used, as the owners asked on 2026-12-04.
func TestModerateActsWhateverTheWords(t *testing.T) {
	env := newModerationEnv(t)
	quieting := WithTurn(context.Background(), Caller{UserID: userID, ChatID: groupA, Human: true, UpdateID: 100, MessageID: 50, Target: bekTarget(), Words: "Maria, shu odamni bir soatga tinchit"}, &Sink{})

	env.act(t, quieting, `{"action":"mute","minutes":60}`)

	if restrictions := env.telegram.restricted(); len(restrictions) != 1 || restrictions[0].UserID != memberID {
		t.Errorf("restrictions = %+v, want Bek muted", restrictions)
	}
}

func TestModerateActions(t *testing.T) {
	cases := []struct {
		action, call string
		// done is in Uzbek, then in Russian; only the Uzbek is said.
		done [2]string
		// text is what the audit keeps of the message.
		text string
	}{
		{"delete", "deleteMessage -100111 29",
			[2]string{"Bajarildi: Bek @bek xabari o'chirildi.", "Готово: сообщение от Bek @bek удалено."}, "you're slow"},
		{"unmute", "restrictChatMember -100111 5005",
			[2]string{"Bajarildi: Bek @bek yana yoza oladi.", "Готово: Bek @bek снова может писать."}, ""},
		{"ban", "banChatMember -100111 5005",
			[2]string{"Bajarildi: Bek @bek bloklandi.", "Готово: Bek @bek забанен(а)."}, ""},
		{"unban", "unbanChatMember -100111 5005",
			[2]string{"Bajarildi: Bek @bek blokdan chiqarildi va qayta qo'shila oladi.", "Готово: Bek @bek разбанен(а) и может вернуться."}, ""},
		{"pin", "pinChatMessage -100111 29",
			[2]string{"Bajarildi: Bek @bek xabari qadaldi.", "Готово: сообщение от Bek @bek закреплено."}, ""},
		{"unpin", "unpinChatMessage -100111 29",
			[2]string{"Bajarildi: Bek @bek xabari qadashdan olindi.", "Готово: сообщение от Bek @bek откреплено."}, ""},
	}
	for _, c := range cases {
		t.Run(c.action, func(t *testing.T) {
			env := newModerationEnv(t)

			said := env.act(t, asking(100, bekTarget()), `{"action":"`+c.action+`"}`)

			if said != c.done[0] {
				t.Errorf("said = %q, want %q", said, c.done[0])
			}
			if calls := env.telegram.made(); len(calls) != 1 || calls[0] != c.call {
				t.Errorf("calls = %q, want [%q]", calls, c.call)
			}
			if audit := env.audit.recorded(); len(audit) != 1 || audit[0].Action != c.action || audit[0].TargetText != c.text || audit[0].Minutes != 0 || audit[0].UpdateID != 100 {
				t.Errorf("audit = %+v, want %s with text %q in the requesting update", audit, c.action, c.text)
			}
		})
	}

	// Unmuting lifts every restriction, for good.
	env := newModerationEnv(t)
	env.act(t, asking(100, bekTarget()), `{"action":"unmute"}`)
	if r := env.telegram.restricted(); len(r) != 1 || r[0].Permissions != telegram.AllPermissions() || !r[0].Until.IsZero() {
		t.Errorf("unmute restriction = %+v, want every permission back", r)
	}
}

func TestModerateRefusesAdminWithoutTheRight(t *testing.T) {
	for name, requester := range map[string]telegram.ChatMember{
		"an admin who may only delete": admin(telegram.RightDeleteMessages),
		"a member":                     {Status: "member"},
		// A restricted member's Can fields are permissions, not rights.
		"a restricted member": {Status: "restricted", CanRestrictMembers: true},
	} {
		t.Run(name, func(t *testing.T) {
			env := newModerationEnv(t)
			env.chat.set(userID, requester)

			got := env.moderate(asking(100, bekTarget()), `{"action":"mute"}`)

			expectRefusal(t, got, "forbidden", "only admins of this group who have the right to ban and mute members, or my owners, can ask me to do that; the person asking is neither")
			env.nothingActed(t)
			if asked := env.chat.lookups(); !slices.Equal(asked, []int64{userID}) {
				t.Errorf("looked up %v, want only the person asking", asked)
			}
		})
	}
}

func TestModerateOwnerMayActWithoutBeingAdmin(t *testing.T) {
	env := newModerationEnv(t)
	env.chat.set(userID, telegram.ChatMember{Status: "member"})

	if said := env.act(t, ownerAsking(100, bekTarget()), `{"action":"delete"}`); !strings.HasPrefix(said, "Bajarildi:") {
		t.Fatalf("delete by an owner said %q", said)
	}
	if calls := env.telegram.made(); !slices.Equal(calls, []string{"deleteMessage -100111 29"}) {
		t.Errorf("calls = %q", calls)
	}
	if slices.Contains(env.chat.lookups(), userID) {
		t.Error("the owner's own rights were looked up")
	}
}

// Without BOT_OWNER_IDS an owner is known only by a username, which can be
// given up and registered by someone else: that is no ground to moderate
// any group, nor to be spared.
func TestModerateOwnerByUsernameIsAnOrdinaryMember(t *testing.T) {
	env := newModerationEnv(t)
	env.opts.OwnersByID = false
	env.moderation = NewModeration(env.opts)
	env.registry = mustRegistry(t, env.moderation.Tool())
	env.chat.set(userID, telegram.ChatMember{Status: "member"})

	expectRefusal(t, env.moderate(ownerAsking(100, bekTarget()), `{"action":"delete"}`), "forbidden", "only admins of this group who have the right to delete messages, or my owners, can ask me to do that; the person asking is neither")
	env.nothingActed(t)

	// An admin may have an owner's message deleted.
	env.chat.set(userID, admin(moderationRights...))
	owners := &Target{MessageID: 29, UserID: 9002, Name: "Muhammad", Owner: true}
	if said := env.act(t, asking(101, owners), `{"action":"delete"}`); !strings.HasPrefix(said, "Bajarildi:") {
		t.Errorf("deleting an owner's message said %q", said)
	}
}

func TestModerateNeedsBotRight(t *testing.T) {
	for name, bot := range map[string]telegram.ChatMember{
		"an admin who may only delete": admin(telegram.RightDeleteMessages),
		"a member":                     {Status: "member"},
	} {
		t.Run(name, func(t *testing.T) {
			env := newModerationEnv(t)
			env.chat.set(rulesBotID, bot)

			for _, ctx := range []context.Context{asking(100, bekTarget()), ownerAsking(101, bekTarget())} {
				expectRefusal(t, env.moderate(ctx, `{"action":"mute"}`), "forbidden", "I don't have the right to ban and mute members in this group; its admins can give it to me")
			}
			env.nothingActed(t)
			// What Telegram said is kept, for the turn header.
			if saved, want := env.rights.all(), fmt.Sprintf("%d %s %v", groupA, bot.Status, bot.Rights()); len(saved) == 0 || saved[0] != want {
				t.Errorf("stored rights = %q, want %q", saved, want)
			}
		})
	}
}

func TestModerateRefusesImmuneTargets(t *testing.T) {
	creator := telegram.ChatMember{Status: "creator"}
	noRights := admin()
	// The person asking and the bot may have their own messages deleted;
	// everyone else here is kept off even that. Pins touch no one, below.
	members := []string{"mute", "ban"}
	everything := []string{"mute", "ban", "delete"}
	const immuneWords = "I can't do that to"
	cases := map[string]struct {
		target  *Target
		member  *telegram.ChatMember
		actions []string
		refusal string
	}{
		"the person asking": {&Target{MessageID: 29, UserID: userID, Name: "Ali"}, nil, members, immuneWords},
		// A member action replying to the bot's own message looks for whom
		// it was about, and here it names nobody.
		"the bot":     {botMessage(), nil, members, "that message of mine is not about a member"},
		"an owner":    {&Target{MessageID: 29, UserID: 9002, Name: "Muhammad", Owner: true}, nil, everything, immuneWords},
		"the creator": {bekTarget(), &creator, everything, "that member is the group's creator: Telegram does not let a bot"},
		// An admin is immune whatever rights they hold, and is told why.
		"an administrator":        {bekTarget(), &noRights, everything, "that member is an admin of this group (an admin's title"},
		"a linked channel's post": {&Target{MessageID: 29, UserID: 777000, Name: "Telegram"}, nil, everything, immuneWords},
		"an anonymous admin":      {&Target{MessageID: 29, UserID: 1087968824, Name: "Group @GroupAnonymousBot", IsBot: true}, nil, everything, immuneWords},
		"a channel":               {&Target{MessageID: 29, UserID: 136817688, Name: "Channel @Channel_Bot", IsBot: true}, nil, everything, immuneWords},
	}
	for name, c := range cases {
		for _, action := range c.actions {
			t.Run(name+" "+action, func(t *testing.T) {
				env := newModerationEnv(t)
				if c.member != nil {
					env.chat.set(c.target.UserID, *c.member)
				}

				got := env.moderate(asking(100, c.target), `{"action":"`+action+`"}`)

				expectRefusal(t, got, "forbidden", c.refusal)
				env.nothingActed(t)
			})
		}
	}
}

// A pin is about the message, not its author: an owner's, the creator's,
// an admin's and a linked channel's are pinned as anyone's.
func TestModeratePinsAnyonesMessage(t *testing.T) {
	creator := telegram.ChatMember{Status: "creator"}
	noRights := admin()
	cases := map[string]struct {
		target *Target
		member *telegram.ChatMember
	}{
		"an owner":                {&Target{MessageID: 29, UserID: 9002, Name: "Muhammad", Owner: true}, nil},
		"the creator":             {bekTarget(), &creator},
		"an administrator":        {bekTarget(), &noRights},
		"a linked channel's post": {&Target{MessageID: 29, UserID: 777000, Name: "Telegram"}, nil},
	}
	for name, c := range cases {
		for _, action := range []string{"pin", "unpin"} {
			t.Run(name+" "+action, func(t *testing.T) {
				env := newModerationEnv(t)
				if c.member != nil {
					env.chat.set(c.target.UserID, *c.member)
				}
				if said := env.act(t, asking(100, c.target), `{"action":"`+action+`"}`); !strings.HasPrefix(said, "Bajarildi:") {
					t.Errorf("%s said %q", action, said)
				}
			})
		}
	}
}

func TestModerateOwnMessageDeleteAllowedMuteRefused(t *testing.T) {
	env := newModerationEnv(t)

	if said := env.act(t, asking(100, botMessage()), `{"action":"delete"}`); !strings.HasPrefix(said, "Bajarildi:") {
		t.Fatalf("deleting the bot's own message said %q", said)
	}
	expectRefusal(t, env.moderate(asking(102, botMessage()), `{"action":"mute"}`), "forbidden", "that message of mine is not about a member")

	// The person asking may have their own message deleted or pinned, but
	// replying to it does not mute or ban them (only their word self does).
	own := &Target{MessageID: 27, UserID: userID, Name: "Ali"}
	for i, action := range []string{"delete", "pin", "unpin"} {
		if said := env.act(t, asking(int64(110+i), own), `{"action":"`+action+`"}`); !strings.HasPrefix(said, "Bajarildi:") {
			t.Errorf("%s of one's own message said %q", action, said)
		}
	}
	expectRefusal(t, env.moderate(asking(120, own), `{"action":"mute"}`), "forbidden", "I can't do that to")

	want := []string{"deleteMessage -100111 28", "deleteMessage -100111 27", "pinChatMessage -100111 27", "unpinChatMessage -100111 27"}
	if calls := env.telegram.made(); !slices.Equal(calls, want) {
		t.Errorf("calls = %q\nwant    %q", calls, want)
	}
}

func TestModerateNeedsAReplyTarget(t *testing.T) {
	env := newModerationEnv(t)

	for _, action := range []string{"delete", "mute", "unmute", "ban", "unban", "pin", "unpin"} {
		expectRefusal(t, env.moderate(asking(100, nil), `{"action":"`+action+`"}`), "forbidden", "reply to the message of the member you mean")
	}
	env.nothingActed(t)
}

// The audit record is unique per update and action, so an update Telegram
// delivers twice is acted on once.
func TestModerateSameUpdateTwiceActsOnce(t *testing.T) {
	env := newModerationEnv(t)
	env.act(t, asking(100, bekTarget()), `{"action":"mute"}`)

	if got := env.moderate(asking(100, bekTarget()), `{"action":"mute"}`); !got.OK {
		t.Errorf("mute again = %+v", got)
	}

	if calls, audit := env.telegram.made(), env.audit.recorded(); len(calls) != 1 || len(audit) != 1 {
		t.Errorf("calls = %q, audit = %+v; want one of each", calls, audit)
	}
}

func TestModerateFailsClosedWhenLookupFails(t *testing.T) {
	for name, who := range map[string]int64{"the person asking": userID, "the bot": rulesBotID, "the member": memberID} {
		t.Run(name, func(t *testing.T) {
			env := newModerationEnv(t)
			env.chat.failing[who] = true

			for _, action := range []string{"delete", "mute", "ban"} {
				expectRefusal(t, env.moderate(asking(100, bekTarget()), `{"action":"`+action+`"}`), "execution_failed", "nothing was done")
			}
			env.nothingActed(t)
		})
	}
}

func TestModerateRateLimit(t *testing.T) {
	env := newModerationEnv(t)
	record := func(requesterID int64, action string, updateID int64) {
		_, _ = env.audit.RecordModeration(context.Background(), storage.ModerationAction{ChatID: groupA, Action: action, RequesterID: requesterID, UpdateID: updateID})
	}
	for i := range 9 {
		record(userID, "delete", int64(i+1))
		record(9004, "delete", int64(i+11)) // someone else's
	}

	if said := env.act(t, asking(100, bekTarget()), `{"action":"mute"}`); !strings.HasPrefix(said, "Bajarildi:") {
		t.Fatalf("the 10th action said %q", said)
	}
	expectRefusal(t, env.moderate(asking(102, bekTarget()), `{"action":"mute"}`), "forbidden", "10 actions in 10 minutes")
	// An owner is held to it too.
	expectRefusal(t, env.moderate(ownerAsking(103, bekTarget()), `{"action":"delete"}`), "forbidden", "10 actions in 10 minutes")

	if calls := env.telegram.made(); len(calls) != 1 {
		t.Errorf("calls = %q, want one", calls)
	}
	for _, since := range env.audit.since {
		if !since.Equal(rulesNow.Add(-10 * time.Minute)) {
			t.Errorf("counted since %v, want 10 minutes before now", since)
		}
	}
}

func TestModerateTelegramErrorIsReported(t *testing.T) {
	failures := []struct {
		err    error
		reason string
		// kept is whether the audit keeps the action: Telegram may have
		// taken it unless it refused.
		kept bool
	}{
		{&telegram.APIError{Code: 400, Description: "Bad Request: message can't be deleted"}, "Telegram refused: Bad Request: message can't be deleted", false},
		// Without an answer from Telegram, or with a server's error page
		// instead, it may have acted.
		{errors.New("dial tcp: i/o timeout"), noAnswer, true},
		{&telegram.APIError{Code: 502, Description: "unreadable response from deleteMessage"}, noAnswer, true},
	}
	for _, f := range failures {
		env := newModerationEnv(t)
		env.telegram.err = f.err

		got := env.moderate(asking(100, bekTarget()), `{"action":"delete"}`)

		expectRefusal(t, got, "forbidden", f.reason)
		if strings.Contains(got.Error.Message, "i/o timeout") || strings.Contains(got.Error.Message, "unreadable") {
			t.Errorf("the cause reached the model: %q", got.Error.Message)
		}
		audit := env.audit.recorded()
		if kept := len(audit) == 1 && audit[0].TargetText == "you're slow"; kept != f.kept {
			t.Errorf("delete failing with %v: audit = %+v, want kept %t", f.err, audit, f.kept)
		}
		// Asked again in the same update, it is tried again only when
		// Telegram surely did not act.
		env.telegram.err = nil
		env.moderate(asking(100, bekTarget()), `{"action":"delete"}`)
		want := 2
		if f.kept {
			want = 1
		}
		if calls := env.telegram.made(); len(calls) != want {
			t.Errorf("calls after %v = %q, want %d", f.err, calls, want)
		}
	}
}

func TestModerateReportsARecordItCannotDrop(t *testing.T) {
	env := newModerationEnv(t)
	env.telegram.err = &telegram.APIError{Code: 400, Description: "Bad Request: message can't be deleted"}
	env.audit.forgetErr = errors.New("storage: forget moderation: connection reset")

	got := env.moderate(asking(100, bekTarget()), `{"action":"delete"}`)

	// The audit now keeps an action never taken: that goes to the logs as
	// the tool's failure, and the model hears only that something went wrong.
	expectRefusal(t, got, "execution_failed", "something went wrong")
	if strings.Contains(got.Error.Message, "connection reset") {
		t.Errorf("the store's failure reached the model: %q", got.Error.Message)
	}
	// The record stayed, so the same update asking again does nothing more.
	env.telegram.err = nil
	env.moderate(asking(100, bekTarget()), `{"action":"delete"}`)
	if calls := env.telegram.made(); len(calls) != 1 {
		t.Errorf("calls = %q, want the one refused", calls)
	}
}

func TestModerateMinutesClamped(t *testing.T) {
	cases := []struct {
		args    string
		minutes int
		until   string
	}{
		{`{"action":"mute"}`, 60, "16:04"},
		{`{"action":"mute","minutes":0}`, 60, "16:04"},
		{`{"action":"mute","minutes":90}`, 90, "16:34"},
		{`{"action":"mute","minutes":-5}`, 1, "15:05"},
		{`{"action":"mute","minutes":22}`, 22, "15:26"},
		{`{"action":"mute","minutes":120}`, 120, "17:04"},
		{`{"action":"mute","minutes":20000}`, 10080, "23.10 15:04"},
		{`{"action":"mute","minutes":1440}`, 1440, "17.10 15:04"},
		// Past midnight the date is given too.
		{`{"action":"mute","minutes":600}`, 600, "17.10 01:04"},
		{`{"action":"mute","minutes":660}`, 660, "17.10 02:04"},
	}
	for _, c := range cases {
		t.Run(c.args, func(t *testing.T) {
			env := newModerationEnv(t)

			said := env.act(t, asking(100, bekTarget()), c.args)

			if want := "Bajarildi: Bek @bek " + c.until + " gacha yoza olmaydi."; said != want {
				t.Errorf("said = %q, want %q", said, want)
			}
			wantUntil := rulesNow.Add(time.Duration(c.minutes) * time.Minute)
			if r := env.telegram.restricted(); len(r) != 1 || !r[0].Until.Equal(wantUntil) {
				t.Errorf("restriction = %+v, want until %v", r, wantUntil)
			}
			if audit := env.audit.recorded(); len(audit) != 1 || audit[0].Minutes != c.minutes {
				t.Errorf("audit = %+v, want %d minutes", audit, c.minutes)
			}
		})
	}
}

func TestModerateIsForPeopleInGroups(t *testing.T) {
	env := newModerationEnv(t)
	private := WithTurn(context.Background(), Caller{UserID: userID, ChatID: userID, Owner: true, Human: true, UpdateID: 100, Target: bekTarget(), Words: askingForAll}, &Sink{})
	bot := WithTurn(context.Background(), Caller{UserID: userID, ChatID: groupA, Human: false, UpdateID: 101, Target: bekTarget(), Words: askingForAll}, &Sink{})

	if defs := env.registry.Definitions(private, userID); len(defs) != 0 {
		t.Errorf("offered in a private chat: %+v", defs)
	}
	expectRefusal(t, env.moderate(private, `{"action":"delete"}`), "forbidden", "group")
	expectRefusal(t, env.moderate(bot, `{"action":"delete"}`), "forbidden", "person in a group")

	// The tool checks by itself too, should it run outside the registry or
	// a turn.
	tool := env.moderation.Tool()
	for _, ctx := range []context.Context{private, context.Background()} {
		if _, err := tool.Run(ctx, json.RawMessage(`{"action":"delete"}`)); err == nil {
			t.Error("Run outside a group turn succeeded")
		}
	}
	env.nothingActed(t)
}

func TestModerateChecksItsArguments(t *testing.T) {
	env := newModerationEnv(t)
	for _, args := range []string{
		`{}`,
		`{"action":"caution"}`,
		// Nothing waits for a confirmation any more, so there is nothing to
		// cancel or confirm.
		`{"action":"cancel"}`,
		`{"action":"confirm_ban"}`,
		`{"action":"mute","user_id":5}`,
		`{"action":"delete","message_id":12}`,
		`{"action":"mute","minutes":"ten"}`,
	} {
		if got := env.moderate(asking(100, bekTarget()), args); got.OK || got.Error.Code != "invalid_arguments" {
			t.Errorf("%s = %+v, want invalid_arguments", args, got)
		}
	}
	env.nothingActed(t)

	// A long reason is kept short in the audit.
	if said := env.act(t, asking(101, bekTarget()), `{"action":"delete","reason":"`+strings.Repeat("я", 300)+`"}`); !strings.HasPrefix(said, "Bajarildi:") {
		t.Fatalf("delete with a long reason said %q", said)
	}
	if audit := env.audit.recorded(); len(audit) != 1 || len([]rune(audit[0].Reason)) > 201 {
		t.Errorf("audit = %+v, want the reason cut", audit)
	}
}

// Any member's turn can reach the tool, so the database's errors, which
// name its host and user, must not reach the model and so the group.
func TestModerateHidesStoreErrors(t *testing.T) {
	env := newModerationEnv(t)
	env.audit.countErr = errors.New("storage: count moderation: failed to connect to `user=maria_app database=maria_prod`")

	got := env.moderate(asking(100, bekTarget()), `{"action":"ban"}`)

	if got.OK || strings.Contains(got.Error.Message, "maria_prod") || got.Error.Message != "something went wrong on my side; try again later" {
		t.Errorf("ban = %+v, want the store's error hidden", got)
	}
	env.nothingActed(t)
}

// The model calling the tool twice for one message acts once, and is told
// not to report it again.
func TestModerateSecondCallInATurnSaysAlreadyDone(t *testing.T) {
	env := newModerationEnv(t)
	env.act(t, asking(100, bekTarget()), `{"action":"mute"}`)

	got := env.moderate(asking(100, bekTarget()), `{"action":"mute"}`)

	if !got.OK || !strings.Contains(string(got.Result), "already done") || strings.Contains(string(got.Result), "said") {
		t.Errorf("second call = %+v %s", got, got.Result)
	}
	if calls := env.telegram.made(); len(calls) != 1 {
		t.Errorf("calls = %q, want one", calls)
	}
}

// Stickers and GIFs are taken away for as long as asked, a day by default
// and a year at most, and given back; nothing else is taken.
func TestModerateTakesAwayAndGivesBackStickers(t *testing.T) {
	env := newModerationEnv(t)
	ctx := WithTurn(context.Background(), Caller{UserID: userID, ChatID: groupA, Owner: true, Human: true, UpdateID: 300, MessageID: 50, Target: bekTarget(), Words: "Maria, stiker tashashini blokla"}, &Sink{})

	said := env.act(t, ctx, `{"action":"no_stickers"}`)

	if want := "Bajarildi: Bek @bek 17.10 15:04 gacha stiker va GIF yubora olmaydi."; said != want {
		t.Errorf("said %q, want %q", said, want)
	}
	r := env.telegram.restricted()
	if len(r) != 1 || r[0].UserID != memberID || r[0].Permissions != telegram.NoStickers() || !r[0].Until.Equal(rulesNow.Add(24*time.Hour)) {
		t.Fatalf("restrictions = %+v, want Bek's stickers taken for a day", r)
	}
	if p := r[0].Permissions; !p.CanSendMessages || !p.CanSendPhotos || p.CanSendOtherMessages {
		t.Errorf("permissions = %+v, want only stickers and GIFs taken", p)
	}

	ctx = WithTurn(context.Background(), Caller{UserID: userID, ChatID: groupA, Owner: true, Human: true, UpdateID: 301, MessageID: 51, Target: bekTarget(), Words: "100 yilga stikerini blokla"}, &Sink{})
	said = env.act(t, ctx, `{"action":"no_stickers","minutes":52560000}`)
	if want := "Bajarildi: Bek @bek 16.10.2027 15:04 gacha stiker va GIF yubora olmaydi."; said != want {
		t.Errorf("said %q, want %q, a year at most", said, want)
	}

	ctx = WithTurn(context.Background(), Caller{UserID: userID, ChatID: groupA, Owner: true, Human: true, UpdateID: 302, MessageID: 52, Target: bekTarget(), Words: "stikerini och"}, &Sink{})
	if said := env.act(t, ctx, `{"action":"allow_stickers"}`); said != "Bajarildi: Bek @bek yana stiker va GIF yubora oladi." {
		t.Errorf("said %q", said)
	}
	if r := env.telegram.restricted(); len(r) != 3 || r[2].Permissions != telegram.AllPermissions() || !r[2].Until.IsZero() {
		t.Errorf("restrictions = %+v, want the stickers given back", r)
	}
}

// A kick is a ban lifted at once: the member is out and may come back.
func TestModerateKickRemovesAndLetsThemBack(t *testing.T) {
	kicking := func() context.Context {
		return WithTurn(context.Background(), Caller{UserID: userID, ChatID: groupA, Human: true, UpdateID: 100, MessageID: 50, Target: bekTarget(), Words: "Maria, buni guruhdan chiqar"}, &Sink{})
	}
	env := newModerationEnv(t)

	said := env.act(t, kicking(), `{"action":"kick"}`)

	if said != "Bajarildi: Bek @bek guruhdan chiqarildi, qayta qo'shilishi mumkin." {
		t.Errorf("said = %q", said)
	}
	if calls := env.telegram.made(); len(calls) != 2 || calls[0] != "banChatMember -100111 5005" || calls[1] != "unbanChatMember -100111 5005" {
		t.Errorf("calls = %q, want a ban, then its lifting", calls)
	}

	// A ban that cannot be lifted leaves them out for good: whoever asked
	// is told so.
	env = newModerationEnv(t)
	env.telegram.failing = "unbanChatMember"
	got := env.moderate(kicking(), `{"action":"kick"}`)
	if got.OK || !strings.Contains(got.Error.Message, "could not be lifted") {
		t.Errorf("kick with the unban refused = %+v", got)
	}
}

// "Block stickers for everyone" takes stickers and GIFs from the whole
// group and nothing else, with no reply or tag, and gives them back; the
// picture guard is no substitute for it.
func TestModerateLocksStickersForTheWholeGroup(t *testing.T) {
	env := newModerationEnv(t)
	noPolls := telegram.AllPermissions()
	noPolls.CanSendPolls = false
	env.telegram.groupPermissions = &noPolls
	ctx := WithTurn(context.Background(), Caller{UserID: userID, ChatID: groupA, Owner: true, Human: true, UpdateID: 310, MessageID: 60, Words: "hammaga stiker va gif blokla"}, &Sink{})

	said := env.act(t, ctx, `{"action":"lock","kind":"stickers"}`)

	if want := "Bajarildi: guruhda stiker va GIF yuborish yopildi."; said != want {
		t.Errorf("said %q, want %q", said, want)
	}
	if p := env.telegram.groupPermissions; p.CanSendOtherMessages || p.CanSendPolls || !p.CanSendMessages || !p.CanSendPhotos {
		t.Errorf("group permissions = %+v, want only stickers and GIFs taken and polls still off", p)
	}

	ctx = WithTurn(context.Background(), Caller{UserID: userID, ChatID: groupA, Owner: true, Human: true, UpdateID: 311, MessageID: 61, Words: "hammaga stikerni och"}, &Sink{})
	if said := env.act(t, ctx, `{"action":"unlock","kind":"stickers"}`); said != "Bajarildi: guruhda stiker va GIF yuborish ochildi." {
		t.Errorf("said %q", said)
	}
	if p := env.telegram.groupPermissions; !p.CanSendOtherMessages || p.CanSendPolls {
		t.Errorf("group permissions = %+v, want stickers back and polls still off", p)
	}
}

// Taking a member's photos leaves their other limits as they are, and
// giving them back keeps the rest of the restriction and its end: stickers
// stay taken, and a muted member stays muted.
func TestModeratePhotosKeepTheMembersOtherLimits(t *testing.T) {
	env := newModerationEnv(t)
	noStickers := telegram.NoStickers()
	stickersEnd := rulesNow.Add(48 * time.Hour)
	env.chat.set(memberID, telegram.ChatMember{Status: "restricted", StillIn: true, ChatPermissions: noStickers, UntilDate: stickersEnd.Unix(), CanInviteUsers: true})
	ctx := WithTurn(context.Background(), Caller{UserID: userID, ChatID: groupA, Owner: true, Human: true, UpdateID: 320, MessageID: 70, Target: bekTarget(), Words: "rasm tashomasin"}, &Sink{})

	said := env.act(t, ctx, `{"action":"no_photos"}`)

	if want := "Bajarildi: Bek @bek 17.10 15:04 gacha rasm yubora olmaydi."; said != want {
		t.Errorf("said %q, want %q", said, want)
	}
	r := env.telegram.restricted()
	if p := r[0].Permissions; p.CanSendPhotos || p.CanSendOtherMessages || !p.CanSendMessages || !p.CanInviteUsers {
		t.Errorf("permissions = %+v, want photos and stickers taken, the rest kept", p)
	}

	env.chat.set(memberID, telegram.ChatMember{Status: "restricted", StillIn: true, ChatPermissions: r[0].Permissions, UntilDate: stickersEnd.Unix()})
	ctx = WithTurn(context.Background(), Caller{UserID: userID, ChatID: groupA, Owner: true, Human: true, UpdateID: 321, MessageID: 71, Target: bekTarget(), Words: "rasmini och"}, &Sink{})
	if said := env.act(t, ctx, `{"action":"allow_photos"}`); said != "Bajarildi: Bek @bek yana rasm yubora oladi." {
		t.Errorf("said %q", said)
	}
	r = env.telegram.restricted()
	if p := r[1].Permissions; !p.CanSendPhotos || p.CanSendOtherMessages || !r[1].Until.Equal(stickersEnd) {
		t.Errorf("restriction = %+v, want photos back, stickers still taken until %v", r[1], stickersEnd)
	}

	env.chat.set(memberID, telegram.ChatMember{Status: "restricted", StillIn: true, ChatPermissions: telegram.NoPermissions()})
	ctx = WithTurn(context.Background(), Caller{UserID: userID, ChatID: groupA, Owner: true, Human: true, UpdateID: 322, MessageID: 72, Target: bekTarget(), Words: "stikerini ham blokla"}, &Sink{})
	env.act(t, ctx, `{"action":"no_stickers"}`)
	if p := env.telegram.restricted()[2].Permissions; p.CanSendMessages {
		t.Errorf("permissions = %+v, want a muted member to stay muted when their stickers are taken", p)
	}
}

func TestModerateLocksPhotosForTheWholeGroup(t *testing.T) {
	env := newModerationEnv(t)
	noStickers := telegram.NoStickers()
	env.telegram.groupPermissions = &noStickers
	ctx := WithTurn(context.Background(), Caller{UserID: userID, ChatID: groupA, Owner: true, Human: true, UpdateID: 330, MessageID: 80, Words: "hammaga rasm tashashni yop"}, &Sink{})

	if said := env.act(t, ctx, `{"action":"lock","kind":"photos"}`); said != "Bajarildi: guruhda rasm yuborish yopildi." {
		t.Errorf("said %q", said)
	}
	if p := env.telegram.groupPermissions; p.CanSendPhotos || p.CanSendOtherMessages || !p.CanSendMessages {
		t.Errorf("group permissions = %+v, want photos taken and stickers still off", p)
	}
}

// groupAdminEnv is newModerationEnv where the bot and the person asking
// also hold the rights the group's own settings need.
func groupAdminEnv(t *testing.T) *moderationEnv {
	env := newModerationEnv(t)
	all := append([]string{telegram.RightChangeInfo, telegram.RightInviteUsers, telegram.RightPromoteMembers}, moderationRights...)
	env.chat.set(rulesBotID, admin(all...))
	env.chat.set(userID, admin(all...))
	return env
}

// inGroupA ends a recorded call that names groupA and no one in it.
var inGroupA = fmt.Sprintf("%d 0", groupA)

func groupTurn(updateID int64, words string) context.Context {
	return WithTurn(context.Background(), Caller{UserID: userID, ChatID: groupA, Human: true, UpdateID: updateID, MessageID: updateID, Words: words}, &Sink{})
}

// The group's name, description, photo, pins and invite links are set with
// no reply or tag.
func TestModerateEditsTheGroup(t *testing.T) {
	env := groupAdminEnv(t)

	if said := env.act(t, groupTurn(400, "guruh nomini BS Chat qil"), `{"action":"set_title","text":"BS Chat"}`); said != "Bajarildi: guruh nomi «BS Chat» bo'ldi." {
		t.Errorf("said %q", said)
	}
	env.act(t, groupTurn(401, "tavsifini yangila"), `{"action":"set_description","text":"MLBB chat"}`)
	env.act(t, groupTurn(402, "guruh rasmini olib tashla"), `{"action":"delete_photo"}`)
	env.act(t, groupTurn(403, "hamma pinlarni ol"), `{"action":"unpin_all"}`)
	want := []string{"setChatTitle BS Chat " + inGroupA, "setChatDescription MLBB chat " + inGroupA, "deleteChatPhoto " + inGroupA, "unpinAllChatMessages " + inGroupA}
	if got := env.telegram.made(); !slices.Equal(got, want) {
		t.Errorf("calls = %q, want %q", got, want)
	}

	got := env.moderate(groupTurn(404, "taklif havolasi ber"), `{"action":"invite_link","text":"reklama","minutes":60}`)
	var link struct {
		Link string `json:"link"`
	}
	if !got.OK || json.Unmarshal(got.Result, &link) != nil || link.Link != "https://t.me/+abc" {
		t.Errorf("invite_link = %+v %s", got, got.Result)
	}
	if calls := env.telegram.made(); calls[len(calls)-1] != fmt.Sprintf("createChatInviteLink reklama %d %d", groupA, rulesNow.Add(time.Hour).Unix()) {
		t.Errorf("last call = %q, want a named link ending in an hour", calls[len(calls)-1])
	}

	before := len(env.telegram.made())
	if got := env.moderate(groupTurn(406, "guruh nomini o'zgartir"), `{"action":"set_title","text":""}`); got.OK || got.Error.Code != "invalid_arguments" {
		t.Errorf("an empty title = %+v", got)
	}
	if len(env.telegram.made()) != before {
		t.Errorf("Telegram was asked: %q", env.telegram.made()[before:])
	}
}

// The group photo is the one in the asker's message, sent as a JPEG.
func TestModerateSetsTheGroupPhotoFromTheMessage(t *testing.T) {
	env := groupAdminEnv(t)
	if got := env.moderate(groupTurn(410, "shu rasmni guruhga qo'y"), `{"action":"set_photo"}`); got.OK || got.Error.Code != "invalid_arguments" {
		t.Errorf("no photo in the message = %+v", got)
	}

	var picture bytes.Buffer
	if err := jpeg.Encode(&picture, image.NewRGBA(image.Rect(0, 0, 8, 8)), nil); err != nil {
		t.Fatal(err)
	}
	ctx := WithTurn(context.Background(), Caller{UserID: userID, ChatID: groupA, Human: true, UpdateID: 411, MessageID: 411, Words: "shu rasmni guruhga qo'y", Picture: picture.Bytes()}, &Sink{})
	env.act(t, ctx, `{"action":"set_photo"}`)
	if calls := env.telegram.made(); len(calls) != 1 || calls[0] != fmt.Sprintf("setChatPhoto %d bytes %s", picture.Len(), inGroupA) {
		t.Errorf("calls = %q", calls)
	}
}

// The group's sticker pack is the pack of the sticker replied to, set only
// where Telegram allows one; undo puts the old
// pack back, and removing it is undone too.
func TestModerateSetsTheGroupStickerPack(t *testing.T) {
	env := groupAdminEnv(t)
	sticker := &Target{MessageID: 77, UserID: memberID, Name: "Bek", StickerSet: "cats_by_x"}
	ctx := func(updateID int64, words string, target *Target) context.Context {
		return WithTurn(context.Background(), Caller{UserID: userID, ChatID: groupA, Human: true, UpdateID: updateID, MessageID: updateID, Target: target, Words: words}, &Sink{})
	}

	expectRefusal(t, env.moderate(ctx(440, "shu stikerlarni guruhga qo'y", sticker), `{"action":"set_sticker_set"}`), "forbidden", "supergroups big enough")
	env.telegram.chat.CanSetStickerSet, env.telegram.chat.StickerSetName = true, "old_pack"
	if got := env.moderate(ctx(441, "shu stikerlarni guruhga qo'y", &Target{MessageID: 78, UserID: memberID, Text: "salom"}), `{"action":"set_sticker_set"}`); got.OK || got.Error.Code != "invalid_arguments" {
		t.Errorf("no sticker replied to = %+v", got)
	}
	env.nothingActed(t)

	if said := env.act(t, ctx(443, "shu stiker paketni guruhga qo'y", sticker), `{"action":"set_sticker_set"}`); said != "Bajarildi: guruhning stiker to'plami endi «cats_by_x»." {
		t.Errorf("said %q", said)
	}
	env.act(t, ctx(444, "orqaga qaytar", nil), `{"action":"undo"}`)
	env.act(t, ctx(445, "guruh stikerpakini olib tashla", nil), `{"action":"delete_sticker_set"}`)
	env.act(t, ctx(446, "qaytar", nil), `{"action":"undo"}`)
	want := []string{"setChatStickerSet cats_by_x " + inGroupA, "setChatStickerSet old_pack " + inGroupA, "deleteChatStickerSet " + inGroupA, "setChatStickerSet old_pack " + inGroupA}
	if got := env.telegram.made(); !slices.Equal(got, want) {
		t.Errorf("calls = %q, want %q", got, want)
	}
}

// Group settings need their own right: an admin who may only delete and
// mute cannot rename the group, and neither can the bot without it.
func TestModerateGroupEditsNeedTheRight(t *testing.T) {
	env := newModerationEnv(t)
	env.chat.set(rulesBotID, admin(telegram.RightChangeInfo))
	ctx := WithTurn(context.Background(), Caller{UserID: userID, ChatID: groupA, Human: true, UpdateID: 420, MessageID: 420, Words: "guruh nomini Test qil"}, &Sink{})
	if got := env.moderate(ctx, `{"action":"set_title","text":"Test"}`); got.OK || !strings.Contains(got.Error.Message, "change") {
		t.Errorf("an admin without the right = %+v", got)
	}

	env = newModerationEnv(t)
	env.chat.set(userID, admin(telegram.RightChangeInfo))
	if got := env.moderate(ctx, `{"action":"set_title","text":"Test"}`); got.OK || !strings.Contains(got.Error.Message, "I don't have the right") {
		t.Errorf("a bot without the right = %+v", got)
	}
	env.nothingActed(t)
}

// Locking one kind keeps every other permission the group had.
func TestModerateLocksOneKindAndKeepsTheRest(t *testing.T) {
	env := groupAdminEnv(t)
	noPolls := telegram.AllPermissions()
	noPolls.CanSendPolls = false
	env.telegram.groupPermissions = &noPolls

	if said := env.act(t, groupTurn(430, "guruhda yozishni yop"), `{"action":"lock","kind":"messages"}`); said != "Bajarildi: guruhda xabar yozish yopildi." {
		t.Errorf("said %q", said)
	}
	if p := env.telegram.groupPermissions; p.CanSendMessages || p.CanSendPolls || !p.CanSendPhotos || !p.CanSendVoiceNotes {
		t.Errorf("permissions = %+v, want only messages locked, polls still off", p)
	}
	env.act(t, groupTurn(431, "ovozli xabarni yop"), `{"action":"lock","kind":"voice"}`)
	if p := env.telegram.groupPermissions; p.CanSendVoiceNotes || p.CanSendVideoNotes || p.CanSendMessages {
		t.Errorf("permissions = %+v, want voice and round videos locked too", p)
	}
	if got := env.moderate(groupTurn(432, "yop"), `{"action":"lock","kind":"everything"}`); got.OK || got.Error.Code != "invalid_arguments" {
		t.Errorf("an unknown kind = %+v", got)
	}
}

// A member is made an admin with the bot's own moderation rights at most,
// never the right to make admins; only admins the bot can change are
// demoted or titled.
func TestModeratePromotesAndDemotes(t *testing.T) {
	env := groupAdminEnv(t)
	ctx := WithTurn(context.Background(), Caller{UserID: userID, ChatID: groupA, Human: true, UpdateID: 440, MessageID: 440, Target: bekTarget(), Words: "/promote"}, &Sink{})

	if said := env.act(t, ctx, `{"action":"promote"}`); said != "Bajarildi: Bek @bek endi admin." {
		t.Errorf("said %q", said)
	}
	rights := telegram.AdminRights{CanDeleteMessages: true, CanRestrictMembers: true, CanPinMessages: true, CanInviteUsers: true}
	if calls := env.telegram.made(); len(calls) != 2 || calls[0] != fmt.Sprintf("promoteChatMember %+v %d %d", rights, groupA, memberID) ||
		calls[1] != fmt.Sprintf("setChatAdministratorCustomTitle Moderator %d %d", groupA, memberID) {
		t.Errorf("calls = %q", calls)
	}

	ctx = WithTurn(context.Background(), Caller{UserID: userID, ChatID: groupA, Human: true, UpdateID: 441, MessageID: 441, Target: bekTarget(), Words: "adminlikdan ol"}, &Sink{})
	if got := env.moderate(ctx, `{"action":"demote"}`); got.OK || !strings.Contains(got.Error.Message, "not an admin") {
		t.Errorf("demoting a plain member = %+v", got)
	}
	others := admin(telegram.RightDeleteMessages)
	env.chat.set(memberID, others)
	if got := env.moderate(ctx, `{"action":"demote"}`); got.OK || !strings.Contains(got.Error.Message, "made by another admin") {
		t.Errorf("demoting another admin's admin = %+v", got)
	}
	mine := admin(telegram.RightDeleteMessages)
	mine.CanBeEdited = true
	env.chat.set(memberID, mine)
	env.act(t, ctx, `{"action":"demote"}`)
	ctx = WithTurn(context.Background(), Caller{UserID: userID, ChatID: groupA, Human: true, UpdateID: 442, MessageID: 442, Target: bekTarget(), Words: "unvonini Moderator qil"}, &Sink{})
	env.act(t, ctx, `{"action":"admin_title","text":"Moderator"}`)
	calls := env.telegram.made()
	if calls[2] != fmt.Sprintf("promoteChatMember %+v %d %d", telegram.AdminRights{}, groupA, memberID) || calls[3] != fmt.Sprintf("setChatAdministratorCustomTitle Moderator %d %d", groupA, memberID) {
		t.Errorf("calls = %q", calls)
	}
	// An empty title, which Telegram takes but does not show, is taken off
	// by making them a member and an admin again with the rights they had.
	ctx = WithTurn(context.Background(), Caller{UserID: userID, ChatID: groupA, Human: true, UpdateID: 443, MessageID: 443, Target: bekTarget(), Words: "unvonini olib tashla"}, &Sink{})
	env.act(t, ctx, `{"action":"admin_title","text":""}`)
	calls = env.telegram.made()
	kept := telegram.AdminRights{CanDeleteMessages: true}
	if len(calls) != 6 || calls[4] != fmt.Sprintf("promoteChatMember %+v %d %d", telegram.AdminRights{}, groupA, memberID) || calls[5] != fmt.Sprintf("promoteChatMember %+v %d %d", kept, groupA, memberID) {
		t.Errorf("calls = %q", calls)
	}
}

// A regular member's tag is set by those holding the tags right, the bot
// too; an emoji or a tag too long is refused, an empty one takes it off,
// and undo puts the old one back.
func TestModerateSetsAMembersTag(t *testing.T) {
	env := newModerationEnv(t)
	all := append([]string{telegram.RightManageTags}, moderationRights...)
	env.chat.set(rulesBotID, admin(all...))
	env.chat.set(userID, admin(all...))
	env.chat.set(memberID, telegram.ChatMember{Status: "member", Tag: "Yangi", User: &telegram.User{ID: memberID, FirstName: "Bek", Username: "bek"}})
	turn := func(id int64, words string) context.Context {
		return WithTurn(context.Background(), Caller{UserID: userID, ChatID: groupA, Human: true, UpdateID: id, MessageID: id, Target: bekTarget(), Words: words}, &Sink{})
	}

	if said := env.act(t, turn(450, "bunga Pro tegini qo'y"), `{"action":"member_tag","text":"Pro"}`); said != "Bajarildi: Bek @bek tegi «Pro» bo'ldi." {
		t.Errorf("said %q", said)
	}
	// One's own tag is no act on oneself refused: an admin asking is told
	// theirs is a title.
	self := WithTurn(context.Background(), Caller{UserID: userID, ChatID: groupA, Human: true, UpdateID: 448, MessageID: 448, Target: &Target{UserID: userID, MessageID: 448}, Words: "/tag Abu solo"}, &Sink{})
	if got := env.moderate(self, `{"action":"member_tag","text":"Abu solo"}`); got.OK || !strings.Contains(got.Error.Message, "admin_title") {
		t.Errorf("one's own tag = %+v", got)
	}
	env.chat.set(memberID, telegram.ChatMember{Status: "administrator", User: &telegram.User{ID: memberID, FirstName: "Bek", Username: "bek"}})
	if got := env.moderate(turn(449, "tegini Pro qil"), `{"action":"member_tag","text":"Pro"}`); got.OK || !strings.Contains(got.Error.Message, "admin_title") {
		t.Errorf("an admin's member tag = %+v", got)
	}
	env.chat.set(memberID, telegram.ChatMember{Status: "member", Tag: "Yangi", User: &telegram.User{ID: memberID, FirstName: "Bek", Username: "bek"}})
	for _, args := range []string{`{"action":"member_tag","text":"🔥 Pro"}`, `{"action":"member_tag","text":"` + strings.Repeat("a", 17) + `"}`} {
		if got := env.moderate(turn(451, "tegini o'zgartir"), args); got.OK || !strings.Contains(got.Error.Message, "no emoji") {
			t.Errorf("%s = %+v", args, got)
		}
	}
	if said := env.act(t, turn(452, "tegini olib tashla"), `{"action":"member_tag","text":""}`); !strings.Contains(said, "olib tashlandi") {
		t.Errorf("said %q", said)
	}
	env.act(t, turn(453, "orqaga qaytar"), `{"action":"undo"}`)
	want := []string{
		fmt.Sprintf("setChatMemberTag Pro %d %d", groupA, memberID),
		fmt.Sprintf("setChatMemberTag  %d %d", groupA, memberID),
		fmt.Sprintf("setChatMemberTag Yangi %d %d", groupA, memberID),
	}
	if calls := env.telegram.made(); !slices.Equal(calls, want) {
		t.Errorf("calls = %q\nwant %q", calls, want)
	}

	env.chat.set(userID, admin(moderationRights...))
	if got := env.moderate(turn(454, "tegini Pro qil"), `{"action":"member_tag","text":"Pro"}`); got.OK {
		t.Errorf("an admin without the tags right = %+v", got)
	}
}

// A kick cannot be undone by the bot, so it is not kept as undoable.
func TestKickIsNotUndoable(t *testing.T) {
	env := newModerationEnv(t)
	state, err := env.moderation.snapshot(context.Background(), order{caller: Caller{ChatID: groupA}, action: actionKick, target: Target{UserID: memberID}})
	if err != nil || state != nil {
		t.Errorf("snapshot = %s, %v; want none", state, err)
	}
}

// A name is found in either script and either spelling, with the endings a
// sentence gives it.
func TestNamedByFoldsSpellings(t *testing.T) {
	for _, c := range []struct {
		words, name string
		want        bool
	}{
		{"шохрухга админ бер", "Шахрух", true},
		{"shoxruxni mut qil", "Шахрух", true},
		{"Азаматни чиқар", "Azamat", true},
		{"qodirga ber", "Kodir", true},
		{"salom hammaga", "Шахрух", false},
		{"шох", "Шахрух", false},
	} {
		if got := namedBy(wordsOf(c.words), c.name); got != c.want {
			t.Errorf("namedBy(%q, %q) = %t, want %t", c.words, c.name, got, c.want)
		}
	}
}

// "1 daqiqaga ban ber" mutes for that while.
func TestTimedBanMutes(t *testing.T) {
	env := newModerationEnv(t)
	turn := func(id int64, words string) context.Context {
		return WithTurn(context.Background(), Caller{UserID: userID, ChatID: groupA, Human: true, UpdateID: id, MessageID: 50, Target: bekTarget(), Words: words}, &Sink{})
	}
	if got := env.moderate(turn(700, "1 daqiqaga ban ber shunga maria"), `{"action":"mute","minutes":1}`); !got.OK {
		t.Errorf("a timed ban as a mute = %+v", got)
	}
}

// An owner may make themselves admin; a title the model names admin_title
// is taken as the text.
func TestOwnerPromotesThemselves(t *testing.T) {
	env := groupAdminEnv(t)
	env.chat.set(userID, telegram.ChatMember{Status: "member", User: &telegram.User{ID: userID, FirstName: "Aziz"}})
	ctx := WithTurn(context.Background(), Caller{UserID: userID, ChatID: groupA, Human: true, Owner: true, UpdateID: 720, MessageID: 720,
		Target: &Target{UserID: userID, Owner: true}, Words: "admin ber menga"}, &Sink{})
	if got := env.moderate(ctx, `{"action":"promote","admin_title":"Boss"}`); !got.OK {
		t.Fatalf("an owner's own promote = %+v", got)
	}
	if calls := env.telegram.made(); len(calls) != 2 || !strings.Contains(calls[1], "setChatAdministratorCustomTitle Boss") {
		t.Errorf("calls = %q", calls)
	}
}

// An admin the bot made is demoted, then muted, banned or kicked, when the
// person asking may take adminship away; another admin's admin, or an
// asker without that right, is refused as before.
func TestModerateDemotesItsOwnAdminFirst(t *testing.T) {
	env := groupAdminEnv(t)
	mine := admin(telegram.RightDeleteMessages)
	mine.CanBeEdited = true
	env.chat.set(memberID, mine)
	ctx := WithTurn(context.Background(), Caller{UserID: userID, ChatID: groupA, Human: true, UpdateID: 460, MessageID: 460, Target: bekTarget(), Words: "mute ber"}, &Sink{})

	said := env.act(t, ctx, `{"action":"mute","minutes":10}`)
	if !strings.HasPrefix(said, "Bajarildi: Bek @bek adminlikdan olindi va ") {
		t.Errorf("said %q", said)
	}
	calls := env.telegram.made()
	if len(calls) != 2 || calls[0] != fmt.Sprintf("promoteChatMember %+v %d %d", telegram.AdminRights{}, groupA, memberID) || !strings.HasPrefix(calls[1], "restrictChatMember") {
		t.Errorf("calls = %q", calls)
	}

	env.chat.set(memberID, admin(telegram.RightDeleteMessages))
	ctx = WithTurn(context.Background(), Caller{UserID: userID, ChatID: groupA, Human: true, UpdateID: 461, MessageID: 461, Target: bekTarget(), Words: "mute ber"}, &Sink{})
	if got := env.moderate(ctx, `{"action":"mute"}`); got.OK || !strings.Contains(got.Error.Message, "is an admin of this group") {
		t.Errorf("muting another admin's admin = %+v", got)
	}

	env.chat.set(memberID, mine)
	env.chat.set(userID, admin(moderationRights...))
	ctx = WithTurn(context.Background(), Caller{UserID: userID, ChatID: groupA, Human: true, UpdateID: 462, MessageID: 462, Target: bekTarget(), Words: "ban"}, &Sink{})
	if got := env.moderate(ctx, `{"action":"ban"}`); got.OK || !strings.Contains(got.Error.Message, "is an admin of this group") {
		t.Errorf("an asker who may not demote = %+v", got)
	}
	if calls := env.telegram.made(); len(calls) != 2 {
		t.Errorf("calls = %q", calls)
	}
}

// Any member may have themselves muted, banned, kicked or limited, with no
// right, by saying so; never unmuted,
// unbanned or promoted, and the creator is kept off as ever.
func TestModerateLetsAMemberLimitThemselves(t *testing.T) {
	env := newModerationEnv(t)
	env.chat.set(userID, telegram.ChatMember{Status: "member", User: &telegram.User{ID: userID, FirstName: "Ali"}})

	if said := env.act(t, asking(100, nil), `{"action":"mute","self":true,"minutes":5}`); !strings.HasPrefix(said, "Bajarildi:") {
		t.Fatalf("a member's own mute said %q", said)
	}
	if said := env.act(t, asking(101, nil), `{"action":"no_stickers","self":true}`); !strings.HasPrefix(said, "Bajarildi:") {
		t.Errorf("one's own no_stickers said %q", said)
	}
	// Replying to one's own message without saying so is no such word.
	own := &Target{MessageID: 27, UserID: userID, Name: "Ali"}
	expectRefusal(t, env.moderate(asking(102, own), `{"action":"mute"}`), "forbidden", "only admins of this group")
	for i, args := range []string{`{"action":"unmute","self":true}`, `{"action":"promote","self":true}`, `{"action":"allow_stickers","self":true}`} {
		expectRefusal(t, env.moderate(asking(int64(110+i), nil), args), "forbidden", "I can't do that to")
	}
	calls := env.telegram.made()
	if len(calls) != 2 || !strings.HasPrefix(calls[0], "restrictChatMember -100111 ") || !strings.HasPrefix(calls[1], "restrictChatMember -100111 ") {
		t.Errorf("calls = %q, want two restrictions of the asker", calls)
	}

	creator := newModerationEnv(t)
	creator.chat.set(userID, telegram.ChatMember{Status: "creator"})
	expectRefusal(t, creator.moderate(asking(120, nil), `{"action":"mute","self":true}`), "forbidden", "that member is the group's creator")
	creator.nothingActed(t)
}
