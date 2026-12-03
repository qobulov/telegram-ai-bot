package geoip

import (
	"bytes"
	"compress/gzip"
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// Without this month's database out, last month's is fetched, unzipped and
// saved; one already saved is not fetched again.
func TestFetchFallsBackToLastMonth(t *testing.T) {
	var mu sync.Mutex
	var asked []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		asked = append(asked, r.URL.Path)
		mu.Unlock()
		if r.URL.Path != "/dbip-city-lite-2026-11.mmdb.gz" {
			http.NotFound(w, r)
			return
		}
		var b bytes.Buffer
		z := gzip.NewWriter(&b)
		z.Write([]byte("not a database"))
		z.Close()
		w.Write(b.Bytes())
	}))
	defer server.Close()
	DownloadURL = server.URL + "/%s-%s.mmdb.gz"
	dir := t.TempDir()
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

	_, err := fetch(context.Background(), server.Client(), dir, "dbip-city-lite", now)
	if err == nil {
		t.Fatal("a file that is no database opened")
	}
	saved, _ := os.ReadFile(filepath.Join(dir, "dbip-city-lite-2026-11.mmdb"))
	if string(saved) != "not a database" {
		t.Errorf("saved = %q", saved)
	}
	if len(asked) != 2 || asked[0] != "/dbip-city-lite-2026-12.mmdb.gz" || asked[1] != "/dbip-city-lite-2026-11.mmdb.gz" {
		t.Errorf("asked = %v", asked)
	}
	if _, err := os.Stat(filepath.Join(dir, "dbip-city-lite-2026-12.mmdb.part")); err == nil {
		t.Error("a failed download left a part")
	}
	fetch(context.Background(), server.Client(), dir, "dbip-city-lite", now)
	if len(asked) != 3 {
		t.Errorf("the saved month was fetched again: %v", asked)
	}
}

func TestLookupWithoutDatabases(t *testing.T) {
	var l *Locator
	if _, ok := l.Lookup(net.ParseIP("8.8.8.8")); ok {
		t.Error("a nil locator found an address")
	}
	if _, ok := (&Locator{}).Lookup(net.ParseIP("8.8.8.8")); ok {
		t.Error("a locator without databases found an address")
	}
}

// A Locator not loading anything counts as loaded.
func TestLoadedWithoutLoad(t *testing.T) {
	select {
	case <-(&Locator{}).Loaded():
	default:
		t.Error("a Locator from Open is not loaded")
	}
}
