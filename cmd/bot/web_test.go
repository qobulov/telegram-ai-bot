package main

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestWebMuxServesPagesWithVercelCacheHeaders(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"kartalar/index.html", "kartalar/app.js", "kartalar/art/1.jpg"} {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mux := webMux(dir)
	cases := []struct{ path, cache string }{
		{"/kartalar/", ""},
		{"/kartalar/app.js?v=156", "public, max-age=86400, stale-while-revalidate=3600"},
		{"/kartalar/art/1.jpg", "public, max-age=2592000, stale-while-revalidate=86400"},
	}
	for _, c := range cases {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, c.path, nil))
		if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != c.cache {
			t.Errorf("%s: %d, Cache-Control %q; want 200, %q", c.path, rec.Code, rec.Header().Get("Cache-Control"), c.cache)
		}
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusNoContent {
		t.Errorf("healthz: %d", rec.Code)
	}
}

// With ART_URL set the card art, and it alone, is fetched from there.
func TestWebMuxSendsCardArtElsewhere(t *testing.T) {
	t.Setenv("ART_URL", "https://art.example/")
	mux := webMux(t.TempDir())
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/kartalar/art/cut/5L.webp?p=a%20b", nil))
	if got := rec.Header().Get("Location"); rec.Code != http.StatusFound || got != "https://art.example/kartalar/art/cut/5L.webp" {
		t.Errorf("art: %d to %q", rec.Code, got)
	}
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/kartalar/app.js", nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("app.js: %d, want it looked for here", rec.Code)
	}
}

// A script goes compressed to a browser that takes gzip, and is not sent
// again to one that has it.
func TestWebMuxPacksScripts(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "app.js"), []byte("let a = 1;"), 0o644); err != nil {
		t.Fatal(err)
	}
	mux := webMux(dir)
	get := func(since string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, "/app.js?v=1", nil)
		r.Header.Set("Accept-Encoding", "gzip, br")
		if since != "" {
			r.Header.Set("If-Modified-Since", since)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, r)
		return rec
	}
	first := get("")
	z, err := gzip.NewReader(first.Body)
	if err != nil {
		t.Fatalf("app.js is not gzip: %v", err)
	}
	if body, err := io.ReadAll(z); err != nil || string(body) != "let a = 1;" || first.Header().Get("Content-Encoding") != "gzip" {
		t.Errorf("app.js = %q, %v, %v", body, err, first.Header())
	}
	if again := get(first.Header().Get("Last-Modified")); again.Code != http.StatusNotModified {
		t.Errorf("asked again: %d, want 304", again.Code)
	}
}
