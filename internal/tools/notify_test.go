package tools

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"telegram-ai-bot/internal/storage"
	"telegram-ai-bot/internal/telegram"
)

// fakeNotices is the daily allowance of one message per group.
type fakeNotices struct {
	mu       sync.Mutex
	taken    map[int64]bool
	released []int64
	next     int64
}

func (f *fakeNotices) ReserveOwnerNotice(_ context.Context, chatID, _ int64, _ time.Time) (int64, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.taken[chatID] {
		return 0, false, nil
	}
	f.taken[chatID] = true
	f.next++
	return f.next, true, nil
}

func (f *fakeNotices) ReleaseOwnerNotice(_ context.Context, id int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.released = append(f.released, id)
	for chat := range f.taken {
		delete(f.taken, chat)
	}
	return nil
}

// fakeOwnerChats knows each owner's username and the group's title, and
// records what was sent.
type fakeOwnerChats struct {
	mu      sync.Mutex
	chats   map[int64]telegram.Chat
	blocked map[int64]bool
	sent    []telegram.Outgoing
	copies  []copiedMessage
}

type copiedMessage struct{ to, from, id int64 }

func (f *fakeOwnerChats) CopyMessage(_ context.Context, chatID, fromChatID, messageID int64, _ string) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.copies = append(f.copies, copiedMessage{to: chatID, from: fromChatID, id: messageID})
	return 2, nil
}

func (f *fakeOwnerChats) GetChat(_ context.Context, chatID int64) (telegram.Chat, error) {
	if chat, ok := f.chats[chatID]; ok {
		return chat, nil
	}
	return telegram.Chat{}, errors.New("chat not found")
}

func (f *fakeOwnerChats) SendMessage(_ context.Context, msg telegram.Outgoing) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.blocked[msg.ChatID] {
		return 0, &telegram.APIError{Code: 403, Description: "Forbidden: bot can't initiate conversation with a user"}
	}
	f.sent = append(f.sent, msg)
	return 1, nil
}

const ownerA, ownerB = int64(9101), int64(9102)

type notifyEnv struct {
	notices *fakeNotices
	chats   *fakeOwnerChats
	reg     *Registry
}

func newNotifyEnv(t *testing.T) *notifyEnv {
	t.Helper()
	env := &notifyEnv{
		notices: &fakeNotices{taken: map[int64]bool{}},
		chats: &fakeOwnerChats{chats: map[int64]telegram.Chat{
			ownerA: {ID: ownerA, Type: "private", Username: "pronium"},
			ownerB: {ID: ownerB, Type: "private", Username: "TursunoffM"},
			groupA: {ID: groupA, Type: "supergroup", Title: "Do'stlar"},
		}, blocked: map[int64]bool{}},
	}
	env.reg = mustRegistry(t, NotifyOwnerTool(NotifyOptions{Quota: env.notices, Telegram: env.chats, Owners: []int64{ownerA, ownerB}, Location: tashkent, Now: func() time.Time { return rulesNow }}))
	return env
}

func (env *notifyEnv) notify(ctx context.Context, args string) envelope {
	caller, _ := CallerFrom(ctx)
	var got envelope
	_ = json.Unmarshal([]byte(env.reg.Execute(ctx, caller.UserID, "notify_owner", args)), &got)
	return got
}

func notifying(words string) context.Context {
	return WithTurn(context.Background(), Caller{UserID: userID, ChatID: groupA, Name: "Muhammadqodir @mq", Human: true, UpdateID: 100, MessageID: 50, Words: words}, &Sink{})
}

// The asker's own words go to the named owner, with the group and who
// asked, never words the model chose.
func TestNotifyOwnerSendsTheAskersWordsToTheNamedOwner(t *testing.T) {
	env := newNotifyEnv(t)
	got := env.notify(notifying("Мариа @pronium га ёз лимит бўйича сўров тушяпти"), `{"owner":"@Pronium","goal":"yozmoqchi","reason":"limit tushyapti"}`)
	if !got.OK || !strings.Contains(string(got.Result), `"sent":["@pronium"]`) {
		t.Fatalf("notify = %+v %s", got, got.Result)
	}
	if len(env.chats.sent) != 1 {
		t.Fatalf("sent = %+v, want one message", env.chats.sent)
	}
	msg := env.chats.sent[0]
	if msg.ChatID != ownerA || !strings.Contains(msg.Text, "Do'stlar") || !strings.Contains(msg.Text, "Muhammadqodir @mq") || !strings.Contains(msg.Text, "лимит бўйича сўров тушяпти") {
		t.Errorf("message = %+v", msg)
	}
}

// A photo is passed on itself, after the notice: its label alone, "<photo>",
// told the owner nothing (2026-12-09).
func TestNotifyOwnerCopiesTheAskersPhoto(t *testing.T) {
	env := newNotifyEnv(t)
	ctx := WithTurn(context.Background(), Caller{UserID: userID, ChatID: groupA, Name: "Dima", Human: true, MessageID: 50, Words: "<photo>", Media: true}, &Sink{})
	if got := env.notify(ctx, `{"owner":"pronium","goal":"yozmoqchi","reason":"nosozlik bor"}`); !got.OK {
		t.Fatalf("notify = %+v", got)
	}
	want := []copiedMessage{{to: ownerA, from: groupA, id: 50}}
	if len(env.chats.copies) != 1 || env.chats.copies[0] != want[0] {
		t.Errorf("copies = %+v, want %+v", env.chats.copies, want)
	}
	env2 := newNotifyEnv(t)
	env2.notify(notifying("faqat matn"), `{"owner":"pronium","goal":"yozmoqchi","reason":"nosozlik bor"}`)
	if len(env2.chats.copies) != 0 {
		t.Errorf("text message copied: %+v", env2.chats.copies)
	}
}

func TestNotifyOwnerWithoutANameGoesToEveryOwner(t *testing.T) {
	env := newNotifyEnv(t)
	if got := env.notify(notifying("egalarga ayt: guruhda reklama ko'p"), `{"goal":"yozmoqchi","reason":"guruhda reklama ko'p"}`); !got.OK || len(env.chats.sent) != 2 {
		t.Errorf("notify = %+v %s, sent %d; want both owners", got, got.Result, len(env.chats.sent))
	}
}

// One message a group a day, as the owner asked.
func TestNotifyOwnerIsOnceADayPerGroup(t *testing.T) {
	env := newNotifyEnv(t)
	env.notify(notifying("birinchi"), `{"owner":"pronium","goal":"yozmoqchi","reason":"nosozlik bor"}`)
	got := env.notify(notifying("ikkinchi"), `{"owner":"pronium","goal":"yozmoqchi","reason":"nosozlik bor"}`)
	if got.OK || !strings.Contains(got.Error.Message, "once a day") || len(env.chats.sent) != 1 {
		t.Errorf("second = %+v, sent %d; want refused and only the first sent", got, len(env.chats.sent))
	}
}

func TestNotifyOwnerRefusals(t *testing.T) {
	t.Run("not an owner", func(t *testing.T) {
		env := newNotifyEnv(t)
		got := env.notify(notifying("yoz"), `{"owner":"@stranger"}`)
		if got.OK || len(env.chats.sent) != 0 || len(env.notices.taken) != 0 {
			t.Errorf("notify = %+v; want refused before the day's message is taken", got)
		}
	})
	t.Run("the owner never started the bot", func(t *testing.T) {
		env := newNotifyEnv(t)
		env.chats.blocked[ownerA] = true
		got := env.notify(notifying("yoz"), `{"owner":"pronium","goal":"yozmoqchi","reason":"nosozlik bor"}`)
		if got.OK || !strings.Contains(got.Error.Message, "/start") || len(env.notices.released) != 1 {
			t.Errorf("notify = %+v, released %v; want the reason and the day's message given back", got, env.notices.released)
		}
	})
	t.Run("private chat", func(t *testing.T) {
		env := newNotifyEnv(t)
		private := WithTurn(context.Background(), Caller{UserID: userID, ChatID: userID, Human: true, UpdateID: 100, Words: "yoz"}, &Sink{})
		if got := env.notify(private, `{}`); got.OK {
			t.Errorf("notify = %+v; want refused outside a group", got)
		}
	})
	t.Run("nothing to pass on", func(t *testing.T) {
		env := newNotifyEnv(t)
		if got := env.notify(notifying("  "), `{}`); got.OK {
			t.Errorf("notify = %+v; want refused with no words", got)
		}
	})
}

// A reply such as "Nohaqlik" reaches the owners with the message it answers
// and a link to it, or they cannot tell what it is about (2026-11-27).
func TestNotifyOwnerCarriesTheRepliedMessage(t *testing.T) {
	env := newNotifyEnv(t)
	caller := Caller{UserID: userID, ChatID: groupA, Name: "Umarxon @u", Human: true, UpdateID: 100, MessageID: 50, Words: "Nohaqlik",
		Target: &Target{MessageID: 49, UserID: 777, Name: "Maria", IsBot: true, Text: "🧠 Bek, farosatingiz +10 gram oshdi."}}
	if got := env.notify(WithTurn(context.Background(), caller, &Sink{}), `{"goal":"yozmoqchi","reason":"nohaqlik bo'lgan"}`); !got.OK {
		t.Fatalf("notify = %+v", got)
	}
	text := env.chats.sent[0].Text
	if !strings.Contains(text, "🤖 **Maria:** 🧠 Bek, farosatingiz +10 gram oshdi.\n\n👉 **Umarxon @u:** Nohaqlik") {
		t.Errorf("message = %q", text)
	}
	if got := messageLink(-1001234567, 50); got != "https://t.me/c/1234567/50" {
		t.Errorf("link = %q", got)
	}
	if got := messageLink(-4567, 50); got != "" {
		t.Errorf("basic group link = %q", got)
	}
}

// fakeThread is the group's newest messages with the bot, newest first.
type fakeThread []storage.ThreadMessage

func (f fakeThread) GroupThread(context.Context, int64, int) ([]storage.ThreadMessage, error) {
	return f, nil
}

// A reply to the bot's answer carries the replies before it, back to the
// member's message they began with, which only a quote of it kept
// (2026-12-14: "Hal qilmayaptida" said nothing of the 30 boxes).
func TestNotifyOwnerCarriesTheThreadBeforeTheReply(t *testing.T) {
	env := newNotifyEnv(t)
	const umar, owner = "Umarxon @u", "Azizbek @pronium [owner]"
	quote := func(header, quoted, author, words string) string {
		return header + "\n" + quoted + "\n" + QuoteEnd + "\n\n" + author + ": " + words
	}
	thread := fakeThread{
		{MessageID: 934, ReplyTo: 933, Bot: true, Content: "@pronium shu yerda-ku, boxlaringizni hal qilib beradilar."},
		{MessageID: 933, ReplyTo: 932, Author: umar, Content: quote(QuoteFromBot, "Umarxon, mana, sizga Dinay…", umar, "Dinay kerakmas, menga boxlarim kerak")},
		{MessageID: 932, ReplyTo: 931, Bot: true, Content: "Umarxon, mana, sizga Dinay. 30 ta boxning alami bosilar."},
		{MessageID: 931, ReplyTo: 930, Author: owner, Content: quote(strings.Replace(QuoteFromMember, "%s", umar, 1), "Siz meni 30 ta boximni hali bermadingiz", owner, "dinay quyib ber bu bolaga")},
		{MessageID: 900, Author: "Boshqa @x", Content: "Boshqa @x: salom"},
	}
	env.reg = mustRegistry(t, NotifyOwnerTool(NotifyOptions{Quota: env.notices, Telegram: env.chats, Thread: thread, Owners: []int64{ownerA}, Location: tashkent, Now: func() time.Time { return rulesNow }}))
	caller := Caller{UserID: userID, ChatID: groupA, Name: umar, Human: true, UpdateID: 100, MessageID: 935, Words: "Hal qilmayaptida",
		Target: &Target{MessageID: 934, UserID: 777, Name: "Maria", IsBot: true, Text: "@pronium shu yerda-ku, boxlaringizni hal qilib beradilar."}}
	if got := env.notify(WithTurn(context.Background(), caller, &Sink{}), `{"goal":"yozmoqchi","reason":"nohaqlik bo'lgan"}`); !got.OK {
		t.Fatalf("notify = %+v", got)
	}
	text := env.chats.sent[0].Text
	want := "💬 **Dialog:**\n\n" +
		"👤 **Umarxon @u:** Siz meni 30 ta boximni hali bermadingiz\n\n" +
		"👤 **Azizbek @pronium [owner]:** dinay quyib ber bu bolaga\n\n" +
		"🤖 **Maria:** Umarxon, mana, sizga Dinay. 30 ta boxning alami bosilar.\n\n" +
		"👤 **Umarxon @u:** Dinay kerakmas, menga boxlarim kerak\n\n" +
		"🤖 **Maria:** @pronium shu yerda-ku, boxlaringizni hal qilib beradilar.\n\n" +
		"👉 **Umarxon @u:** Hal qilmayaptida"
	if !strings.Contains(text, want) || strings.Contains(text, "salom") {
		t.Errorf("message = %q\nwant it to hold %q", text, want)
	}
}

// With no thread kept, or a reply to nothing the bot stored, the notice is
// as before.
func TestNotifyOwnerWithoutAThreadIsAsBefore(t *testing.T) {
	caller := Caller{ChatID: groupA, Target: &Target{MessageID: 5, Name: "Maria", IsBot: true}}
	if got := threadBefore(context.Background(), NotifyOptions{}, caller); got != nil {
		t.Errorf("no thread = %q", got)
	}
	if got := threadBefore(context.Background(), NotifyOptions{Thread: fakeThread{{MessageID: 9, Bot: true, Content: "x"}}}, caller); got != nil {
		t.Errorf("unknown target = %q", got)
	}
}

// A member whose name was not kept, as a bare call of the bot's name is
// stored, is "A'zo" in the talk, never an empty name before a colon
// (2026-12-15: "• : Maria").
func TestNoticeNamesAMemberWithoutAName(t *testing.T) {
	if got := chatLine(memberMark, "", "Maria"); got != "👤 **A'zo:** Maria" {
		t.Errorf("line = %q", got)
	}
}

// The notice opens with what the asker wants and why, in the model's few
// words on one line each, then the talk under "Dialog".
func TestNoticeOpensWithGoalAndReason(t *testing.T) {
	env := newNotifyEnv(t)
	caller := Caller{UserID: userID, ChatID: groupA, Name: "Zafar @z", Human: true, UpdateID: 100, MessageID: 50, Words: "Topib bergin",
		Target: &Target{MessageID: 49, UserID: 777, Name: "Maria", IsBot: true, Text: "xz, aka"}}
	if got := env.notify(WithTurn(context.Background(), caller, &Sink{}), `{"goal": "sizni\ntopib berishni so'rayapti", "reason": "yutug'i\nberilmagan"}`); !got.OK {
		t.Fatalf("notify = %+v", got)
	}
	text := env.chats.sent[0].Text
	want := "🎯 **Maqsad:** sizni topib berishni so'rayapti\n❓ **Sabab:** yutug'i berilmagan\n\n💬 **Dialog:**\n\n🤖 **Maria:** xz, aka\n\n👉 **Zafar @z:** Topib bergin"
	if !strings.Contains(text, want) {
		t.Errorf("message = %q\nwant it to hold %q", text, want)
	}
}

// Bold or code marks in what a member or the bot wrote are taken off, so
// that nothing in the talk restyles the notice.
func TestNoticeLinesKeepTheirOwnMarksOff(t *testing.T) {
	if got := chatLine(botMark, "Maria", "🧠 **Bek**, `+10`"); got != "🤖 **Maria:** 🧠 Bek, +10" {
		t.Errorf("line = %q", got)
	}
}

// An owner is not called without a reason, as they asked on 2027-01-01,
// nor for one the model made up for a bare @username, and the day's message
// is not spent.
func TestNotifyOwnerNeedsAReason(t *testing.T) {
	bot := &Target{MessageID: 49, UserID: 777, Name: "Maria", IsBot: true, Text: "Chat reytingi"}
	member := &Target{MessageID: 49, UserID: 5, Name: "Ali", Text: "Kartam yo'qoldi"}
	for _, tt := range []struct {
		words, args string
		target      *Target
		sent        int
	}{
		{"@pronium", `{"goal":"sizni chaqiryapti"}`, bot, 0},
		{"@pronium", `{"goal":"sizni chaqiryapti","reason":"reyting haqida gaplashmoqchi"}`, bot, 0},
		{"@pronium!", `{"goal":"sizni chaqiryapti","reason":"gaplashmoqchi"}`, nil, 0},
		{"egani chaqir", `{"goal":"sizni chaqiryapti","reason":"sizni chaqiryapti"}`, bot, 0},
		{"egani chaqir", `{"goal":"gaplashmoqchi","reason":"sizni chaqirmoqda"}`, bot, 0},
		{"egani chaqir", `{"goal":"sizni chaqiryapti","reason":"Sabab aytilmadi"}`, bot, 0},
		{"позови хозяина", `{"goal":"зовёт вас","reason":"причина не указана"}`, bot, 0},
		{"egangga ayt kartam yo'qoldi", `{"goal":"yordam so'rayapti","reason":"kartasi yo'qolgan"}`, bot, 1},
		{"egani chaqir, firibgar bor", `{"goal":"sizni chaqiryapti","reason":"guruhda firibgar odamlarni chaqiryapti"}`, bot, 1},
		{"egangga ayt hujum tugmasi ishlamayapti", `{"goal":"hujum tugmasi ishlamayapti","reason":"hujum tugmasi ishlamayapti"}`, bot, 1},
		{"@pronium", `{"goal":"sizni chaqiryapti","reason":"Alining kartasi yo'qolgan"}`, member, 1},
	} {
		env := newNotifyEnv(t)
		ctx := WithTurn(context.Background(), Caller{UserID: userID, ChatID: groupA, Name: "Zafar", Human: true, MessageID: 50, Words: tt.words, Target: tt.target}, &Sink{})
		got := env.notify(ctx, strings.Replace(tt.args, "{", `{"owner":"pronium",`, 1))
		if len(env.chats.sent) != tt.sent || got.OK != (tt.sent > 0) || tt.sent == 0 && len(env.notices.taken) != 0 {
			t.Errorf("%q %s: sent %d, ok %v, day taken %v; want %d sent", tt.words, tt.args, len(env.chats.sent), got.OK, env.notices.taken, tt.sent)
		}
	}
}
