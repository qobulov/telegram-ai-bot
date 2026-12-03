package service

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"telegram-ai-bot/internal/storage"
	"telegram-ai-bot/internal/telegram"
)

// fakeShowcase keeps a group's members and what their profiles showed.
type fakeShowcase struct {
	mu      sync.Mutex
	members []storage.ShowcaseMember
	kept    map[int64]storage.Showcase
}

func (f *fakeShowcase) ShowcaseMembers(context.Context, int64, int) ([]storage.ShowcaseMember, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]storage.ShowcaseMember(nil), f.members...), nil
}

func (f *fakeShowcase) KeepShowcase(_ context.Context, userID int64, sc storage.Showcase) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.kept[userID] = sc
	return nil
}

// fakeProfiles shows a birthday and gifts for 1000 alone.
type fakeProfiles struct{}

func (fakeProfiles) GetChat(_ context.Context, id int64) (telegram.Chat, error) {
	chat := telegram.Chat{ID: id}
	if id == 1000 {
		chat.Birthdate = &telegram.Birthdate{Day: 25, Month: 7, Year: 1999}
	}
	return chat, nil
}

func (fakeProfiles) UserGifts(_ context.Context, id int64, _ string) (telegram.OwnedGifts, error) {
	if id != 1000 {
		return telegram.OwnedGifts{}, nil
	}
	return telegram.OwnedGifts{TotalCount: 3, Gifts: []telegram.OwnedGift{
		{Type: "regular", Gift: regularGift(50)}, {Type: "regular", Gift: regularGift(100)},
		{Type: "unique", Gift: uniqueGift("Plush Pepe", 812, 5)},
	}}, nil
}

func showcaseFixture(t *testing.T) (*fixture, *fakeShowcase) {
	t.Helper()
	f := newFixture()
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, f.opts.Location)
	f.opts.Now = func() time.Time { return now }
	book := &fakeShowcase{kept: map[int64]storage.Showcase{}, members: []storage.ShowcaseMember{
		{UserID: 1000, Name: "Aziz"},
		{UserID: 7000000000, Name: "Yangi"},
		{UserID: 300000000, Name: "Bek", Birthdate: storage.Birthdate{Day: 5, Month: 12}, CheckedAt: now},
	}}
	f.opts.Showcase, f.opts.ProfileReader = book, fakeProfiles{}
	return f, book
}

func askGroup(f *fixture, text string) string {
	asked := groupMessage(text)
	asked.From = &telegram.User{ID: 300000000, FirstName: "Bek"}
	sent := f.run(inGroup(asked))
	if len(sent) == 0 {
		return ""
	}
	return sent[len(sent)-1].text
}

// /oqsoqollar lists the oldest accounts first, by the date guessed from
// their IDs.
func TestElders(t *testing.T) {
	f, _ := showcaseFixture(t)
	text := askGroup(f, "/oqsoqollar")
	aziz, bek, yangi := strings.Index(text, "Aziz"), strings.Index(text, "Bek"), strings.Index(text, "Yangi")
	if aziz < 0 || bek < aziz || yangi < bek || !strings.Contains(text, "2013-yil") {
		t.Errorf("elders = %q", text)
	}
}

// /burjlar asks Telegram about profiles not read lately, keeps what it
// says, and counts the public birthdays by sign and season, naming the
// next; no year is shown.
func TestSigns(t *testing.T) {
	f, book := showcaseFixture(t)
	text := askGroup(f, "/burjlar")
	for _, want := range []string{"2 kishi", "♌ Arslon — 1: Aziz", "♐ O'qotar — 1: Bek", "Bek — 5-dekabr (2 kundan keyin)"} {
		if !strings.Contains(text, want) {
			t.Errorf("signs lack %q: %q", want, text)
		}
	}
	if strings.Contains(text, "1999") {
		t.Errorf("a year is shown: %q", text)
	}
	if book.kept[1000].Birthdate.Day != 25 || book.kept[300000000] != (storage.Showcase{}) && book.kept[300000000].Birthdate.Known() {
		t.Errorf("kept = %+v", book.kept)
	}
	if _, asked := book.kept[300000000]; asked {
		t.Errorf("a profile read today was asked again")
	}
}

// /sovgalar ranks the members by the gifts on their profiles and names the
// rarest; in private it says it works in a group.
func TestGifts(t *testing.T) {
	f, _ := showcaseFixture(t)
	text := askGroup(f, "/sovgalar")
	for _, want := range []string{"1. Aziz — 3 sovg'a, 1 noyob, ~150 ⭐", "💎 Eng noyob: Aziz — Plush Pepe #812 (0.5%)"} {
		if !strings.Contains(text, want) {
			t.Errorf("gifts lack %q: %q", want, text)
		}
	}
	if sent := f.run(textFrom(5, "/sovgalar")); !strings.Contains(sent[len(sent)-1].text, "guruhda") {
		t.Errorf("in private = %+v", sent[len(sent)-1])
	}
}

// signOf puts the edges of the signs right.
func TestSignOf(t *testing.T) {
	for _, c := range []struct {
		day, month int
		want       string
	}{{1, 1, "♑"}, {19, 1, "♑"}, {20, 1, "♒"}, {20, 3, "♓"}, {21, 3, "♈"}, {23, 7, "♌"}, {21, 12, "♐"}, {22, 12, "♑"}, {31, 12, "♑"}} {
		if got := signs[signOf(storage.Birthdate{Day: c.day, Month: c.month})].emoji; got != c.want {
			t.Errorf("%d.%d = %s, want %s", c.day, c.month, got, c.want)
		}
	}
}

func regularGift(stars int) telegram.GiftFields { return telegram.GiftFields{StarCount: stars} }

func uniqueGift(name string, number, perMille int) telegram.GiftFields {
	return telegram.GiftFields{BaseName: name, Number: number, Model: &telegram.UniqueGiftPart{Name: "Model", RarityPerMille: perMille}}
}
