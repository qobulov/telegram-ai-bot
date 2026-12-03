package storage

import (
	"context"
	"testing"
)

// The people are those who opened the apps, the latest first, with their
// last place and device; a search finds them by name or ID.
func TestPeople(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	if err := store.SeeUserIP(ctx, 501, tashkentIP); err != nil {
		t.Fatal(err)
	}
	if err := store.SeeUserDevice(ctx, 501, UserDevice{Platform: "android", Model: "Samsung SM-A546E", OS: "Android 14"}); err != nil {
		t.Fatal(err)
	}
	if err := store.SeeUserDevice(ctx, 502, UserDevice{Platform: "ios", Model: "iPhone", OS: "iOS 18.1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.pool.Exec(ctx, `INSERT INTO group_members (chat_id, user_id, first_name, username) VALUES (-1, 501, 'Bek', 'bek')`); err != nil {
		t.Fatal(err)
	}
	people, err := store.People(ctx, PeopleQuery{Text: "", Limit: 10})
	if err != nil || len(people) < 2 {
		t.Fatalf("people = %+v, %v", people, err)
	}
	found, err := store.People(ctx, PeopleQuery{Text: "@bek", Limit: 10})
	if err != nil || len(found) != 1 || found[0].UserID != 501 || found[0].Name != "Bek" {
		t.Errorf("by username = %+v, %v", found, err)
	}
	if byID, _ := store.People(ctx, PeopleQuery{Text: "502", Limit: 10}); len(byID) != 1 || byID[0].UserID != 502 {
		t.Errorf("by ID = %+v", byID)
	}
	ips, err := store.PersonIPs(ctx, 501)
	if err != nil || len(ips) != 1 || ips[0].ISP != "Uzbektelekom" || ips[0].Latitude != 41.26 {
		t.Errorf("addresses = %+v, %v", ips, err)
	}
	devices, err := store.PersonDevices(ctx, 501)
	if err != nil || len(devices) != 1 || devices[0].OS != "Android 14" {
		t.Errorf("devices = %+v, %v", devices, err)
	}
}

// Two accounts that came from the same address on the very same device are
// linked as one person; sharing only the address, or only the device, is not
// enough.
func TestPersonLinks(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	phone := UserDevice{Platform: "android", Model: "Xiaomi 24117RN76G", OS: "Android 16"}
	other := tashkentIP
	other.IP = "37.110.215.3"
	// 601 and 602 are one person: same address, same device.
	for _, id := range []int64{601, 602} {
		if err := store.SeeUserIP(ctx, id, other); err != nil {
			t.Fatal(err)
		}
		if err := store.SeeUserDevice(ctx, id, phone); err != nil {
			t.Fatal(err)
		}
	}
	// 603 shares only the address; 604 shares only the device.
	if err := store.SeeUserIP(ctx, 603, other); err != nil {
		t.Fatal(err)
	}
	if err := store.SeeUserDevice(ctx, 604, phone); err != nil {
		t.Fatal(err)
	}
	links, err := store.PersonLinks(ctx, 601)
	if err != nil || len(links) != 1 || links[0].UserID != 602 {
		t.Fatalf("links of 601 = %+v, %v", links, err)
	}
	if byID, _ := store.People(ctx, PeopleQuery{Text: "601", Limit: 10}); len(byID) != 1 || byID[0].Linked != 1 {
		t.Errorf("601 linked count = %+v", byID)
	}
	if byID, _ := store.People(ctx, PeopleQuery{Text: "603", Limit: 10}); len(byID) != 1 || byID[0].Linked != 0 {
		t.Errorf("603 shares only the address, should not link: %+v", byID)
	}
}

// The list comes a page at a time: each page goes on past the last person of
// the one before, so no one repeats or is skipped, even with equal times.
func TestPeoplePages(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	if _, err := store.pool.Exec(ctx, `
		INSERT INTO user_devices (user_id, platform, model, os, first_seen, last_seen)
		SELECT id, 'ios', 'iPhone', 'iOS 18', now(), timestamp '2026-12-01 10:00' + (id / 2) * interval '1 minute'
		FROM generate_series(701, 707) AS id`); err != nil {
		t.Fatal(err)
	}
	var got []int64
	var after Person
	for page := 0; page < 5; page++ {
		people, err := store.People(ctx, PeopleQuery{Limit: 3, After: after})
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range people {
			got = append(got, p.UserID)
		}
		if len(people) < 3 {
			break
		}
		after = people[len(people)-1]
	}
	want := []int64{707, 706, 705, 704, 703, 702, 701}
	if len(got) != len(want) {
		t.Fatalf("pages = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("pages = %v, want %v", got, want)
		}
	}
}
