package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// geminiFake is Gemini's cache service and chat endpoint: it makes caches
// and lists them, fails the list when listFails is set, and refuses a chat
// with a cache when refuse is set.
type geminiFake struct {
	mu        sync.Mutex
	now       func() time.Time
	made      []map[string]any
	expires   []time.Time
	lists     int
	listFails bool
	chats     []map[string]any
	refuse    bool
	headers   []http.Header
}

func (g *geminiFake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	defer g.mu.Unlock()
	var body map[string]any
	raw, _ := io.ReadAll(r.Body)
	_ = json.Unmarshal(raw, &body)
	switch r.URL.Path {
	case "/v1beta/cachedContents":
		if r.Method == http.MethodGet {
			g.list(w, r.URL.Query().Get("pageToken"))
			return
		}
		g.made = append(g.made, body)
		g.expires = append(g.expires, g.now().Add(cacheTTL))
		g.headers = append(g.headers, r.Header.Clone())
		fmt.Fprintf(w, `{"name":"cachedContents/c%d"}`, len(g.made))
	case "/v1beta/openai/chat/completions":
		g.chats = append(g.chats, body)
		if _, cached := body["extra_body"]; cached && g.refuse {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"error":{"message":"CachedContent not found"}}`)
			return
		}
		_, _ = io.WriteString(w, plainReply)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

// list answers a GET of the caches with those made, one to a page, so
// that the client must follow nextPageToken; a token is the next index.
func (g *geminiFake) list(w http.ResponseWriter, token string) {
	g.lists++
	if g.listFails {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	i, _ := strconv.Atoi(token)
	page := map[string]any{}
	if i < len(g.made) {
		page["cachedContents"] = []map[string]any{{
			"name": fmt.Sprintf("cachedContents/c%d", i+1), "model": g.made[i]["model"],
			"displayName": g.made[i]["displayName"], "expireTime": g.expires[i].Format(time.RFC3339),
		}}
	}
	if i+1 < len(g.made) {
		page["nextPageToken"] = strconv.Itoa(i + 1)
	}
	_ = json.NewEncoder(w).Encode(page)
}

func cachedClient(t *testing.T) (*Client, *geminiFake, *time.Time) {
	t.Helper()
	now := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)
	fake := &geminiFake{now: func() time.Time { return now }}
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	return clientOn(server.URL, &now), fake, &now
}

// clientOn is a client of the fake Gemini at serverURL, as another
// instance would be, on the clock now.
func clientOn(serverURL string, now *time.Time) *Client {
	c := NewClient(Options{BaseURL: serverURL + "/v1beta/openai", APIKey: testAPIKey, Model: "gemini-test", FallbackModels: []string{"gemini-other"}, MaxAttempts: 1})
	c.now = func() time.Time { return *now }
	c.cache = &promptCache{base: serverURL + "/v1beta", key: testAPIKey, client: http.DefaultClient, now: c.now, entries: map[string]*cacheEntry{}}
	return c
}

func cachedRequest(system string) Request {
	return Request{
		Messages: []Message{{Role: RoleSystem, Content: system}, {Role: RoleUser, Content: "salom"}},
		Tools:    []ToolDefinition{{Type: "function", Function: FunctionDefinition{Name: "get_weather", Description: "weather", Parameters: json.RawMessage(`{"type":"object"}`)}}},
	}
}

// A prompt is cached the second time it is asked for within cacheWarmup and
// used until its cache ends; the request then goes without its system
// prompt and tools, naming the cache.
func TestPromptCacheIsMadeOnTheSecondAsk(t *testing.T) {
	c, fake, now := cachedClient(t)
	system := strings.Repeat("persona ", 2000)
	for i := range 3 {
		if _, err := c.Complete(context.Background(), cachedRequest(system)); err != nil {
			t.Fatalf("ask %d: %v", i, err)
		}
		*now = now.Add(time.Minute)
	}
	if len(fake.made) != 1 || fake.headers[0].Get("x-goog-api-key") != testAPIKey {
		t.Fatalf("caches made = %d", len(fake.made))
	}
	key := cacheKey("gemini-test", system, cachedRequest(system).Tools)
	if made := fake.made[0]; made["model"] != "models/gemini-test" || made["ttl"] != "3600s" || made["displayName"] != key {
		t.Errorf("cache = %v", made)
	}
	if _, cached := fake.chats[0]["extra_body"]; cached || len(fake.chats[0]["messages"].([]any)) != 2 || fake.chats[0]["tools"] == nil {
		t.Errorf("first ask = %v, want it whole", fake.chats[0])
	}
	for _, chat := range fake.chats[1:] {
		extra, _ := chat["extra_body"].(map[string]any)
		google, _ := extra["google"].(map[string]any)
		messages := chat["messages"].([]any)
		if google["cached_content"] != "cachedContents/c1" || chat["tools"] != nil || len(messages) != 1 || messages[0].(map[string]any)["role"] != RoleUser {
			t.Errorf("cached ask = %v", chat)
		}
	}

	*now = now.Add(cacheTTL)
	if _, err := c.Complete(context.Background(), cachedRequest(system)); err != nil {
		t.Fatal(err)
	}
	if len(fake.made) != 1 {
		t.Errorf("a prompt asked for after an hour's silence made a cache")
	}
}

// A cache the provider refuses is dropped and the request sent whole; a
// short prompt, one that forbids tools, and a fallback model go whole.
func TestPromptCacheFallsBackWhole(t *testing.T) {
	c, fake, now := cachedClient(t)
	system := strings.Repeat("persona ", 2000)
	c.Complete(context.Background(), cachedRequest(system))
	fake.refuse = true
	if msg, err := c.Complete(context.Background(), cachedRequest(system)); err != nil || msg.Content != "Salom!" {
		t.Fatalf("a refused cache = %v, %v", msg, err)
	}
	if n := len(fake.chats); n != 3 || fake.chats[2]["extra_body"] != nil {
		t.Fatalf("after the refusal: %d chats, last %v", n, fake.chats[n-1])
	}
	*now = now.Add(time.Minute)
	c.Complete(context.Background(), cachedRequest(system))
	if len(fake.made) != 1 || fake.chats[3]["extra_body"] != nil {
		t.Errorf("a refused prompt was cached again within cacheBackoff")
	}

	c, fake, _ = cachedClient(t)
	short := cachedRequest("short persona")
	forbid := cachedRequest(system)
	forbid.ForbidTools = true
	for range 2 {
		c.Complete(context.Background(), short)
		c.Complete(context.Background(), forbid)
	}
	if len(fake.made) != 0 {
		t.Errorf("caches made for a short prompt or one forbidding tools: %d", len(fake.made))
	}
}

// A cache another instance made for the same prompt is found by its
// displayName, on any page of the list, and used on the first ask without
// the warmup or a cache of its own; one about to end is not.
func TestPromptCacheMadeElsewhereIsUsed(t *testing.T) {
	c, fake, now := cachedClient(t)
	system := strings.Repeat("persona ", 2000)
	for _, prompt := range []string{strings.Repeat("another ", 2000), system} {
		for range 2 {
			c.Complete(context.Background(), cachedRequest(prompt))
		}
	}
	if len(fake.made) != 2 {
		t.Fatalf("caches made = %d", len(fake.made))
	}

	*now = now.Add(time.Minute)
	other := clientOn(strings.TrimSuffix(c.cache.base, "/v1beta"), now)
	if _, err := other.Complete(context.Background(), cachedRequest(system)); err != nil {
		t.Fatal(err)
	}
	extra, _ := fake.chats[4]["extra_body"].(map[string]any)
	google, _ := extra["google"].(map[string]any)
	if google["cached_content"] != "cachedContents/c2" || len(fake.made) != 2 {
		t.Errorf("another instance's first ask named %v, caches made = %d", fake.chats[4]["extra_body"], len(fake.made))
	}
	lists := fake.lists
	other.Complete(context.Background(), cachedRequest(system))
	if fake.lists != lists {
		t.Errorf("the list was asked for again with a cache in hand")
	}

	*now = now.Add(cacheTTL - cacheMargin)
	late := clientOn(strings.TrimSuffix(c.cache.base, "/v1beta"), now)
	late.Complete(context.Background(), cachedRequest(system))
	if n := len(fake.chats); fake.chats[n-1]["extra_body"] != nil {
		t.Errorf("a cache about to end was used: %v", fake.chats[n-1]["extra_body"])
	}
}

// A list that fails leaves the prompt to the warmup, as before: its own
// cache is made on the second ask, and the list is not asked for again
// within cacheListFor.
func TestPromptCacheListFailureMakesItsOwn(t *testing.T) {
	c, fake, _ := cachedClient(t)
	fake.listFails = true
	system := strings.Repeat("persona ", 2000)
	for range 3 {
		c.Complete(context.Background(), cachedRequest(system))
	}
	if len(fake.made) != 1 || fake.chats[1]["extra_body"] == nil {
		t.Errorf("caches made = %d, second ask %v", len(fake.made), fake.chats[1])
	}
	if fake.lists != 1 {
		t.Errorf("lists = %d, want 1 within cacheListFor", fake.lists)
	}
}

// Caching is for Gemini's OpenAI-compatible endpoint only.
func TestPromptCacheOnlyForGemini(t *testing.T) {
	if newPromptCache("https://openrouter.ai/api/v1", "k", http.DefaultClient, time.Now) != nil {
		t.Error("a cache for OpenRouter")
	}
	p := newPromptCache("https://generativelanguage.googleapis.com/v1beta/openai", "k", http.DefaultClient, time.Now)
	if p == nil || p.base != "https://generativelanguage.googleapis.com/v1beta" {
		t.Errorf("Gemini's cache = %+v", p)
	}
}

// Every cache made is logged at info with how long it took and how it
// ended, so the wait a turn has on it can be measured.
func TestPromptCacheCreateIsTimed(t *testing.T) {
	c, _, _ := cachedClient(t)
	var logged bytes.Buffer
	c.cache.logger = slog.New(slog.NewJSONHandler(&logged, nil))
	system := strings.Repeat("persona ", 2000)
	for range 2 {
		c.Complete(context.Background(), cachedRequest(system))
	}
	created := createLogs(t, &logged)
	if len(created) != 1 || created[0]["outcome"] != "made" || created[0]["level"] != "INFO" || created[0]["model"] != "gemini-test" {
		t.Fatalf("create logs = %v", created)
	}
	if _, ok := created[0]["ms"].(float64); !ok {
		t.Errorf("create log has no ms: %v", created[0])
	}

	for err, want := range map[error]string{
		fmt.Errorf("post: %w", context.DeadlineExceeded): "timeout",
		io.ErrUnexpectedEOF: "failed",
	} {
		logged.Reset()
		c.cache.logCreate("gemini-test", time.Second, err)
		if created := createLogs(t, &logged); len(created) != 1 || created[0]["outcome"] != want || created[0]["ms"] != float64(1000) {
			t.Errorf("%v logged %v, want outcome %s", err, created, want)
		}
	}
}

// createLogs is the "prompt cache create" lines in logged.
func createLogs(t *testing.T, logged *bytes.Buffer) []map[string]any {
	t.Helper()
	var lines []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(logged.String()), "\n") {
		var entry map[string]any
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatalf("log line %q: %v", line, err)
		}
		if entry["msg"] == "prompt cache create" {
			lines = append(lines, entry)
		}
	}
	return lines
}
