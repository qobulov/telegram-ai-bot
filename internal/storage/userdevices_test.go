package storage

import (
	"context"
	"testing"
)

// A device is one row a user, platform and model, whose system moves on
// when it changes.
func TestSeeUserDevice(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	phone := UserDevice{Platform: "android", Model: "Samsung SM-A546E", OS: "Android 14", AppVersion: "8.0", TimeZone: "Asia/Tashkent"}
	for _, d := range []UserDevice{phone, phone, {Platform: "ios", Model: "iPhone", OS: "iOS 18.1"}} {
		if err := store.SeeUserDevice(ctx, 7, d); err != nil {
			t.Fatal(err)
		}
	}
	phone.OS = "Android 15"
	if err := store.SeeUserDevice(ctx, 7, phone); err != nil {
		t.Fatal(err)
	}
	var rows int
	var os string
	if err := store.pool.QueryRow(ctx, `SELECT count(*), max(os) FILTER (WHERE platform = 'android') FROM user_devices WHERE user_id = 7`).Scan(&rows, &os); err != nil {
		t.Fatal(err)
	}
	if rows != 2 || os != "Android 15" {
		t.Errorf("rows = %d, android os = %q", rows, os)
	}
}
