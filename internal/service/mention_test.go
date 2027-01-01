package service

import (
	"context"
	"testing"

	"telegram-ai-bot/internal/storage"
	"telegram-ai-bot/internal/telegram"
)

// Tags are counted once each, by @username or by ID, and written as plain
// names when taken out; an e-mail address is no tag.
func TestMemberTags(t *testing.T) {
	text := "Kelinglar: @alisher, @Bekzod @alisher [Said](tg://user?id=7) va [Olim](tg://user?id=8)! mail: a@bob.uz"
	if n := memberTags(text); n != 4 {
		t.Errorf("tags = %d, want 4", n)
	}
	if got, want := untagged(text), "Kelinglar: alisher, Bekzod alisher Said va Olim! mail: a@bob.uz"; got != want {
		t.Errorf("untagged = %q, want %q", got, want)
	}
	if n := memberTags("@alisher bilan @bekzod"); n != 2 {
		t.Errorf("two tags = %d", n)
	}
}

func TestAsksToCall(t *testing.T) {
	for text, want := range map[string]bool{
		"Iltimos opa unbrokeb akani chaqirib bering": true,
		"Чакир":                           true,
		"Ginni Atmetka qvor":              true,
		"позови":                          true,
		"@bek ni teg qil":                 true,
		"Vegetani uyg'ot":                 true,
		"meni Ustoz deb chaqir":           false,
		"Shade Bobo yobir bobo db chaqir": false,
		"kecha kim yutdi":                 false,
	} {
		if got := asksToCall(text); got != want {
			t.Errorf("asksToCall(%q) = %v, want %v", text, got, want)
		}
	}
}

// As the owners asked on 2026-12-29, the bot calls no member for another:
// they can write the @username themselves.
func TestMembersAreNotCalledForOthers(t *testing.T) {
	const summons = "@Unbrokeb, oka, guruhda chaqirishvotti sizni."
	member, owner := &telegram.User{ID: 8001, FirstName: "Kuzee"}, &telegram.User{ID: 9001, FirstName: "Aziz", Username: "pronium"}
	for name, c := range map[string]struct {
		from               *telegram.User
		asked, model, want string
	}{
		"a summons":          {member, "unbrokeb akani chaqirib bering", summons, textCallThemYourself.uz},
		"told to do it":      {member, "unbrokeb akani chaqirib bering", "@Unbrokeb deb o'zingiz yozing", "Unbrokeb deb o'zingiz yozing"},
		"an owner's order":   {owner, "unbrokeb akani chaqir", summons, summons},
		"one of the owners":  {member, "egangni chaqir", "@pronium, sizni so'rashyapti", "@pronium, sizni so'rashyapti"},
		"no call asked for":  {member, "eng faol kim", "@Unbrokeb eng faol", "@Unbrokeb eng faol"},
		"everyone, a member": {member, "hammani chaqir", "@alisher @bekzod kelinglar", "alisher bekzod kelinglar"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture()
			f.opts.OwnerUsernames, f.opts.OwnerIDs = []string{"pronium"}, map[int64]bool{9001: true}
			in := incoming{msg: &telegram.Message{From: c.from}, group: true, userID: c.from.ID, text: c.asked, scope: storage.Scope{ChatID: groupID}}
			if got := New(f.opts).withoutCalls(context.Background(), in, outcome{text: c.model}).text; got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}

	f := newFixture()
	in := incoming{msg: &telegram.Message{From: member}, group: true, userID: member.ID, text: "Alini chaqir", scope: storage.Scope{ChatID: groupID}}
	called := outcome{text: "Sizni chaqirishyapti", toReplied: true, toName: "Ali"}
	if got := New(f.opts).withoutCalls(context.Background(), in, called); got.toReplied || got.toName != "" || got.text != textCallThemYourself.uz {
		t.Errorf("a call as a reply to the member = %+v", got)
	}
	in.text = "Aliga ayt, tabriklayman"
	told := outcome{text: "Ali, sizni tabriklashyapti!", toReplied: true, toName: "Ali"}
	if got := New(f.opts).withoutCalls(context.Background(), in, told); got.text != told.text || !got.toReplied {
		t.Errorf("words for a member = %+v, want them passed on", got)
	}
}

// A regular member's answer tags no admin or moderator; one of the staff
// gets it as it is.
func TestStaffAreNotTaggedForMembers(t *testing.T) {
	const answer = "Adminlar: @bigboss, [Mod](tg://user?id=77), a'zolar: @Bekzod, [Said](tg://user?id=7)"
	f := newFixture()
	f.opts.AdminList = fakeAdminList{admins: []telegram.ChatMember{{Status: "creator", User: &telegram.User{ID: 1, Username: "BigBoss"}}}}
	f.opts.Ranks = &fakeRankBook{ranks: map[int64]int{77: 2}, overrides: map[string]int{}}
	service := New(f.opts)
	for asker, want := range map[int64]string{
		8001: "Adminlar: bigboss, Mod, a'zolar: @Bekzod, [Said](tg://user?id=7)",
		77:   answer,
	} {
		in := incoming{msg: &telegram.Message{From: &telegram.User{ID: asker}}, group: true, userID: asker, scope: storage.Scope{ChatID: groupID}}
		if got := service.withoutStaffTags(context.Background(), in, answer); got != want {
			t.Errorf("for %d: %q, want %q", asker, got, want)
		}
	}
}

// A member's answer tags no owner either, as the owner asked on 2027-01-01:
// "write @pronium yourself" called him all the same.
func TestOwnersAreNotTaggedForMembers(t *testing.T) {
	f := newFixture()
	f.opts.AdminList = fakeAdminList{admins: []telegram.ChatMember{{Status: "creator", User: &telegram.User{ID: 1, Username: "BigBoss"}}}}
	f.opts.OwnerUsernames = []string{"pronium"}
	service := New(f.opts)
	const answer = "O'zingiz @Pronium deb yozing"
	for asker, want := range map[int64]string{8001: "O'zingiz Pronium deb yozing", 1: answer} {
		in := incoming{msg: &telegram.Message{From: &telegram.User{ID: asker}}, group: true, userID: asker, scope: storage.Scope{ChatID: groupID}}
		if got := service.withoutStaffTags(context.Background(), in, answer); got != want {
			t.Errorf("for %d: %q, want %q", asker, got, want)
		}
	}
}
