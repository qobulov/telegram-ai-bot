package storage

import (
	"context"
	"testing"
)

// Someone who only opened a Mini App, never writing in a group, is named in
// the people list by the name Telegram gave the app, and found by it.
func TestUserNameNamesPeople(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	if err := store.SeeUserDevice(ctx, 503, UserDevice{Platform: "ios", Model: "iPhone", OS: "iOS 18.1"}); err != nil {
		t.Fatal(err)
	}
	if err := store.SeeUserName(ctx, 503, UserName{FirstName: "Ali", LastName: "Valiyev", Username: "aliv"}); err != nil {
		t.Fatal(err)
	}
	if err := store.SeeUserName(ctx, 503, UserName{}); err != nil {
		t.Fatal(err)
	}
	found, err := store.People(ctx, PeopleQuery{Text: "Vali", Limit: 10})
	if err != nil || len(found) != 1 || found[0].Name != "Ali Valiyev" || found[0].Username != "aliv" {
		t.Fatalf("by name = %+v, %v", found, err)
	}
	if err := store.SeeUserName(ctx, 503, UserName{FirstName: "Ali"}); err != nil {
		t.Fatal(err)
	}
	if found, _ := store.People(ctx, PeopleQuery{Text: "503", Limit: 10}); len(found) != 1 || found[0].Name != "Ali" || found[0].Username != "" {
		t.Errorf("after a change = %+v", found)
	}
	if n, ok, err := store.KeptUserName(ctx, 503); err != nil || !ok || n.FirstName != "Ali" {
		t.Errorf("kept name = %+v, %v, %v", n, ok, err)
	}
	if _, ok, err := store.KeptUserName(ctx, 504); err != nil || ok {
		t.Errorf("a name no one kept = %v, %v", ok, err)
	}
}
