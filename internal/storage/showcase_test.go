package storage

import (
	"context"
	"testing"
)

// A group's members come with what their profiles showed; a birthday hidden
// since is not shown, though the owners keep it, and a member never asked
// about has no time.
func TestShowcase(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	for _, m := range []GroupMember{{ChatID: -7, UserID: 601, FirstName: "Aziz"}, {ChatID: -7, UserID: 602, FirstName: "Bek"},
		{ChatID: -7, UserID: 603, FirstName: "Bot", IsBot: true}} {
		if err := store.SeeMember(ctx, m); err != nil {
			t.Fatal(err)
		}
	}
	gifts := Gifts{Count: 12, Unique: 3, Stars: 4200, Rarest: "Plush Pepe #812", RarestPerMille: 5}
	if err := store.KeepShowcase(ctx, 601, Showcase{Birthdate: Birthdate{Day: 3, Month: 8, Year: 2000}, Gifts: gifts}); err != nil {
		t.Fatal(err)
	}
	members, err := store.ShowcaseMembers(ctx, -7, 10)
	if err != nil || len(members) != 2 {
		t.Fatalf("members = %+v, %v", members, err)
	}
	byID := map[int64]ShowcaseMember{}
	for _, m := range members {
		byID[m.UserID] = m
	}
	if a := byID[601]; a.Birthdate != (Birthdate{Day: 3, Month: 8, Year: 2000}) || a.Gifts != gifts || a.CheckedAt.IsZero() {
		t.Errorf("Aziz = %+v", a)
	}
	if b := byID[602]; b.Name != "Bek" || b.Birthdate.Known() || !b.CheckedAt.IsZero() {
		t.Errorf("Bek = %+v", b)
	}
	if err := store.KeepShowcase(ctx, 601, Showcase{}); err != nil {
		t.Fatal(err)
	}
	members, _ = store.ShowcaseMembers(ctx, -7, 10)
	for _, m := range members {
		if m.UserID == 601 && (m.Birthdate.Known() || m.Gifts.Count != 0) {
			t.Errorf("after hiding = %+v", m)
		}
	}
	if b, ok, _ := store.Birthdate(ctx, 601); !ok || b.Day != 3 {
		t.Errorf("the owners lost the birthday: %+v", b)
	}
}

// A person's groups are those they are in that the bot is in too.
func TestUserGroups(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	if _, err := store.pool.Exec(ctx, `INSERT INTO groups (chat_id, title, bot_status) VALUES (-8, 'Kino', 'member'), (-9, 'Eski', 'left')`); err != nil {
		t.Fatal(err)
	}
	for _, m := range []GroupMember{{ChatID: -8, UserID: 611, FirstName: "Aziz"}, {ChatID: -9, UserID: 611, FirstName: "Aziz"}} {
		if err := store.SeeMember(ctx, m); err != nil {
			t.Fatal(err)
		}
	}
	groups, err := store.UserGroups(ctx, 611, 10)
	if err != nil || len(groups) != 1 || groups[0] != (UserGroup{ChatID: -8, Title: "Kino"}) {
		t.Errorf("groups = %+v, %v", groups, err)
	}
}
