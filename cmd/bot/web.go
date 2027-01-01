package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"telegram-ai-bot/serverless"
)

// runWeb serves the webhook, the Mini Apps' endpoints and the pages in
// public/ on $PORT, as Vercel did, for a container host that wakes on a
// request (Render's free web service, since Vercel's free plan was paused on
// 2026-12-01 for its edge requests). The daily cleanup is called from
// outside, as Vercel Cron did, since a sleeping instance runs no timer.
func runWeb(ctx context.Context) error {
	port := strings.TrimSpace(os.Getenv("PORT"))
	if port == "" {
		port = "8000"
	}
	server := &http.Server{
		Addr:              ":" + port,
		Handler:           webMux("public"),
		ReadHeaderTimeout: 10 * time.Second,
	}
	// ListenAndServe returns as soon as Shutdown is called, so the requests
	// under way are waited for here. Cloud Run kills the process 10 s after
	// asking it to stop.
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 9*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
	}()
	slog.Info("serving", "port", port)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	<-stopped
	return nil
}

// webMux routes the functions' paths to their handlers and every other path
// to the files under dir, with the cache headers vercel.json gave them.
func webMux(dir string) http.Handler {
	mux := http.NewServeMux()
	for path, handler := range serverless.Routes {
		mux.Handle(path, handler)
	}
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	files := http.FileServer(http.Dir(dir))
	packed := &packedFiles{dir: dir}
	// The card art is three quarters of all that is sent, more than a free
	// host gives, so with ART_URL set it is fetched from there: a copy of
	// public/kartalar/art on a host that does not count it.
	artURL := strings.TrimSuffix(strings.TrimSpace(os.Getenv("ART_URL")), "/")
	mux.Handle("/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if artURL != "" && strings.HasPrefix(r.URL.Path, "/kartalar/art/") {
			w.Header().Set("Cache-Control", "public, max-age=86400")
			http.Redirect(w, r, artURL+r.URL.EscapedPath(), http.StatusFound)
			return
		}
		if cache := cacheControl(r.URL.Path); cache != "" {
			w.Header().Set("Cache-Control", cache)
		}
		if packed.serve(w, r) {
			return
		}
		files.ServeHTTP(w, r)
	}))
	return mux
}

// packedFiles serves the scripts and styles under dir compressed, a third
// of their size, each packed once: they do not change while the bot runs.
type packedFiles struct {
	dir  string
	kept sync.Map // path to *packedFile
}

type packedFile struct {
	body    []byte
	changed time.Time
}

// serve answers a request for a script or a style from a browser that takes
// gzip, and reports whether it did.
func (p *packedFiles) serve(w http.ResponseWriter, r *http.Request) bool {
	name := path.Clean("/" + r.URL.Path)
	if ext := path.Ext(name); ext != ".js" && ext != ".css" || !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		return false
	}
	kept, ok := p.kept.Load(name)
	if !ok {
		file, err := pack(filepath.Join(p.dir, filepath.FromSlash(name)))
		if err != nil {
			return false // the plain server says what is wrong
		}
		kept, _ = p.kept.LoadOrStore(name, file)
	}
	file := kept.(*packedFile)
	w.Header().Set("Vary", "Accept-Encoding")
	w.Header().Set("Content-Encoding", "gzip")
	http.ServeContent(w, r, name, file.changed, bytes.NewReader(file.body))
	return true
}

func pack(name string) (*packedFile, error) {
	info, err := os.Stat(name)
	if err != nil {
		return nil, err
	}
	plain, err := os.ReadFile(name)
	if err != nil {
		return nil, err
	}
	var body bytes.Buffer
	z, err := gzip.NewWriterLevel(&body, gzip.BestCompression)
	if err != nil {
		return nil, err
	}
	if _, err := z.Write(plain); err != nil {
		return nil, err
	}
	if err := z.Close(); err != nil {
		return nil, err
	}
	return &packedFile{body: body.Bytes(), changed: info.ModTime()}, nil
}

// cacheControl is vercel.json's header for name: a month for card art, a
// day for the scripts and styles whose URLs carry their version.
func cacheControl(name string) string {
	switch {
	case strings.HasPrefix(name, "/kartalar/art/"):
		return "public, max-age=2592000, stale-while-revalidate=86400"
	case strings.HasPrefix(name, "/kartalar/") || strings.HasPrefix(name, "/game/"):
		if strings.HasSuffix(name, ".js") || strings.HasSuffix(name, ".css") {
			return "public, max-age=86400, stale-while-revalidate=3600"
		}
	}
	return ""
}
