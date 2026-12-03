package storage

import (
	"context"
	"testing"
)

// A shared location is kept and the latest replaces it.
func TestUserLocation(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	if _, ok, err := store.UserLocation(ctx, 1); ok || err != nil {
		t.Fatalf("before any: ok = %v, err = %v", ok, err)
	}
	for _, city := range []string{"Tashkent", "Samarkand"} {
		if err := store.SetUserLocation(ctx, 1, UserLocation{Latitude: 41.31, Longitude: 69.28, Accuracy: 12, City: city, Region: "Toshkent shahri", CountryCode: "UZ"}); err != nil {
			t.Fatal(err)
		}
	}
	l, ok, err := store.UserLocation(ctx, 1)
	if !ok || err != nil || l.City != "Samarkand" || l.Latitude != 41.31 || l.Accuracy != 12 || l.CountryCode != "UZ" || l.At.IsZero() {
		t.Errorf("location = %+v, %v, %v", l, ok, err)
	}
}
