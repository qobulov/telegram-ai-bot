package miniapp

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"telegram-ai-bot/internal/storage"
)

// fakeRatings has the member in two groups; the first has four members,
// one of them with a public birthday and gifts.
type fakeRatings struct{ asked int64 }

func (f *fakeRatings) UserGroups(_ context.Context, userID int64, _ int) ([]storage.UserGroup, error) {
	if userID != member {
		return nil, nil
	}
	return []storage.UserGroup{{ChatID: -100, Title: "Kino"}, {ChatID: -200, Title: "Futbol"}}, nil
}

func (f *fakeRatings) ShowcaseMembers(_ context.Context, chatID int64, _ int) ([]storage.ShowcaseMember, error) {
	f.asked = chatID
	return []storage.ShowcaseMember{
		{UserID: 1000, Name: "Aziz", Birthdate: storage.Birthdate{Day: 25, Month: 7, Year: 1999}, CheckedAt: testNow,
			Gifts: storage.Gifts{Count: 3, Unique: 1, Stars: 150, Rarest: "Plush Pepe #812", RarestPerMille: 5}},
		{UserID: member, Name: "Ali", CheckedAt: testNow},
		{UserID: 7000000000, Name: "Yangi", CheckedAt: testNow},
	}, nil
}

func (f *fakeRatings) KeepShowcase(context.Context, int64, storage.Showcase) error { return nil }

func postRatings(t *testing.T, store *fakeRatings, viewer int64, group string) (string, map[string]any) {
	t.Helper()
	h, err := NewMeHandler(MeOptions{BotToken: testToken, Store: fakePeople{}, Ratings: store,
		Now: func() time.Time { return testNow }, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(meRequest{InitData: openedBy(viewer, testNow, ""), Ratings: true, Group: group})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("POST", "/api/me", strings.NewReader(string(raw))))
	var got map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("response %q: %v", rec.Body.String(), err)
	}
	return rec.Body.String(), got
}

// The ratings show one of the viewer's groups: the one asked for when they
// are in it, else the first; members are named, never shown by ID, and a
// birthday's year is never shown.
func TestMeRatings(t *testing.T) {
	store := &fakeRatings{}
	body, got := postRatings(t, store, member, "-200")
	if got["group"] != "-200" || store.asked != -200 {
		t.Fatalf("group = %v, asked %d: %s", got["group"], store.asked, body)
	}
	for _, want := range []string{`"title":"Kino"`, `"place":1,"name":"Ali","since":"2013-08","me":true`, `"place":2,"name":"Aziz"`, `"place":3,"name":"Yangi","since":"2024-`,
		`"sign":7,"count":1,"names":["Aziz"]`, `"next":{"name":"Aziz","day":25,"month":7}`,
		`"place":1,"name":"Aziz","count":3,"unique":1,"stars":150`, `"gift":"Plush Pepe #812","per_mille":5`} {
		if !strings.Contains(body, want) {
			t.Errorf("ratings lack %s: %s", want, body)
		}
	}
	if strings.Contains(body, "1999") || strings.Contains(body, "7000000000") {
		t.Errorf("a year or an ID is shown: %s", body)
	}
	if _, _ = postRatings(t, store, member, "-999"); store.asked != -100 {
		t.Errorf("a group they are not in: asked %d", store.asked)
	}
	if body, got := postRatings(t, store, 88, ""); got["group"] != nil || !strings.Contains(body, `"groups":[]`) {
		t.Errorf("someone in no group = %s", body)
	}
}
