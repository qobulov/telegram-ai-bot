package storage

import (
	"context"
	"sync"
	"testing"
	"time"
)

// Players who draw the same new card at once do not deadlock: each one's
// card_owned row holds its catalog row by the foreign key, which the lock
// taken to count the draw must allow.
func TestPacksOfTheSameCardAtOnce(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	for _, q := range []string{`DELETE FROM card_pictures`, `DELETE FROM card_catalog`} {
		if _, err := store.pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.SaveCardCatalog(ctx, []Card{{ID: 1, Name: "Gojo", Anime: "JJK", ImageURL: "https://img/1.png", Rarity: 4, Value: 5000}}); err != nil {
		t.Fatal(err)
	}
	roll := CardRoll(func(int, int) (int, bool) { return 4, false })
	const rounds, players = 20, 4
	for round := range rounds {
		var wg sync.WaitGroup
		for p := range players {
			user := int64(1000 + round*players + p)
			if _, _, err := store.RecordCrystalPurchase(ctx, CrystalPurchase{ChargeID: time.Now().String() + string(rune('a'+p)), UserID: user, Name: "p", Stars: 1, Crystals: 100}); err != nil {
				t.Fatal(err)
			}
			wg.Go(func() {
				if _, err := store.OpenCardPack(ctx, user, "p", 1, roll, 1, time.Now(), CardQuest{}); err != nil {
					t.Error(err)
				}
			})
		}
		wg.Wait()
		if t.Failed() {
			return
		}
	}
}
