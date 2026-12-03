package showcase

import (
	"context"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"telegram-ai-bot/internal/storage"
	"telegram-ai-bot/internal/telegram"
)

type fakeStore struct {
	mu   sync.Mutex
	kept map[int64]storage.Showcase
}

func (f *fakeStore) ShowcaseMembers(context.Context, int64, int) ([]storage.ShowcaseMember, error) {
	return nil, nil
}

func (f *fakeStore) KeepShowcase(_ context.Context, userID int64, sc storage.Showcase) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.kept[userID] = sc
	return nil
}

// fakeReader shows a birthday and gifts for 1000 alone.
type fakeReader struct{}

func (fakeReader) GetChat(_ context.Context, id int64) (telegram.Chat, error) {
	chat := telegram.Chat{ID: id}
	if id == 1000 {
		chat.Birthdate = &telegram.Birthdate{Day: 25, Month: 7, Year: 1999}
	}
	return chat, nil
}

func (fakeReader) UserGifts(_ context.Context, id int64, _ string) (telegram.OwnedGifts, error) {
	if id != 1000 {
		return telegram.OwnedGifts{}, nil
	}
	return telegram.OwnedGifts{TotalCount: 3, Gifts: []telegram.OwnedGift{
		{Type: "regular", Gift: telegram.GiftFields{StarCount: 50}},
		{Type: "regular", Gift: telegram.GiftFields{StarCount: 100}},
		{Type: "unique", Gift: telegram.GiftFields{BaseName: "Plush Pepe", Number: 812, Model: &telegram.UniqueGiftPart{RarityPerMille: 5}}},
	}}, nil
}

// Profiles not read within a day are read, kept and filled in; one read
// today is not asked again.
func TestRefresh(t *testing.T) {
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	store := &fakeStore{kept: map[int64]storage.Showcase{}}
	members := []storage.ShowcaseMember{{UserID: 1000, Name: "Aziz"}, {UserID: 2000, Name: "Bek", CheckedAt: now.Add(-time.Hour)}}
	left := Refresher{Store: store, Reader: fakeReader{}, Now: func() time.Time { return now },
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}.Refresh(context.Background(), members)
	want := storage.Gifts{Count: 3, Unique: 1, Stars: 150, Rarest: "Plush Pepe #812", RarestPerMille: 5}
	if left != 0 || members[0].Gifts != want || members[0].Birthdate.Day != 25 || store.kept[1000].Gifts != want {
		t.Errorf("left %d, members %+v, kept %+v", left, members, store.kept)
	}
	if _, asked := store.kept[2000]; asked {
		t.Error("a profile read today was asked again")
	}
}

// SignOf puts the edges of the signs right.
func TestSignOf(t *testing.T) {
	for _, c := range []struct{ day, month, want int }{
		{1, 1, 0}, {19, 1, 0}, {20, 1, 1}, {20, 3, 2}, {21, 3, 3}, {23, 7, 7}, {21, 12, 11}, {22, 12, 0}, {31, 12, 0},
	} {
		if got := SignOf(storage.Birthdate{Day: c.day, Month: c.month}); got != c.want {
			t.Errorf("%d.%d = %d, want %d", c.day, c.month, got, c.want)
		}
	}
}

// Elders are the oldest accounts first; collectors those with unique gifts
// first.
func TestOrders(t *testing.T) {
	members := []storage.ShowcaseMember{
		{UserID: 7000000000, Name: "Yangi", Gifts: storage.Gifts{Count: 9}},
		{UserID: 1000, Name: "Aziz", Gifts: storage.Gifts{Count: 2, Unique: 1, RarestPerMille: 9}},
		{UserID: 300000000, Name: "Bek"},
	}
	elders := Elders(members)
	if len(elders) != 3 || elders[0].Member.Name != "Aziz" || elders[2].Member.Name != "Yangi" {
		t.Errorf("elders = %+v", elders)
	}
	collectors := Collectors(members)
	if len(collectors) != 2 || collectors[0].Name != "Aziz" {
		t.Errorf("collectors = %+v", collectors)
	}
	if rarest, ok := Rarest(collectors); !ok || rarest.Name != "Aziz" {
		t.Errorf("rarest = %+v", rarest)
	}
}
