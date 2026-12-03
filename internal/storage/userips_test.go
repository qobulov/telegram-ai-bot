package storage

import (
	"context"
	"testing"
)

var tashkentIP = UserIP{IP: "213.230.64.1", City: "Tashkent", Region: "Tashkent", Country: "Uzbekistan",
	CountryCode: "UZ", Continent: "Asia", Latitude: 41.26, Longitude: 69.21, ASN: 8193, ISP: "Uzbektelekom"}

type ipRow struct {
	ip, city, country string
	fresh             bool
}

func userIPRows(t *testing.T, store *Store, userID int64) []ipRow {
	t.Helper()
	rows, err := store.pool.Query(context.Background(), `
		SELECT host(ip), city, country, last_seen = first_seen FROM user_ips WHERE user_id = $1 ORDER BY ip`, userID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []ipRow
	for rows.Next() {
		var r ipRow
		if err := rows.Scan(&r.ip, &r.city, &r.country, &r.fresh); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	return out
}

// An address is a row a user, with where it is; seen again unlocated it
// keeps where it was found, and another user's are apart.
func TestSeeUserIP(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	for _, p := range []UserIP{{IP: "213.230.64.1"}, tashkentIP, {IP: "213.230.64.1"}, {IP: "8.8.8.8"}} {
		if err := store.SeeUserIP(ctx, 1, p); err != nil {
			t.Fatal(err)
		}
	}
	got := userIPRows(t, store, 1)
	if len(got) != 2 || got[0].ip != "8.8.8.8" || got[0].city != "" || got[1] != (ipRow{"213.230.64.1", "Tashkent", "Uzbekistan", false}) {
		t.Errorf("addresses = %+v", got)
	}
	if other := userIPRows(t, store, 2); len(other) != 0 {
		t.Errorf("another user's addresses = %+v", other)
	}
}

// Seen again within the hour from the same place, an address is not
// written; a new place is.
func TestUserIPWritesAreThrottled(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	if err := store.SeeUserIP(ctx, 1, tashkentIP); err != nil {
		t.Fatal(err)
	}
	if err := store.SeeUserIP(ctx, 1, tashkentIP); err != nil {
		t.Fatal(err)
	}
	if got := userIPRows(t, store, 1); len(got) != 1 || !got[0].fresh {
		t.Errorf("after the same visit = %+v", got)
	}
	moved := tashkentIP
	moved.City = "Samarkand"
	if err := store.SeeUserIP(ctx, 1, moved); err != nil {
		t.Fatal(err)
	}
	if got := userIPRows(t, store, 1); len(got) != 1 || got[0].city != "Samarkand" {
		t.Errorf("after a new place = %+v", got)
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
	for _, p := range []UserIP{tashkentIP, {IP: "8.8.8.8"}} {
		if err := store.SeeUserIP(ctx, 1, p); err != nil {
			t.Fatal(err)
		}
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

// What the databases tell of an address is kept for statistics, and an
// address kept without it is found and located again.
func TestUserIPDetails(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	if err := store.SeeUserIP(ctx, 1, tashkentIP); err != nil {
		t.Fatal(err)
	}
	var code, isp string
	var lat float64
	var asn int64
	if err := store.pool.QueryRow(ctx, `SELECT country_code, latitude, asn, isp FROM user_ips WHERE user_id = 1`).Scan(&code, &lat, &asn, &isp); err != nil ||
		code != "UZ" || lat != 41.26 || asn != 8193 || isp != "Uzbektelekom" {
		t.Errorf("details = %s %v %d %s, %v", code, lat, asn, isp, err)
	}
	for _, user := range []int64{2, 3} {
		if err := store.SeeUserIP(ctx, user, UserIP{IP: "84.54.64.1"}); err != nil {
			t.Fatal(err)
		}
	}
	ips, err := store.UnlocatedIPs(ctx, 10)
	if err != nil || len(ips) != 1 || ips[0] != "84.54.64.1" {
		t.Fatalf("unlocated = %v, %v", ips, err)
	}
	other := tashkentIP
	other.IP = "84.54.64.1"
	if err := store.LocateIP(ctx, other); err != nil {
		t.Fatal(err)
	}
	var located int
	store.pool.QueryRow(ctx, `SELECT count(*) FROM user_ips WHERE ip = '84.54.64.1' AND located_at IS NOT NULL AND isp = 'Uzbektelekom'`).Scan(&located)
	if ips, _ := store.UnlocatedIPs(ctx, 10); located != 2 || len(ips) != 0 {
		t.Errorf("located rows = %d, still unlocated = %v", located, ips)
	}
}

// An address looked up while only the network's database was in has no
// place, is not marked located with coordinates 0,0, and is found again.
func TestUnplacedIPLookedUpAgain(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	if _, err := store.pool.Exec(ctx, `INSERT INTO user_ips (user_id, ip, latitude, longitude, isp, located_at)
		VALUES (1, '84.54.64.1', 0, 0, 'Uzbektelekom', now())`); err != nil {
		t.Fatal(err)
	}
	if ips, err := store.UnlocatedIPs(ctx, 10); err != nil || len(ips) != 1 {
		t.Fatalf("unlocated = %v, %v", ips, err)
	}
	if err := store.LocateIP(ctx, UserIP{IP: "84.54.64.1", ASN: 8193, ISP: "Uzbektelekom"}); err != nil {
		t.Fatal(err)
	}
	if ips, _ := store.UnlocatedIPs(ctx, 10); len(ips) != 1 {
		t.Errorf("an address with only its network counts as located: %v", ips)
	}
	place := tashkentIP
	place.IP = "84.54.64.1"
	if err := store.LocateIP(ctx, place); err != nil {
		t.Fatal(err)
	}
	var lat float64
	store.pool.QueryRow(ctx, `SELECT latitude FROM user_ips WHERE user_id = 1`).Scan(&lat)
	if ips, _ := store.UnlocatedIPs(ctx, 10); len(ips) != 0 || lat != tashkentIP.Latitude {
		t.Errorf("unlocated = %v, latitude = %v", ips, lat)
	}
}
