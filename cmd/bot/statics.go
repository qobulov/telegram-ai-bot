package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"
)

// staticCopy is a copy of the card art, scripts and styles under dir on a
// host that does not count traffic, as they are more than a free host gives.
// A file is fetched from there only once the copy is known to hold the very
// same one, so that a page never gets a script of another version: a copy
// not yet uploaded costs traffic and breaks nothing.
type staticCopy struct {
	base, dir string
	same      atomic.Pointer[map[string]bool] // by path, "/kartalar/app.js"
}

// staticListing is the copy's list of its files, the SHA-256 in hex by path;
// deploy/cloudflare/static.sh writes it.
const staticListing = "/files.json"

// redirect sends a request for a file the copy holds there, and reports
// whether it did.
func (c *staticCopy) redirect(w http.ResponseWriter, r *http.Request) bool {
	same := c.same.Load()
	if same == nil || !(*same)[r.URL.Path] {
		return false
	}
	target := c.base + r.URL.EscapedPath()
	// the version stays, so that a browser does not keep an older script
	if v := r.URL.Query().Get("v"); v != "" {
		target += "?v=" + url.QueryEscape(v)
	}
	w.Header().Set("Cache-Control", "public, max-age=86400")
	http.Redirect(w, r, target, http.StatusFound)
	return true
}

// keepComparing compares until it succeeds once or ctx ends.
func (c *staticCopy) keepComparing(ctx context.Context) {
	for {
		err := c.compare(ctx)
		if err == nil {
			slog.Info("static copy compared", "same", len(*c.same.Load()))
			return
		}
		slog.Warn("static copy not compared, the files are served here", "error", err)
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Minute):
		}
	}
}

// compare finds which files the copy holds as they are here.
func (c *staticCopy) compare(ctx context.Context) error {
	listed, err := c.listing(ctx)
	if err != nil {
		return err
	}
	same := make(map[string]bool, len(listed))
	for name, sum := range listed {
		if movable(name) && fileSum(filepath.Join(c.dir, filepath.FromSlash(name))) == sum {
			same[name] = true
		}
	}
	c.same.Store(&same)
	return nil
}

func (c *staticCopy) listing(ctx context.Context) (map[string]string, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+staticListing, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the copy's listing answered %d", resp.StatusCode)
	}
	var listed map[string]string
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&listed); err != nil {
		return nil, fmt.Errorf("read the copy's listing: %w", err)
	}
	return listed, nil
}

// movable reports whether a file may come from another origin: the pages
// themselves may not, as their API answers only on this one.
func movable(name string) bool {
	if name != path.Clean("/"+name) {
		return false
	}
	ext := path.Ext(name)
	return ext == ".js" || ext == ".css" || strings.HasPrefix(name, "/kartalar/art/")
}

// fileSum is the file's SHA-256 in hex, "" for one that cannot be read.
func fileSum(name string) string {
	file, err := os.Open(name)
	if err != nil {
		return ""
	}
	defer file.Close()
	sum := sha256.New()
	if _, err := io.Copy(sum, file); err != nil {
		return ""
	}
	return hex.EncodeToString(sum.Sum(nil))
}
