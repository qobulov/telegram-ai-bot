package storage

import (
	"context"
	"testing"
)

// A birthday is kept, changed when Telegram gives another, and an unknown
// one leaves it as it is.
func TestBirthdate(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	if _, ok, err := store.Birthdate(ctx, 1); ok || err != nil {
		t.Fatalf("a birthday before any: ok = %v, err = %v", ok, err)
	}
	if err := store.SetBirthdate(ctx, 1, Birthdate{Day: 14, Month: 3}); err != nil {
		t.Fatal(err)
	}
	var public bool
	if err := store.pool.QueryRow(ctx, `SELECT birth_public FROM users WHERE telegram_id = 1`).Scan(&public); err != nil || !public {
		t.Errorf("a birthday Telegram showed is public: %v, %v", public, err)
	}
	if b, ok, err := store.Birthdate(ctx, 1); !ok || err != nil || b != (Birthdate{Day: 14, Month: 3}) {
		t.Fatalf("birthday = %+v, %v, %v", b, ok, err)
	}
	if err := store.SetBirthdate(ctx, 1, Birthdate{Day: 14, Month: 3, Year: 2001}); err != nil {
		t.Fatal(err)
	}
	if err := store.SetBirthdate(ctx, 1, Birthdate{}); err != nil {
		t.Fatal(err)
	}
	if b, _, _ := store.Birthdate(ctx, 1); b != (Birthdate{Day: 14, Month: 3, Year: 2001}) {
		t.Errorf("birthday = %+v", b)
	}
}
