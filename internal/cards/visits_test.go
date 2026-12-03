package cards

import (
	"bytes"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"telegram-ai-bot/internal/geoip"
	"telegram-ai-bot/internal/visits"
)

// Opening the app records the player's address and where it is; a private
// address, which is not theirs on the internet, is skipped; and only "state"
// records one.
func TestStateRecordsTheAddress(t *testing.T) {
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, Location)
	store := &fakeStore{day: PeriodStart(now)}
	locate := func(ip net.IP) (geoip.Location, bool) {
		if ip.String() != "213.230.64.1" {
			return geoip.Location{}, false
		}
		return geoip.Location{City: "Tashkent", Country: "Uzbekistan", CountryCode: "UZ", ASN: 8193, ISP: "Uzbektelekom"}, true
	}
	h := NewHandler(Options{BotToken: testToken, Store: store, Now: func() time.Time { return now }, Visits: visits.New(store, locate, nil)})
	post := func(ip, action string) {
		raw, _ := json.Marshal(map[string]any{"init_data": signedInit(7, now), "action": action})
		r := httptest.NewRequest(http.MethodPost, "/api/cards", bytes.NewReader(raw))
		r.Header.Set("X-Forwarded-For", ip)
		h.ServeHTTP(httptest.NewRecorder(), r)
	}
	post("213.230.64.1", "state")
	post("8.8.4.4", "state")
	post("192.168.1.5", "state")
	post("8.8.8.8", "top")
	if len(store.addresses) != 2 {
		t.Fatalf("addresses = %+v", store.addresses)
	}
	if a := store.addresses[0]; a.IP != "213.230.64.1" || !a.Located || a.City != "Tashkent" || a.ASN != 8193 || a.ISP != "Uzbektelekom" {
		t.Errorf("located = %+v", a)
	}
	if a := store.addresses[1]; a.IP != "8.8.4.4" || a.Located || a.City != "" {
		t.Errorf("unlocated = %+v", a)
	}
}
