package storage

import (
	"context"
	"testing"
)

// Everyone the bot knows comes with what their profile showed, those never
// read first: members of its groups, not bots, and those who only opened its
// apps. A birthday hidden since is not shown, though the owners keep it.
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
	if err := store.SeeUserName(ctx, 604, UserName{FirstName: "Sardor"}); err != nil {
		t.Fatal(err)
	}
	members, err := store.ShowcaseEveryone(ctx, 10)
	if err != nil || len(members) != 3 || members[len(members)-1].UserID != 601 {
		t.Fatalf("everyone = %+v, %v", members, err)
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
	if byID[604].Name != "Sardor" {
		t.Errorf("one who only opened an app = %+v", byID[604])
	}
	if err := store.KeepShowcase(ctx, 601, Showcase{}); err != nil {
		t.Fatal(err)
	}
	members, _ = store.ShowcaseEveryone(ctx, 10)
	for _, m := range members {
		if m.UserID == 601 && (m.Birthdate.Known() || m.Gifts.Count != 0) {
			t.Errorf("after hiding = %+v", m)
		}
	}
	if b, ok, _ := store.Birthdate(ctx, 601); !ok || b.Day != 3 {
		t.Errorf("the owners lost the birthday: %+v", b)
	}
}
