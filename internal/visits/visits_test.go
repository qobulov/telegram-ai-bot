package visits

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"telegram-ai-bot/internal/geoip"
	"telegram-ai-bot/internal/storage"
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
		if got := ClientIP(r); got.String() != c.want {
			t.Errorf("ClientIP(%v, %s) = %v, want %s", c.headers, c.remote, got, c.want)
		}
	}
}

type fakeStore struct {
	seen []storage.UserIP
}

func (f *fakeStore) SeeUserIP(_ context.Context, _ int64, p storage.UserIP) error {
	f.seen = append(f.seen, p)
	return nil
}

// A user's address is written located, once an hour however many requests
// they make; a private one, or no user, is never written.
func TestSee(t *testing.T) {
	store := &fakeStore{}
	locate := func(ip net.IP) (geoip.Location, bool) {
		return geoip.Location{City: "Tashkent", Country: "Uzbekistan", ASN: 8193, ISP: "Uzbektelekom"}, ip.String() == "213.230.64.1"
	}
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	r := New(store, locate, nil)
	r.now = func() time.Time { return now }
	see := func(userID int64, ip string) {
		req := httptest.NewRequest(http.MethodPost, "/api/raid", nil)
		req.Header.Set("X-Forwarded-For", ip)
		r.See(context.Background(), userID, req)
	}
	see(7, "213.230.64.1")
	see(7, "213.230.64.1")
	see(7, "192.168.1.5")
	see(0, "8.8.8.8")
	see(8, "213.230.64.1")
	if len(store.seen) != 2 || !store.seen[0].Located || store.seen[0].City != "Tashkent" || store.seen[0].ISP != "Uzbektelekom" {
		t.Fatalf("seen = %+v", store.seen)
	}
	now = now.Add(61 * time.Minute)
	see(7, "213.230.64.1")
	if len(store.seen) != 3 {
		t.Errorf("an hour later: seen = %d, want 3", len(store.seen))
	}
	var none *Recorder
	none.See(context.Background(), 7, httptest.NewRequest(http.MethodPost, "/", nil))
}
