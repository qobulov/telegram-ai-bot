package storage

import (
	"context"
	"testing"
	"time"
)

// A group's paid weeks follow one another, a payment counts once, and a
// refunded week no longer counts.
func TestGroupAIPurchasesStackAndRefund(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	const chat = int64(-100500)
	week := GroupAIPurchase{ChargeID: "ch_1", ChatID: chat, UserID: alice, Name: "Ann", Stars: 500, Days: 7}

	if until, err := store.GroupAIUntil(ctx, chat); err != nil || !until.IsZero() {
		t.Fatalf("before any payment: %v, %v", until, err)
	}
	first, recorded, err := store.RecordGroupAIPurchase(ctx, week)
	if err != nil || !recorded || !within(first, time.Now().AddDate(0, 0, 7)) {
		t.Fatalf("first week: %v, %v, %v", first, recorded, err)
	}
	if again, recorded, err := store.RecordGroupAIPurchase(ctx, week); err != nil || recorded || !again.Equal(first) {
		t.Fatalf("the same payment again: %v, %v, %v", again, recorded, err)
	}
	week.ChargeID = "ch_2"
	second, _, err := store.RecordGroupAIPurchase(ctx, week)
	if err != nil || !second.Equal(first.AddDate(0, 0, 7)) {
		t.Fatalf("second week = %v, %v; want after the first, %v", second, err, first.AddDate(0, 0, 7))
	}
	if until, _ := store.GroupAIUntil(ctx, -100501); !until.IsZero() {
		t.Errorf("another group has AI until %v", until)
	}

	if refunded, err := store.MarkGroupAIRefunded(ctx, "ch_2"); err != nil || !refunded {
		t.Fatalf("refund: %v, %v", refunded, err)
	}
	if refunded, _ := store.MarkGroupAIRefunded(ctx, "ch_2"); refunded {
		t.Error("refunded twice")
	}
	if until, _ := store.GroupAIUntil(ctx, chat); !until.Equal(first) {
		t.Errorf("after the refund until = %v, want %v", until, first)
	}
	// A refund of the week that lasts now leaves no AI, though a later one
	// was paid: there is a gap until it starts.
	week.ChargeID = "ch_3"
	store.RecordGroupAIPurchase(ctx, week)
	store.MarkGroupAIRefunded(ctx, "ch_1")
	if until, _ := store.GroupAIUntil(ctx, chat); !until.IsZero() {
		t.Errorf("with the running week refunded until = %v, want none", until)
	}
}

// within reports times a few seconds apart: the database's clock and ours.
func within(got, want time.Time) bool {
	return got.Sub(want).Abs() < time.Minute
}
