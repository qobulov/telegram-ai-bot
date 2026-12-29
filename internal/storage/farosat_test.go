package storage

import (
	"context"
	"testing"
	"time"
)

// A payment adds its grams to the buyer's farosat in its group once, counts
// in the ranking, and a refund takes them back once.
func TestFarosatPurchases(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	if _, err := store.TakeFarosat(ctx, -100, 2, "Vali", time.Now(), FarosatGains{Plain: 30, Elite: 25}); err != nil {
		t.Fatal(err)
	}
	buy := FarosatPurchase{ChargeID: "c1", ChatID: -100, UserID: 1, Name: "Ali", Stars: 50, Grams: 50}
	if grams, recorded, err := store.RecordFarosatPurchase(ctx, buy); err != nil || !recorded || grams != 50 {
		t.Fatalf("first record = %d %v %v", grams, recorded, err)
	}
	if _, recorded, err := store.RecordFarosatPurchase(ctx, buy); err != nil || recorded {
		t.Fatalf("second record = %v %v", recorded, err)
	}
	if grams, place, err := store.FarosatOf(ctx, -100, 1); err != nil || grams != 50 || place != 1 {
		t.Fatalf("Ali = %d, place %d, %v", grams, place, err)
	}
	if grams, place, err := store.FarosatOf(ctx, -100, 3); err != nil || grams != 0 || place != 3 {
		t.Fatalf("a member without farosat = %d, place %d, %v", grams, place, err)
	}
	if found, err := store.RefundFarosatPurchase(ctx, "c1"); err != nil || !found {
		t.Fatalf("refund = %v %v", found, err)
	}
	if found, _ := store.RefundFarosatPurchase(ctx, "c1"); found {
		t.Error("refunded twice")
	}
	if grams, _, _ := store.FarosatOf(ctx, -100, 1); grams != 0 {
		t.Errorf("after the refund = %d", grams)
	}
}

// A galaxy bought is kept once and open until its payment is refunded.
func TestFarosatGalaxies(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	buy := FarosatGalaxyPurchase{ChargeID: "g1", ChatID: -100, UserID: 1, Galaxy: 12, Stars: 50}
	if recorded, err := store.RecordFarosatGalaxy(ctx, buy); err != nil || !recorded {
		t.Fatalf("record = %v %v", recorded, err)
	}
	if recorded, _ := store.RecordFarosatGalaxy(ctx, buy); recorded {
		t.Error("recorded twice")
	}
	if ids, err := store.FarosatGalaxies(ctx, -100, 1); err != nil || len(ids) != 1 || ids[0] != 12 {
		t.Fatalf("galaxies = %v %v", ids, err)
	}
	if ids, _ := store.FarosatGalaxies(ctx, -200, 1); len(ids) != 0 {
		t.Errorf("another group's = %v", ids)
	}
	if found, err := store.RefundFarosatGalaxy(ctx, "g1"); err != nil || !found {
		t.Fatalf("refund = %v %v", found, err)
	}
	if ids, _ := store.FarosatGalaxies(ctx, -100, 1); len(ids) != 0 {
		t.Errorf("after the refund = %v", ids)
	}
}

// /elita takes 300 grams once a member has them and makes them one of the
// elite, whose day's take is the elite's gain from then on.
func TestFarosatElite(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	day := time.Date(2026, 11, 27, 0, 0, 0, 0, time.UTC)
	if take, err := store.TakeFarosat(ctx, -100, 1, "Ali", day, FarosatGains{Plain: 7, Elite: 25}); err != nil || take.Grams != 7 || take.Gain != 7 || take.Elite || !take.Taken {
		t.Fatalf("a plain take = %+v %v", take, err)
	}
	if grams, elite, became, err := store.JoinFarosatElite(ctx, -100, 1, 300); err != nil || became || elite || grams != 7 {
		t.Fatalf("short of 300 = %d %v %v %v", grams, elite, became, err)
	}
	if grams, elite, became, err := store.JoinFarosatElite(ctx, -100, 9, 300); err != nil || became || elite || grams != 0 {
		t.Fatalf("a member without farosat = %d %v %v %v", grams, elite, became, err)
	}
	if _, _, err := store.RecordFarosatPurchase(ctx, FarosatPurchase{ChargeID: "c", ChatID: -100, UserID: 1, Stars: 300, Grams: 300}); err != nil {
		t.Fatal(err)
	}
	if grams, elite, became, err := store.JoinFarosatElite(ctx, -100, 1, 300); err != nil || !became || !elite || grams != 7 {
		t.Fatalf("joined = %d %v %v %v", grams, elite, became, err)
	}
	if _, elite, became, _ := store.JoinFarosatElite(ctx, -100, 1, 300); became || !elite {
		t.Errorf("joined twice: %v %v", became, elite)
	}
	for id, want := range map[int64]bool{1: true, 9: false} {
		if elite, err := store.InFarosatElite(ctx, -100, id); err != nil || elite != want {
			t.Errorf("member %d in the elite = %v %v, want %v", id, elite, err, want)
		}
	}
	take, err := store.TakeFarosat(ctx, -100, 1, "Ali", day.AddDate(0, 0, 1), FarosatGains{Plain: 7, Elite: 25})
	if err != nil || take.Gain != 25 || take.Grams != 32 || !take.Elite {
		t.Fatalf("an elite take = %+v %v", take, err)
	}
	if top, err := store.FarosatTop(ctx, -100, 10); err != nil || len(top) != 1 || !top[0].Elite {
		t.Errorf("top = %+v %v", top, err)
	}
	for id, grams := range map[int64]int{2: 9, 3: -4} {
		if _, err := store.TakeFarosat(ctx, -100, id, "Vali", day, FarosatGains{Plain: grams, Elite: 25}); err != nil {
			t.Fatal(err)
		}
	}
	if least, err := store.FarosatLowest(ctx, -100, 10); err != nil || len(least) != 2 || least[0].UserID != 3 || least[1].UserID != 2 {
		t.Errorf("least = %+v %v, want members 3 and 2 without the elite", least, err)
	}
}

// An award is claimed once; a lower one after a higher is not, and a
// member without farosat claims none.
func TestClaimFarosatAward(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	if _, err := store.TakeFarosat(ctx, -100, 1, "Ali", time.Now(), FarosatGains{Plain: 5, Elite: 25}); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		grams int
		want  bool
	}{{100, true}, {100, false}, {1000, true}, {100, false}, {10000, true}} {
		if claimed, err := store.ClaimFarosatAward(ctx, -100, 1, c.grams); err != nil || claimed != c.want {
			t.Errorf("claim %d = %v %v, want %v", c.grams, claimed, err, c.want)
		}
	}
	if claimed, err := store.ClaimFarosatAward(ctx, -100, 2, 100); err != nil || claimed {
		t.Errorf("a member without farosat claimed = %v %v", claimed, err)
	}
}
