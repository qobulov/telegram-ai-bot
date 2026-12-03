package storage

import (
	"context"
	"testing"
)

// The name to call a person lives on their users row: saved, read, and
// forgotten without taking the row with it.
func TestCallNameLivesOnUsers(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	if p, err := store.Profile(ctx, 7); err != nil || !p.Empty() {
		t.Fatalf("no one's profile = %+v, %v", p, err)
	}
	if err := store.SetProfile(ctx, UserProfile{UserID: 7, CallName: "Aziz aka"}); err != nil {
		t.Fatal(err)
	}
	if p, err := store.Profile(ctx, 7); err != nil || p.CallName != "Aziz aka" {
		t.Fatalf("profile = %+v, %v", p, err)
	}
	if err := store.SetProfile(ctx, UserProfile{UserID: 7}); err != nil {
		t.Fatal(err)
	}
	if p, _ := store.Profile(ctx, 7); !p.Empty() {
		t.Errorf("after forgetting: %+v", p)
	}
	var rows int
	if err := store.pool.QueryRow(ctx, `SELECT count(*) FROM users WHERE telegram_id = 7`).Scan(&rows); err != nil || rows != 1 {
		t.Errorf("users rows = %d, %v; want the row kept", rows, err)
	}
}
