package storage

import (
	"context"
	"fmt"
	"testing"
)

func TestCardPollVotesOnceAPlayer(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	for _, v := range []struct {
		user   int64
		choice int
	}{{1, 0}, {2, 0}, {1, 2}, {3, 1}} {
		if err := store.VoteCardPoll(ctx, "p", v.user, v.choice); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.VoteCardPoll(ctx, "other", 1, 0); err != nil {
		t.Fatal(err)
	}
	counts, mine, err := store.CardPollTally(ctx, "p", 1, 3)
	if err != nil || fmt.Sprint(counts) != "[1 1 1]" || mine != 2 {
		t.Fatalf("tally = %v, mine %d, %v", counts, mine, err)
	}
	if _, mine, _ := store.CardPollTally(ctx, "p", 9, 3); mine != -1 {
		t.Fatalf("a player who did not vote has choice %d", mine)
	}
}
