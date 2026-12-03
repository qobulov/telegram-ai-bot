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

// fakeRatings knows four people: one with a public birthday and gifts, one
// never read yet.
type fakeRatings struct{}

func (fakeRatings) ShowcaseEveryone(context.Context, int) ([]storage.ShowcaseMember, error) {
	return []storage.ShowcaseMember{
		{UserID: 9000000000, Name: "Hali"},
		{UserID: 1000, Name: "Aziz", Birthdate: storage.Birthdate{Day: 25, Month: 7, Year: 1999}, CheckedAt: testNow,
			Gifts: storage.Gifts{Count: 3, Unique: 1, Stars: 150, Rarest: "Plush Pepe #812", RarestPerMille: 5}},
		{UserID: member, Name: "Ali", Birthdate: storage.Birthdate{Day: 1, Month: 8}, CheckedAt: testNow},
		{UserID: 7000000000, Name: "Yangi", CheckedAt: testNow},
	}, nil
}

func (fakeRatings) KeepShowcase(context.Context, int64, storage.Showcase) error { return nil }

// The ratings rank everyone the bot knows; people are named, never shown by
// ID, and a birthday's year is never shown.
func TestMeRatings(t *testing.T) {
	h, err := NewMeHandler(MeOptions{BotToken: testToken, Store: fakePeople{}, Ratings: fakeRatings{},
		Now: func() time.Time { return testNow }, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(meRequest{InitData: openedBy(member, testNow, ""), Ratings: true})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("POST", "/api/me", strings.NewReader(string(raw))))
	body := rec.Body.String()
	for _, want := range []string{`"people":4`, `"pending":1`,
		`"place":1,"name":"Ali","since":"2013-08","me":true`, `"place":2,"name":"Aziz"`, `"place":3,"name":"Yangi","since":"2024-`,
		`"signs":[{"sign":7,"count":2,"me":true}]`, `"next":[{"name":"Aziz","day":25,"month":7},{"name":"Ali","day":1,"month":8}]`,
		`"place":1,"name":"Aziz","count":3,"unique":1,"stars":150`, `"gift":"Plush Pepe #812","per_mille":5`} {
		if !strings.Contains(body, want) {
			t.Errorf("ratings lack %s: %s", want, body)
		}
	}
	if strings.Contains(body, "1999") || strings.Contains(body, "7000000000") {
		t.Errorf("a year or an ID is shown: %s", body)
	}
}
