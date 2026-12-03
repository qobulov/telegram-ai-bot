package storage

import (
	"context"
	"testing"
)

func TestCardPlayerIPs(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	tashkent := PlayerIP{IP: "213.230.64.1", Located: true, City: "Tashkent", Region: "Tashkent", Country: "Uzbekistan", CountryCode: "UZ", Continent: "Asia", Latitude: 41.26, Longitude: 69.21, ASN: 8193, ISP: "Uzbektelekom"}
	for _, p := range []PlayerIP{{IP: "213.230.64.1"}, tashkent, {IP: "213.230.64.1"}, {IP: "8.8.8.8"}} {
		if err := store.SeeCardPlayerIP(ctx, 1, p); err != nil {
			t.Fatal(err)
		}
	}
	got, err := store.CardPlayerIPs(ctx, 1)
	if err != nil || len(got) != 2 {
		t.Fatalf("addresses = %+v, %v", got, err)
	}
	if got[0].IP != "8.8.8.8" || got[0].Located {
		t.Errorf("latest = %+v", got[0])
	}
	// An address seen again unlocated keeps where it was found before.
	if p := got[1]; !p.Located || p.City != "Tashkent" || p.ASN != 8193 || p.Latitude != 41.26 || p.FirstSeen.After(p.LastSeen) {
		t.Errorf("Tashkent = %+v", p)
	}
	if other, _ := store.CardPlayerIPs(ctx, 2); len(other) != 0 {
		t.Errorf("another player's addresses = %+v", other)
	}
}
