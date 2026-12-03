package storage

import (
	"context"
	"testing"
)

var tashkentIP = UserIP{IP: "213.230.64.1", City: "Tashkent", Region: "Tashkent", Country: "Uzbekistan"}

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
