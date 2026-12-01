package main

import (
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
