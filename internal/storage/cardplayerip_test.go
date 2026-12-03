package storage

import (
	"context"
	"testing"
)

var tashkentIP = PlayerIP{IP: "213.230.64.1", Located: true, City: "Tashkent", Region: "Tashkent", Country: "Uzbekistan", CountryCode: "UZ", Continent: "Asia", Latitude: 41.26, Longitude: 69.21, ASN: 8193, ISP: "Uzbektelekom"}

func TestCardPlayerIPs(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	for _, p := range []PlayerIP{{IP: "213.230.64.1"}, tashkentIP, {IP: "213.230.64.1"}, {IP: "8.8.8.8"}} {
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
	if p := got[1]; !p.Located || p.City != "Tashkent" || p.Country != "Uzbekistan" || p.ASN != 8193 || p.ISP != "Uzbektelekom" || p.Latitude != 41.26 || p.FirstSeen.After(p.LastSeen) {
		t.Errorf("Tashkent = %+v", p)
	}
	if other, _ := store.CardPlayerIPs(ctx, 2); len(other) != 0 {
		t.Errorf("another user's addresses = %+v", other)
	}
}

// A country, a network and an address's place are each kept once, however
// many users come from them; user_locations gives each user's latest.
func TestUserIPsAreNormalized(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	other := tashkentIP
	other.IP = "84.54.64.1"
	for _, v := range []struct {
		user int64
		ip   PlayerIP
	}{{1, tashkentIP}, {2, tashkentIP}, {2, other}} {
		if err := store.SeeCardPlayerIP(ctx, v.user, v.ip); err != nil {
			t.Fatal(err)
		}
	}
	var countries, networks, places, users int
	if err := store.pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM countries), (SELECT count(*) FROM ip_networks),
		(SELECT count(*) FROM ip_locations), (SELECT count(*) FROM user_ips)`).Scan(&countries, &networks, &places, &users); err != nil {
		t.Fatal(err)
	}
	if countries != 1 || networks != 1 || places != 2 || users != 3 {
		t.Errorf("countries %d, networks %d, places %d, user addresses %d", countries, networks, places, users)
	}
	var ip, city, country, isp string
	if err := store.pool.QueryRow(ctx, `SELECT host(ip), city, country, isp FROM user_locations WHERE user_id = 2`).Scan(&ip, &city, &country, &isp); err != nil ||
		ip != "84.54.64.1" || city != "Tashkent" || country != "Uzbekistan" || isp != "Uzbektelekom" {
		t.Errorf("user 2's location = %s %s %s %s, %v", ip, city, country, isp, err)
	}
}

// last_seen moves at most once an hour, and an address's place is looked up
// again only when a month old.
func TestUserIPWritesAreThrottled(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	if err := store.SeeCardPlayerIP(ctx, 1, tashkentIP); err != nil {
		t.Fatal(err)
	}
	moved := tashkentIP
	moved.City = "Samarkand"
	if err := store.SeeCardPlayerIP(ctx, 1, moved); err != nil {
		t.Fatal(err)
	}
	var city string
	var fresh bool
	store.pool.QueryRow(ctx, `SELECT l.city, u.last_seen = u.first_seen FROM ip_locations l JOIN user_ips u USING (ip)`).Scan(&city, &fresh)
	if city != "Tashkent" || !fresh {
		t.Errorf("within the hour: city %q, last_seen unmoved %v", city, fresh)
	}
	if _, err := store.pool.Exec(ctx, `UPDATE user_ips SET first_seen = now() - interval '2 hours', last_seen = now() - interval '2 hours'`); err != nil {
		t.Fatal(err)
	}
	if _, err := store.pool.Exec(ctx, `UPDATE ip_locations SET located_at = now() - interval '31 days'`); err != nil {
		t.Fatal(err)
	}
	if err := store.SeeCardPlayerIP(ctx, 1, moved); err != nil {
		t.Fatal(err)
	}
	store.pool.QueryRow(ctx, `SELECT l.city, u.last_seen = u.first_seen FROM ip_locations l JOIN user_ips u USING (ip)`).Scan(&city, &fresh)
	if city != "Samarkand" || fresh {
		t.Errorf("later: city %q, last_seen unmoved %v", city, fresh)
	}
}

// Where a user is comes from their latest located address, a month at most,
// and never carries the address.
func TestUserPlace(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	if _, ok, err := store.UserPlace(ctx, 1); err != nil || ok {
		t.Fatalf("unknown user: ok %v, %v", ok, err)
	}
	if err := store.SeeCardPlayerIP(ctx, 1, tashkentIP); err != nil {
		t.Fatal(err)
	}
	p, ok, err := store.UserPlace(ctx, 1)
	if err != nil || !ok || p != (UserPlace{City: "Tashkent", Region: "Tashkent", Country: "Uzbekistan"}) {
		t.Errorf("place = %+v, %v, %v", p, ok, err)
	}
	if _, err := store.pool.Exec(ctx, `UPDATE user_ips SET last_seen = now() - interval '40 days'`); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := store.UserPlace(ctx, 1); ok {
		t.Error("a place last seen 40 days ago is still given")
	}
}
