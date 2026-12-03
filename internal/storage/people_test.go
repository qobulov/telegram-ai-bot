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
	people, err := store.People(ctx, "", 10)
	if err != nil || len(people) < 2 {
		t.Fatalf("people = %+v, %v", people, err)
	}
	found, err := store.People(ctx, "@bek", 10)
	if err != nil || len(found) != 1 || found[0].UserID != 501 || found[0].City != "Tashkent" || found[0].Model != "Samsung SM-A546E" || found[0].Name != "Bek" {
		t.Errorf("by username = %+v, %v", found, err)
	}
	if byID, _ := store.People(ctx, "502", 10); len(byID) != 1 || byID[0].Model != "iPhone" {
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
