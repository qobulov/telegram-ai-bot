package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"strings"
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
	mux.Handle("/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if cache := cacheControl(r.URL.Path); cache != "" {
			w.Header().Set("Cache-Control", cache)
		}
		files.ServeHTTP(w, r)
	}))
	return mux
}

// cacheControl is vercel.json's header for path: a month for card art, a
// day for the scripts and styles whose URLs carry their version.
func cacheControl(path string) string {
	switch {
	case strings.HasPrefix(path, "/kartalar/art/"):
		return "public, max-age=2592000, stale-while-revalidate=86400"
	case strings.HasPrefix(path, "/kartalar/") || strings.HasPrefix(path, "/game/"):
		if strings.HasSuffix(path, ".js") || strings.HasSuffix(path, ".css") {
			return "public, max-age=86400, stale-while-revalidate=3600"
		}
	}
	return ""
}
