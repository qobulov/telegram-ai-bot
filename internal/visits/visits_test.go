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
	seen     []storage.UserIP
	devices  []storage.UserDevice
	names    []storage.UserName
	installs []string
}

func (f *fakeStore) SeeUserInstall(_ context.Context, _ int64, install string) error {
	f.installs = append(f.installs, install)
	return nil
}

func (f *fakeStore) SeeUserName(_ context.Context, _ int64, n storage.UserName) error {
	f.names = append(f.names, n)
	return nil
}

func (f *fakeStore) SeeUserDevice(_ context.Context, _ int64, d storage.UserDevice) error {
	f.devices = append(f.devices, d)
	return nil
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
	if len(store.seen) != 2 || store.seen[0].City != "Tashkent" || store.seen[0].Country != "Uzbekistan" {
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

// A user's name is written once while it stays the same, and again when it
// changes.
func TestSeeName(t *testing.T) {
	store := &fakeStore{}
	r := New(store, nil, nil)
	r.SeeName(context.Background(), 7, storage.UserName{FirstName: "Ali"})
	r.SeeName(context.Background(), 7, storage.UserName{FirstName: "Ali"})
	r.SeeName(context.Background(), 7, storage.UserName{FirstName: "Ali", Username: "ali"})
	r.SeeName(context.Background(), 0, storage.UserName{FirstName: "Nobody"})
	if len(store.names) != 2 || store.names[1].Username != "ali" {
		t.Errorf("names = %+v", store.names)
	}
	var none *Recorder
	none.SeeName(context.Background(), 7, storage.UserName{FirstName: "Ali"})
}

func TestDevice(t *testing.T) {
	for _, c := range []struct {
		agent   string
		headers map[string]string
		want    storage.UserDevice
	}{
		{"Mozilla/5.0 (Linux; Android 14; SM-A546E Build/UP1A.231005.007; wv) AppleWebKit/537.36 Chrome/131.0 Mobile Safari/537.36 Telegram-Android/11.5.3 (Samsung SM-A546E; Android 14; SDK 34; AVERAGE)",
			map[string]string{"X-TG-Platform": "android"},
			storage.UserDevice{Platform: "android", Model: "Samsung SM-A546E", OS: "Android 14"}},
		{"Mozilla/5.0 (Linux; Android 14; SM-A546E Build/UP1A; wv) AppleWebKit/537.36 Telegram-Android/11.5.3 (Samsung SM-A546E; Android 14; SDK 34; AVERAGE)", nil,
			storage.UserDevice{Platform: "android", Model: "Samsung SM-A546E", OS: "Android 14"}},
		{"Mozilla/5.0 (iPhone; CPU iPhone OS 17_5_1 like Mac OS X) AppleWebKit/605.1.15 Mobile/15E148",
			map[string]string{"X-TG-Platform": "ios"},
			storage.UserDevice{Platform: "ios", Model: "iPhone", OS: "iOS 17.5.1"}},
		{"Mozilla/5.0 (Linux; Android 10; K) AppleWebKit/537.36 Chrome/131.0 Mobile Safari/537.36", nil,
			storage.UserDevice{OS: "Android 10"}},
		{"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36",
			map[string]string{"X-TG-Platform": "tdesktop\x00"},
			storage.UserDevice{OS: "Windows"}},
		{"", nil, storage.UserDevice{}},
	} {
		r := httptest.NewRequest(http.MethodPost, "/api/cards", nil)
		r.Header.Set("User-Agent", c.agent)
		for k, v := range c.headers {
			r.Header.Set(k, v)
		}
		if got := Device(r); got != c.want {
			t.Errorf("device(%q) = %+v, want %+v", c.agent, got, c.want)
		}
	}
}

// A device is written once an hour, and not at all when nothing is known.
func TestSeeDevice(t *testing.T) {
	store := &fakeStore{}
	r := New(store, nil, nil)
	see := func(agent string) {
		req := httptest.NewRequest(http.MethodPost, "/api/raid", nil)
		req.Header.Set("User-Agent", agent)
		r.See(context.Background(), 7, req)
	}
	see("Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X)")
	see("Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X)")
	see("")
	if len(store.devices) != 1 || store.devices[0].OS != "iOS 18.1" {
		t.Errorf("devices = %+v", store.devices)
	}
}

type fakeBackfill struct {
	unlocated []string
	located   []storage.UserIP
}

func (f *fakeBackfill) UnlocatedIPs(context.Context, int) ([]string, error) { return f.unlocated, nil }
func (f *fakeBackfill) LocateIP(_ context.Context, p storage.UserIP) error {
	f.located = append(f.located, p)
	return nil
}

// Kept addresses the databases know are located with all they tell.
func TestBackfill(t *testing.T) {
	store := &fakeBackfill{unlocated: []string{"213.230.64.1", "203.0.113.9", "84.54.64.1"}}
	locate := func(ip net.IP) (geoip.Location, bool) {
		switch ip.String() {
		case "213.230.64.1":
			return geoip.Location{City: "Tashkent", Country: "Uzbekistan", CountryCode: "UZ", Latitude: 41.3, ASN: 8193, ISP: "Uzbektelekom"}, true
		case "84.54.64.1": // only the network's database is in
			return geoip.Location{ASN: 8193, ISP: "Uzbektelekom"}, true
		}
		return geoip.Location{}, false
	}
	n, err := Backfill(context.Background(), store, locate)
	if err != nil || n != 1 || len(store.located) != 1 {
		t.Fatalf("n = %d, err = %v, located = %+v", n, err, store.located)
	}
	if p := store.located[0]; p.IP != "213.230.64.1" || p.CountryCode != "UZ" || p.Latitude != 41.3 || p.ASN != 8193 || p.ISP != "Uzbektelekom" {
		t.Errorf("located = %+v", p)
	}
}

// An app's install mark is written once an hour; one not made as the apps
// make it, or none, is never written.
func TestSeeInstall(t *testing.T) {
	store := &fakeStore{}
	r := New(store, nil, nil)
	see := func(mark string) {
		req := httptest.NewRequest(http.MethodPost, "/api/me", nil)
		req.Header.Set("X-TG-Install", mark)
		r.See(context.Background(), 7, req)
	}
	mark := "0123456789abcdef0123456789abcdef"
	see(mark)
	see(mark)
	see("")
	see("not-a-mark'; drop table")
	see("0123456789ABCDEF0123456789ABCDEF")
	if len(store.installs) != 1 || store.installs[0] != mark {
		t.Errorf("installs = %v, want the one mark once", store.installs)
	}
}
