package storage

import (
	"context"
	"errors"
	"sync"
	"testing"
)

// A letter's gifts are claimed once, even by claims made at the same time:
// boxes into the inventory, tokens and crystals into the wallet; a box is
// opened once per box held.
func TestCardMailAndBoxes(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	seedArena(t, store)
	setWallet(t, store, 1, 0, 5)

	id, err := store.SendCardMail(ctx, CardMail{UserID: 1, Note: "Tabriklaymiz!", Box: "box", Boxes: 2, Tokens: 3, Crystals: 100, SentBy: 9})
	if err != nil {
		t.Fatal(err)
	}
	if boxes, unclaimed, _ := store.CardInbox(ctx, 1); boxes != 0 || unclaimed != 1 {
		t.Fatalf("inbox = %d boxes, %d unclaimed", boxes, unclaimed)
	}
	if _, _, claimed, _ := store.ClaimCardMail(ctx, 2, "Bob", id); claimed {
		t.Fatal("another player claimed the letter")
	}

	var wg sync.WaitGroup
	results := make(chan bool, 4)
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _, claimed, err := store.ClaimCardMail(ctx, 1, "Ali", id)
			if err != nil {
				t.Error(err)
			}
			results <- claimed
		}()
	}
	wg.Wait()
	close(results)
	n := 0
	for claimed := range results {
		if claimed {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("the letter was claimed %d times", n)
	}
	mail, err := store.CardMailbox(ctx, 1, 10)
	if err != nil || len(mail) != 1 || mail[0].ClaimedAt == nil || mail[0].Note != "Tabriklaymiz!" {
		t.Fatalf("mailbox = %+v, %v", mail, err)
	}
	if boxes, _ := store.CardBoxes(ctx, 1); boxes["box"] != 2 {
		t.Fatalf("boxes = %v", boxes)
	}

	shards, left, err := store.OpenCardBox(ctx, 1, "Ali", "box", 2500)
	if err != nil || shards != 5+100+2500 || left != 1 {
		t.Fatalf("open = %d shards, %d left, %v", shards, left, err)
	}
	if _, left, err := store.OpenCardBox(ctx, 1, "Ali", "box", 1500); err != nil || left != 0 {
		t.Fatalf("second open = %d left, %v", left, err)
	}
	if _, _, err := store.OpenCardBox(ctx, 1, "Ali", "box", 1500); !errors.Is(err, ErrNoCardBox) {
		t.Fatalf("a third open = %v, want ErrNoCardBox", err)
	}
	if boxes, unclaimed, _ := store.CardInbox(ctx, 1); boxes != 0 || unclaimed != 0 {
		t.Fatalf("inbox after = %d boxes, %d unclaimed", boxes, unclaimed)
	}
}

// All waiting letters are claimed at once, and once even by claims made at
// the same time: not another player's, one claimed before or one dated later.
func TestClaimAllCardMail(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	seedArena(t, store)
	setWallet(t, store, 1, 0, 5)
	send := func(m CardMail) int64 {
		t.Helper()
		id, err := store.SendCardMail(ctx, m)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	before := send(CardMail{UserID: 1, Box: "box", Boxes: 1})
	if _, _, claimed, err := store.ClaimCardMail(ctx, 1, "Ali", before); err != nil || !claimed {
		t.Fatalf("claim one = %v, %v", claimed, err)
	}
	send(CardMail{UserID: 1, Box: "box", Boxes: 2, Tokens: 3})
	send(CardMail{UserID: 1, Box: "box", Boxes: 1, Crystals: 100})
	send(CardMail{UserID: 1, Tokens: 4})
	send(CardMail{UserID: 2, Tokens: 50})
	if _, err := store.pool.Exec(ctx, `
		INSERT INTO card_mail (user_id, note, tokens, created_at) VALUES (1, 'later', 70, now() + interval '1 hour')`); err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	results := make(chan int, 4)
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sum, after, letters, err := store.ClaimAllCardMail(ctx, 1, "Ali")
			if err != nil {
				t.Error(err)
			}
			if letters > 0 && (sum.Boxes != 3 || sum.Tokens != 7 || sum.Crystals != 100 || after.Tokens != 7 || after.Shards != 105) {
				t.Errorf("claimed %+v, wallet %+v", sum, after)
			}
			results <- letters
		}()
	}
	wg.Wait()
	close(results)
	total := 0
	for n := range results {
		total += n
	}
	if total != 3 {
		t.Fatalf("%d letters claimed, want 3", total)
	}
	if boxes, _ := store.CardBoxes(ctx, 1); boxes["box"] != 4 {
		t.Fatalf("boxes = %v, want 4", boxes)
	}
	if _, unclaimed, _ := store.CardInbox(ctx, 2); unclaimed != 1 {
		t.Fatalf("another player's letters waiting = %d, want 1", unclaimed)
	}
}

// All boxes held are opened at once, each drawn by itself, and once even by
// opens made at the same time; another player's stay.
func TestOpenAllCardBoxes(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	seedArena(t, store)
	setWallet(t, store, 1, 0, 5)
	if _, err := store.pool.Exec(ctx, `INSERT INTO card_boxes (user_id, box, count) VALUES (1, 'box', 5), (2, 'box', 2)`); err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	results := make(chan int, 4)
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			next := 0
			won, shards, err := store.OpenAllCardBoxes(ctx, 1, "Ali", "box", func() int { next += 100; return next })
			if err != nil && !errors.Is(err, ErrNoCardBox) {
				t.Error(err)
			}
			if err == nil && shards != 5+100+200+300+400+500 {
				t.Errorf("won %v, %d crystals after", won, shards)
			}
			results <- len(won)
		}()
	}
	wg.Wait()
	close(results)
	total := 0
	for n := range results {
		total += n
	}
	if total != 5 {
		t.Fatalf("%d boxes opened, want 5", total)
	}
	if boxes, _ := store.CardBoxes(ctx, 1); boxes["box"] != 0 {
		t.Fatalf("boxes left = %v", boxes)
	}
	if boxes, _ := store.CardBoxes(ctx, 2); boxes["box"] != 2 {
		t.Fatalf("another player's boxes = %v", boxes)
	}
}

// An event's gift is mailed to a player once, however often it is given.
func TestGiveEventGiftOnce(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	letter := CardMail{UserID: 1, Note: "Event sovg'asi", Box: "box", Boxes: 2}
	for i, want := range []bool{true, false} {
		given, err := store.GiveEventGift(ctx, "dragon-ball", letter)
		if err != nil || given != want {
			t.Fatalf("gift %d: given = %v, %v", i+1, given, err)
		}
	}
	if given, _ := store.GiveEventGift(ctx, "black-clover", letter); !given {
		t.Fatal("another event's gift was not mailed")
	}
	if given, _ := store.GiveEventGift(ctx, "dragon-ball", CardMail{UserID: 2, Box: "box", Boxes: 2}); !given {
		t.Fatal("another player's gift was not mailed")
	}
	if _, unclaimed, _ := store.CardInbox(ctx, 1); unclaimed != 2 {
		t.Fatalf("unclaimed letters = %d", unclaimed)
	}
}

// A letter dated later than now is not in the bag nor claimed until then, as
// migration 202 dates the Chained Soldier letters at the event's start.
func TestFutureLetterWaits(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	seedArena(t, store)
	var id int64
	if err := store.pool.QueryRow(ctx, `
		INSERT INTO card_mail (user_id, note, tokens, created_at) VALUES (1, 'later', 5, now() + interval '1 hour')
		RETURNING id`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if mail, err := store.CardMailbox(ctx, 1, 10); err != nil || len(mail) != 0 {
		t.Fatalf("mailbox = %v, %v; want the later letter unseen", mail, err)
	}
	if _, unclaimed, err := store.CardInbox(ctx, 1); err != nil || unclaimed != 0 {
		t.Fatalf("inbox counts %d unclaimed, %v; want 0", unclaimed, err)
	}
	if _, _, claimed, err := store.ClaimCardMail(ctx, 1, "Ali", id); err != nil || claimed {
		t.Fatalf("claimed = %v, %v; want the later letter unclaimable", claimed, err)
	}
	if _, err := store.pool.Exec(ctx, `UPDATE card_mail SET created_at = now() - interval '1 minute' WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if mail, err := store.CardMailbox(ctx, 1, 10); err != nil || len(mail) != 1 {
		t.Fatalf("mailbox = %v, %v; want the letter once its time came", mail, err)
	}
}
