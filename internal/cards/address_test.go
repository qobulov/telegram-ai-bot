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
)

func TestClientIP(t *testing.T) {
	for _, c := range []struct {
		headers map[string]string
		remote  string
		want    string
	}{
		{map[string]string{"CF-Connecting-IP": "213.230.64.1", "X-Forwarded-For": "1.1.1.1"}, "10.0.0.1:5", "213.230.64.1"},
		{map[string]string{"X-Forwarded-For": "84.54.64.1, 172.16.0.1"}, "10.0.0.1:5", "84.54.64.1"},
		{map[string]string{"X-Forwarded-For": "junk"}, "8.8.8.8:443", "8.8.8.8"},
		{nil, "[2001:db8::1]:80", "2001:db8::1"},
	} {
		r := httptest.NewRequest(http.MethodPost, "/api/cards", nil)
		r.RemoteAddr = c.remote
		for k, v := range c.headers {
			r.Header.Set(k, v)
		}
		if got := clientIP(r); got.String() != c.want {
			t.Errorf("clientIP(%v, %s) = %v, want %s", c.headers, c.remote, got, c.want)
		}
	}
}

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
	h := NewHandler(Options{BotToken: testToken, Store: store, Now: func() time.Time { return now }, Locate: locate})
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
