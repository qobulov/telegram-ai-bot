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
	// The profile shows the latest address, and keeps the name to call them.
	if err := store.SetProfile(ctx, UserProfile{UserID: 1, CallName: "Aziz"}); err != nil {
		t.Fatal(err)
	}
	if err := store.SeeCardPlayerIP(ctx, 1, PlayerIP{IP: "213.230.64.1"}); err != nil {
		t.Fatal(err)
	}
	var ip, city, isp string
	var asn int64
	if err := store.pool.QueryRow(ctx, `SELECT last_ip, city, isp, asn FROM user_profiles WHERE user_id = 1`).Scan(&ip, &city, &isp, &asn); err != nil || ip != "213.230.64.1" || city != "Tashkent" || isp != "Uzbektelekom" || asn != 8193 {
		t.Errorf("profile = %s %s %s %d, %v", ip, city, isp, asn, err)
	}
	if p, _ := store.Profile(ctx, 1); p.CallName != "Aziz" {
		t.Errorf("the name to call them = %q", p.CallName)
	}
	// Forgetting the name keeps where they were.
	if err := store.ClearProfile(ctx, 1); err != nil {
		t.Fatal(err)
	}
	if p, _ := store.Profile(ctx, 1); !p.Empty() {
		t.Errorf("profile after clearing = %+v", p)
	}
	if err := store.pool.QueryRow(ctx, `SELECT last_ip FROM user_profiles WHERE user_id = 1`).Scan(&ip); err != nil || ip != "213.230.64.1" {
		t.Errorf("address after clearing = %q, %v", ip, err)
	}
	if other, _ := store.CardPlayerIPs(ctx, 2); len(other) != 0 {
		t.Errorf("another player's addresses = %+v", other)
	}
}
