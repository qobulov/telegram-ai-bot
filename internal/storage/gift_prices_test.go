package storage

import (
	"context"
	"testing"
)

// A gift's price is kept as Telegram tells it; an upgrade price it did not
// tell later stays, and a gift never seen has none.
func TestGiftPrices(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	if err := store.KeepGiftPrices(ctx, []GiftPrice{{GiftID: "pepe", Stars: 500, Upgrade: 2500}, {GiftID: "rose", Stars: 25}}); err != nil {
		t.Fatal(err)
	}
	if err := store.KeepGiftPrices(ctx, []GiftPrice{{GiftID: "pepe", Stars: 500}, {GiftID: "", Stars: 9}}); err != nil {
		t.Fatal(err)
	}
	prices, err := store.GiftPrices(ctx, []string{"pepe", "rose", "unknown"})
	if err != nil {
		t.Fatal(err)
	}
	if p := prices["pepe"]; p.Worth() != 3000 {
		t.Errorf("pepe = %+v", p)
	}
	if p := prices["rose"]; p.Worth() != 25 {
		t.Errorf("rose = %+v", p)
	}
	if _, ok := prices["unknown"]; ok || len(prices) != 2 {
		t.Errorf("prices = %+v", prices)
	}
}
