package storage

import (
	"context"
	"strings"
	"testing"
	"time"
)

// The week's luckiest is named only in the group the member wrote the most
// in, and of two Mythics the one the fewest own wins, not the most loved:
// on 2026-11-30 Satoru Gojou was most groups' Omadli, one member's in two.
func TestWeekLuckyIsOnePerMemberAndTheRarestOwned(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	since := time.Date(2026, 11, 23, 0, 0, 0, 0, time.UTC)
	until := since.AddDate(0, 0, 7)
	in := since.Add(24 * time.Hour)
	for _, q := range []string{
		`INSERT INTO card_catalog (id, name, anime, favourites, rarity, attack, health, value) VALUES
			(9000001, 'Loved', 'A', 99999, 4, 1, 1, 1),
			(9000002, 'Rare', 'B', 10, 4, 1, 1, 1)`,
		// Ann (1) writes 3 times in -100 and once in -200; Bob (2) only in -200;
		// Cid (3) only in -300.
		`INSERT INTO group_messages (chat_id, message_id, author_id, author_name, text, created_at) VALUES
			(-100, 1, 1, 'Ann', 'a', $1), (-100, 2, 1, 'Ann', 'b', $1), (-100, 3, 1, 'Ann', 'c', $1),
			(-200, 4, 1, 'Ann', 'd', $1), (-200, 5, 2, 'Bob', 'e', $1),
			(-300, 6, 3, 'Cid', 'f', $1), (-300, 7, 4, 'Dan', 'g', $1)`,
		// Loved is owned by many, Rare by Dan alone.
		`INSERT INTO card_owned (user_id, card_id, first_at) VALUES
			(1, 9000001, $1), (2, 9000001, $1), (3, 9000001, $1), (5, 9000001, $1), (4, 9000002, $1)`,
	} {
		var args []any
		if strings.Contains(q, "$1") {
			args = []any{in}
		}
		if _, err := store.pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	for chat, want := range map[int64]int64{-100: 1, -200: 2, -300: 4} {
		w, err := store.WeekAwards(ctx, chat, since, until, time.UTC)
		if err != nil {
			t.Fatal(err)
		}
		if w.Lucky.UserID != want {
			t.Errorf("group %d: lucky = %d (%s), want %d", chat, w.Lucky.UserID, w.Lucky.Card, want)
		}
	}
}
