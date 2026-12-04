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
	mu     sync.Mutex
	kept   map[int64]storage.Showcase
	prices map[string]storage.GiftPrice
}

func (f *fakeStore) KeepGiftPrices(_ context.Context, prices []storage.GiftPrice) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, p := range prices {
		if p.GiftID != "" {
			f.prices[p.GiftID] = p
		}
	}
	return nil
}

func (f *fakeStore) GiftPrices(_ context.Context, ids []string) (map[string]storage.GiftPrice, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	found := map[string]storage.GiftPrice{}
	for _, id := range ids {
		if p, ok := f.prices[id]; ok {
			found[id] = p
		}
	}
	return found, nil
}

func (f *fakeStore) ShowcaseEveryone(context.Context, int) ([]storage.ShowcaseMember, error) {
	return nil, nil
}

func (f *fakeStore) KeepShowcase(_ context.Context, userID int64, sc storage.Showcase) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.kept[userID] = sc
	return nil
}

// fakeReader shows a birthday and gifts for 1000 alone, and has Plush Pepe
// on sale for 500 Stars and 2 000 more to upgrade.
type fakeReader struct{}

func (fakeReader) GetAvailableGifts(context.Context) ([]telegram.Gift, error) {
	return []telegram.Gift{{ID: "pepe", StarCount: 500, UpgradeStarCount: 2000}}, nil
}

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
	return telegram.OwnedGifts{TotalCount: 4, Gifts: []telegram.OwnedGift{
		{Type: "regular", Gift: telegram.GiftFields{ID: "rose", StarCount: 50}},
		{Type: "regular", Gift: telegram.GiftFields{ID: "cake", StarCount: 100}},
		{Type: "unique", Gift: telegram.GiftFields{GiftID: "pepe", BaseName: "Plush Pepe", Number: 812, Model: &telegram.UniqueGiftPart{RarityPerMille: 5}}},
		{Type: "unique", Gift: telegram.GiftFields{GiftID: "gone", BaseName: "Old Gift", Number: 3}},
	}}, nil
}

// Profiles not read within a day are read, kept and filled in; one read
// today is not asked again. Gifts are worth their prices, a unique one what
// its gift and upgrade cost when those are known (Pepe, on sale), nothing
// when not (Old Gift); the regular ones' prices are kept.
func TestRefresh(t *testing.T) {
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	store := &fakeStore{kept: map[int64]storage.Showcase{}, prices: map[string]storage.GiftPrice{}}
	members := []storage.ShowcaseMember{{UserID: 1000, Name: "Aziz"}, {UserID: 2000, Name: "Bek", CheckedAt: now.Add(-time.Hour)}}
	refresher := Refresher{Store: store, Reader: fakeReader{}, Now: func() time.Time { return now },
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
	refresher.keepSalePrices(context.Background())
	left := refresher.Refresh(context.Background(), members)
	want := storage.Gifts{Count: 4, Unique: 2, Stars: 50 + 100 + 2500, Rarest: "Plush Pepe #812", RarestPerMille: 5}
	if left != 0 || members[0].Gifts != want || members[0].Birthdate.Day != 25 || store.kept[1000].Gifts != want {
		t.Errorf("left %d, members %+v, kept %+v", left, members, store.kept)
	}
	if _, asked := store.kept[2000]; asked {
		t.Error("a profile read today was asked again")
	}
	if store.prices["rose"].Stars != 50 || store.prices["cake"].Stars != 100 {
		t.Errorf("kept prices = %+v", store.prices)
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

// Elders are the oldest accounts first; collectors those whose gifts are
// worth most first, however many are unique.
func TestOrders(t *testing.T) {
	members := []storage.ShowcaseMember{
		{UserID: 7000000000, Name: "Yangi", Gifts: storage.Gifts{Count: 48, Stars: 1490}},
		{UserID: 1000, Name: "Aziz", Gifts: storage.Gifts{Count: 2, Unique: 1, Stars: 3000, RarestPerMille: 9}},
		{UserID: 5000, Name: "Vali", Gifts: storage.Gifts{Count: 2, Unique: 2}},
		{UserID: 300000000, Name: "Bek"},
	}
	elders := Elders(members)
	if len(elders) != 4 || elders[0].Member.Name != "Aziz" || elders[3].Member.Name != "Yangi" {
		t.Errorf("elders = %+v", elders)
	}
	collectors := Collectors(members)
	if len(collectors) != 3 || collectors[0].Name != "Aziz" || collectors[1].Name != "Yangi" || collectors[2].Name != "Vali" {
		t.Errorf("collectors = %+v", collectors)
	}
	if rarest, ok := Rarest(collectors); !ok || rarest.Name != "Aziz" {
		t.Errorf("rarest = %+v", rarest)
	}
}
