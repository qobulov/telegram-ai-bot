package webapi

import (
	"context"
	"math"
	"regexp"
	"strings"

	"telegram-ai-bot/internal/tools"
	"telegram-ai-bot/internal/webapi/internal/placename"
)

// askerWeatherWords ask about the weather. A city the model passes when the
// asker's words ask about the weather and name no place is its guess: on
// 2026-12-03 it passed Toshkent and Farg'ona for two members who wrote only
// "ob havo qanaqa", one of them in Andijan.
var askerWeatherWords = regexp.MustCompile(`(?i)(havo|ҳаво|хаво|погод|пагод|weather|harorat|ҳарорат|температур|градус)`)

// minPlacePrefix is the shortest start of a word read as a place name, so
// that "Samarqandda" or "Toshkentga" name Samarqand and Toshkent.
const minPlacePrefix = 4

// guessedCity reports a city the asker did not name in words that ask
// about the weather. Outside a turn, or when the words do not ask about
// the weather (a follow-up such as "ertaga-chi?"), the city is taken. So is
// a place outside Uzbekistan: the model guesses only towns near its
// members, and "погода в ивантеевке" and "Italiada havo" (Rome) got
// Tashkent's weather, as no word spelled the city (2026-12-16, 12-22).
func guessedCity(ctx context.Context, city string) bool {
	caller, ok := tools.CallerFrom(ctx)
	if !ok || !askerWeatherWords.MatchString(caller.Words) {
		return false
	}
	if known, found := lookupPlace(city); !found || known.timezone != "" {
		return false
	}
	return !namesPlace(caller.Words, city)
}

// namesPlace reports whether words name city, in any spelling the place
// tables know, with or without a suffix ("Andijonda").
func namesPlace(words, city string) bool {
	key := placename.Key(city)
	if key == "" {
		return false
	}
	if strings.Contains(placename.Key(words), key) {
		return true
	}
	want, known := lookupPlace(city)
	for _, word := range strings.FieldsFunc(words, func(r rune) bool { return !isPlaceRune(r) }) {
		runes := []rune(word)
		for n := len(runes); n >= minPlacePrefix; n-- {
			if !known {
				break
			}
			if got, found := lookupPlace(string(runes[:n])); found && got.name == want.name {
				return true
			}
		}
	}
	return false
}

// isPlaceRune is a letter or an apostrophe of a place name.
func isPlaceRune(r rune) bool {
	return r == '\'' || r == '‘' || r == '’' || r == 'ʻ' || r == 'ʼ' || r == '-' || ('a' <= r && r <= 'z') || ('A' <= r && r <= 'Z') || r > 127
}

// homeMatchKm is how near a geocoder's town must be to a shared point
// abroad for its time zone to be taken.
const homeMatchKm = 100

// fallbackCity is forecast when the asker names no place and shared none.
const fallbackCity = "Toshkent"

// Home is the town a member shared they are in, from the Mini App.
type Home struct {
	City, CountryCode   string
	Latitude, Longitude float64
}

// Homes finds the town a member shared they are in; found is false when
// they never shared one.
type Homes interface {
	Home(ctx context.Context, userID int64) (home Home, found bool, err error)
}

// homeSpot is where to forecast when the asker names no place: the town
// they shared they are in, or else Tashkent. note tells the model which.
func (a *apis) homeSpot(ctx context.Context) (where spot, note string, err error) {
	if home, found := a.callerHome(ctx); found {
		return a.spotOfHome(ctx, home), "no place was named; this is the town the asker shared they are in", nil
	}
	where, err = a.findSpot(ctx, fallbackCity)
	return where, "no place was named and the asker shared none; this is Tashkent", err
}

// callerHome is the asker's shared town. A failed lookup is as none: the
// forecast for Tashkent is still an answer.
func (a *apis) callerHome(ctx context.Context) (Home, bool) {
	caller, ok := tools.CallerFrom(ctx)
	if !ok || a.homes == nil {
		return Home{}, false
	}
	home, found, err := a.homes.Home(ctx, caller.UserID)
	if err != nil || !found || cleanText(home.City, maxPlaceName) == "" {
		return Home{}, false
	}
	return home, true
}

// spotOfHome forecasts the shared point itself, named by its town. A point
// abroad takes the time zone of the geocoder's nearest town of that name
// in its country, or else is forecast by its name alone.
func (a *apis) spotOfHome(ctx context.Context, home Home) spot {
	s := spot{name: cleanText(home.City, maxPlaceName), lat: home.Latitude, lon: home.Longitude}
	if home.CountryCode == "UZ" {
		return s
	}
	results, _ := a.geocodeName(ctx, home.City)
	best, bestKm := -1, float64(homeMatchKm)
	for i, r := range results {
		if r.CountryCode != home.CountryCode {
			continue
		}
		if km := distanceKm(home.Latitude, home.Longitude, r.Latitude, r.Longitude); km <= bestKm {
			best, bestKm = i, km
		}
	}
	if best < 0 {
		if found, err := a.findSpot(ctx, home.City); err == nil {
			return found
		}
		return s
	}
	town, err := results[best].spot()
	if err != nil {
		return s
	}
	town.lat, town.lon = home.Latitude, home.Longitude
	return town
}

// distanceKm is the great-circle distance between two points.
func distanceKm(lat1, lon1, lat2, lon2 float64) float64 {
	const earthKm = 6371
	rad := math.Pi / 180
	dLat, dLon := (lat2-lat1)*rad, (lon2-lon1)*rad
	h := math.Sin(dLat/2)*math.Sin(dLat/2) + math.Cos(lat1*rad)*math.Cos(lat2*rad)*math.Sin(dLon/2)*math.Sin(dLon/2)
	return 2 * earthKm * math.Asin(math.Sqrt(h))
}
