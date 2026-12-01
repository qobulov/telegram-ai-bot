package storage

import (
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
)

func TestPickCardDrawsEveryAllowedCardAndOnlyThose(t *testing.T) {
	cards := []Card{{ID: 1, Rarity: 2}, {ID: 2, Rarity: 3}, {ID: 3, Rarity: 2}, {ID: 4, Rarity: 2}}
	seen := map[int64]int{}
	for range 3000 {
		c, err := pickCard(cards, func(c Card) bool { return c.Rarity == 2 && c.ID != 4 })
		if err != nil {
			t.Fatalf("pickCard: %v", err)
		}
		seen[c.ID]++
	}
	if len(seen) != 2 || seen[1] < 1200 || seen[3] < 1200 {
		t.Errorf("drawn %v, want cards 1 and 3 about evenly", seen)
	}
}

func TestPickCardWithNoneAllowedIsNoRows(t *testing.T) {
	_, err := pickCard([]Card{{ID: 1}}, func(Card) bool { return false })
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("err = %v, want pgx.ErrNoRows", err)
	}
}
