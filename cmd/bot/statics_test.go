package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// Only a file the copy holds as it is here is fetched from there.
func TestStaticCopyTakesOnlyTheSameFiles(t *testing.T) {
	dir := t.TempDir()
	listed := map[string]string{"/gone.js": "00", "/../secret.js": "00"}
	for name, same := range map[string]bool{
		"/kartalar/app.js": true, "/kartalar/style.css": false, "/kartalar/index.html": true,
		"/kartalar/art/5.jpg": true, "/gifs/a.mp4": true,
	} {
		file := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
		listed[name] = "another version"
		if same {
			listed[name] = fileSum(file)
		}
	}
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(listed)
	}))
	defer host.Close()
	statics := &staticCopy{base: host.URL, dir: dir}
	mux := webMux(dir, statics)
	get := func(target string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		return rec
	}
	if rec := get("/kartalar/app.js?v=2"); rec.Code != http.StatusOK {
		t.Errorf("before the copy is compared app.js answers %d, want it served here", rec.Code)
	}
	if err := statics.compare(context.Background()); err != nil {
		t.Fatal(err)
	}
	for target, want := range map[string]string{
		"/kartalar/app.js?v=2&x=1":    "/kartalar/app.js?v=2",
		"/kartalar/art/5.jpg?p=a%20b": "/kartalar/art/5.jpg",
		"/kartalar/style.css?v=2":     "", // another version there
		"/kartalar/":                  "", // the page's API is here
		"/gifs/a.mp4":                 "", // fetched by Telegram, not by a page
	} {
		rec := get(target)
		if want != "" && (rec.Code != http.StatusFound || rec.Header().Get("Location") != host.URL+want) {
			t.Errorf("%s: %d to %q, want the copy's %s", target, rec.Code, rec.Header().Get("Location"), want)
		}
		if want == "" && rec.Code != http.StatusOK {
			t.Errorf("%s: %d, want it served here", target, rec.Code)
		}
	}
}

// Without its listing the copy is not used.
func TestStaticCopyWithoutListing(t *testing.T) {
	host := httptest.NewServer(http.NotFoundHandler())
	defer host.Close()
	statics := &staticCopy{base: host.URL, dir: t.TempDir()}
	if err := statics.compare(context.Background()); err == nil || statics.same.Load() != nil {
		t.Errorf("a missing listing was taken: %v", err)
	}
}
