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

// webRoutes are the Vercel functions' paths and handlers, served by one
// process when the bot runs on a container host instead (bot web).
var webRoutes = map[string]http.HandlerFunc{
	"/api/webhook": serverless.Webhook,
	"/api/cleanup": serverless.Cleanup,
	"/api/stats":   serverless.Stats,
	"/api/me":      serverless.Me,
	"/api/cards":   serverless.Cards,
	"/api/game":    serverless.Game,
	"/api/raid":    serverless.Raid,
	"/api/mafia":   serverless.Mafia,
	"/api/kassa":   serverless.Kassa,
	"/api/farosat": serverless.Farosat,
}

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
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
	}()
	slog.Info("serving", "port", port)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// webMux routes the functions' paths to their handlers and every other path
// to the files under dir, with the cache headers vercel.json gave them.
func webMux(dir string) http.Handler {
	mux := http.NewServeMux()
	for path, handler := range webRoutes {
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
