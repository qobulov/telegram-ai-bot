package webapi

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"telegram-ai-bot/internal/tools"
)

type fakeHomes map[int64]Home

func (h fakeHomes) Home(_ context.Context, userID int64) (Home, bool, error) {
	if userID == 13 {
		return Home{}, false, errors.New("database is down")
	}
	home, ok := h[userID]
	return home, ok, nil
}

// askWeather asks get_weather as userID in a turn, as the agent does.
func askWeather(t *testing.T, opts Options, userID int64, args string) weatherResult {
	t.Helper()
	registry := newRegistry(t, opts)
	ctx := context.Background()
	if userID != 0 {
		ctx = tools.WithTurn(ctx, tools.Caller{UserID: userID, Human: true}, nil)
	}
	var env envelope
	output := registry.Execute(ctx, userID, "get_weather", args)
	if err := json.Unmarshal([]byte(output), &env); err != nil {
		t.Fatalf("tool output is not JSON: %q", output)
	}
	env.raw = output
	return result[weatherResult](t, env)
}

func TestWeatherWithoutACityTakesTheAskersTown(t *testing.T) {
	homes := fakeHomes{
		7: {City: "Andijon", CountryCode: "UZ", Latitude: 40.7821, Longitude: 72.3442},
		8: {City: "Kirov", CountryCode: "RU", Latitude: 54.07, Longitude: 34.3},
	}
	tests := []struct {
		name         string
		userID       int64
		args         string
		place, lat   string
		timezone     string
		note         string
		kirovAnswers bool
	}{
		{name: "a town in Uzbekistan is its shared point", userID: 7, args: `{}`, place: "Andijon", lat: "40.7821", timezone: "Asia/Tashkent", note: "town the asker shared"},
		{name: "a town abroad takes the time zone of the nearest town of its name", userID: 8, args: `{"days":1}`, place: "Kirov, ", lat: "54.07", timezone: "Europe/Moscow", note: "town the asker shared", kirovAnswers: true},
		{name: "one who shared none gets Tashkent", userID: 9, args: `{}`, place: "Toshkent", lat: "41.2647", timezone: "Asia/Tashkent", note: "shared none"},
		{name: "a failed lookup gets Tashkent", userID: 13, args: `{}`, place: "Toshkent", lat: "41.2647", timezone: "Asia/Tashkent", note: "shared none"},
		{name: "outside a turn it is Tashkent", userID: 0, args: `{}`, place: "Toshkent", lat: "41.2647", timezone: "Asia/Tashkent", note: "shared none"},
		{name: "a named city wins over the shared town", userID: 7, args: `{"city":"Toshkent"}`, place: "Toshkent", lat: "41.2647", timezone: "Asia/Tashkent"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			routes := weatherRoutes(t)
			if test.kirovAnswers {
				routes[geocodingPath+"?name=Kirov"] = ok(fixture(t, "geocoding_kirov_uz.json"))
			}
			u := newUpstream(t, routes)
			opts := u.options()
			opts.Homes = homes
			r := askWeather(t, opts, test.userID, test.args)
			if !strings.HasPrefix(r.Place, test.place) {
				t.Errorf("place = %q, want %q", r.Place, test.place)
			}
			query := u.requests(forecastPath)[0].URL.Query()
			if query.Get("latitude") != test.lat || query.Get("timezone") != test.timezone {
				t.Errorf("forecast query = %v", query)
			}
			if test.note == "" && strings.Contains(r.Note, "asker") || !strings.Contains(r.Note, test.note) {
				t.Errorf("note = %q, want %q", r.Note, test.note)
			}
		})
	}
}

func TestDistanceKm(t *testing.T) {
	// Tashkent to Andijan is about 290 km as the crow flies.
	if km := distanceKm(41.2647, 69.2163, 40.7821, 72.3442); km < 260 || km > 300 {
		t.Errorf("distance = %.0f km", km)
	}
}
