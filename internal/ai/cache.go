package ai

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Gemini's explicit cache of a request's system prompt and tools, as the
// owners asked on 2026-11-24 to pay less for input: every turn sends the
// same ~13.5k tokens of persona and tool definitions, and Gemini's implicit
// cache, which needs requests close together, hit none of them in
// production. A cached token costs a tenth of an uncached one, and a cache
// is paid for by the hour, so one is made only for a prompt asked for twice
// within cacheWarmup: a quiet hour makes none.
const (
	// cacheTTL is how long a cache lives; it is used until cacheMargin
	// before it ends, then made anew if still asked for.
	cacheTTL    = time.Hour
	cacheMargin = 5 * time.Minute
	// cacheWarmup is how soon a prompt must be asked for again to be cached.
	cacheWarmup = 10 * time.Minute
	// cacheBackoff is how long a prompt whose cache could not be made or
	// used goes uncached.
	cacheBackoff = 10 * time.Minute
	// cacheCreateTimeout bounds making a cache, which the turn waits for.
	cacheCreateTimeout = 8 * time.Second
	// cacheMinChars is the shortest prompt worth a cache: Gemini caches no
	// fewer than 1024 tokens, and a short one saves too little.
	cacheMinChars = 8000
	// cacheListTimeout bounds asking Gemini for the caches already made,
	// which a turn without a cache of its own waits for.
	cacheListTimeout = 2 * time.Second
	// cacheListFor is how long that list is used before it is asked for
	// again, so a busy instance asks at most once a minute.
	cacheListFor = time.Minute
)

// promptCache keeps the caches made, by the hash of model, system prompt
// and tools. It is safe for concurrent use.
type promptCache struct {
	base   string // the native API, as https://.../v1beta
	key    string
	client *http.Client
	now    func() time.Time
	logger *slog.Logger

	mu      sync.Mutex
	entries map[string]*cacheEntry
	// listed is the caches Gemini last listed, at listedAt; nil when the
	// list could not be had.
	listed   []listedCache
	listedAt time.Time
}

type cacheEntry struct {
	name     string    // "cachedContents/...", "" until made
	expires  time.Time // when name stops being used
	lastSeen time.Time
	failed   time.Time // when a failure stops holding it back
}

// listedCache is a cache as Gemini lists it. DisplayName is the cacheKey
// it was made for, so a cache another instance made is found by it.
type listedCache struct {
	Name        string    `json:"name"`
	Model       string    `json:"model"`
	DisplayName string    `json:"displayName"`
	ExpireTime  time.Time `json:"expireTime"`
}

// newPromptCache is a cache for a Gemini OpenAI-compatible base URL, nil
// for any other provider's.
func newPromptCache(baseURL, key string, client *http.Client, now func() time.Time) *promptCache {
	base, ok := strings.CutSuffix(baseURL, "/openai")
	if !ok || !strings.Contains(base, "generativelanguage.googleapis.com") {
		return nil
	}
	return &promptCache{base: base, key: key, client: client, now: now, entries: map[string]*cacheEntry{}}
}

// cacheKey identifies what a cache holds.
func cacheKey(model, system string, tools []ToolDefinition) string {
	h := sha256.New()
	tb, _ := json.Marshal(tools)
	fmt.Fprintf(h, "%s\x00%s\x00", model, system)
	h.Write(tb)
	return hex.EncodeToString(h.Sum(nil))
}

// name is the cache to use for system and tools with model: this instance's
// own, else one another instance made, else one made now when the prompt
// was asked for within cacheWarmup; "" to send it uncached. Vercel runs
// many short-lived instances, and each used to make its own cache even
// when another's was still live.
func (p *promptCache) name(ctx context.Context, model, system string, tools []ToolDefinition) (string, string) {
	if len(system) < cacheMinChars || len(tools) == 0 {
		return "", ""
	}
	key := cacheKey(model, system, tools)
	now := p.now()
	p.mu.Lock()
	e := p.entries[key]
	if e == nil {
		e = &cacheEntry{}
		p.entries[key] = e
	}
	seen := e.lastSeen
	e.lastSeen = now
	switch {
	case e.name != "" && now.Before(e.expires):
		name := e.name
		p.mu.Unlock()
		return key, name
	case now.Before(e.failed):
		p.mu.Unlock()
		return key, ""
	}
	p.mu.Unlock()

	if name := p.madeElsewhere(ctx, e, key, model); name != "" {
		return key, name
	}
	if seen.IsZero() || now.Sub(seen) > cacheWarmup {
		return key, ""
	}
	return key, p.makeCache(ctx, e, model, system, tools)
}

// madeElsewhere is the live cache of key for model that Gemini lists, kept
// in e; "" when there is none or the list could not be had, which leaves
// the prompt to the warmup and the making of its own cache.
func (p *promptCache) madeElsewhere(ctx context.Context, e *cacheEntry, key, model string) string {
	listed := p.caches(ctx)
	now := p.now()
	var found listedCache
	for _, c := range listed {
		live := c.ExpireTime.After(now.Add(cacheMargin))
		if c.DisplayName == key && c.Model == "models/"+model && live && c.ExpireTime.After(found.ExpireTime) {
			found = c
		}
	}
	if found.Name == "" {
		return ""
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	e.name, e.expires = found.Name, found.ExpireTime.Add(-cacheMargin)
	return found.Name
}

// caches is the caches Gemini lists, asked for at most once per
// cacheListFor. A list that failed is not asked for again within it
// either, so a turn does not wait on a failing list every time.
func (p *promptCache) caches(ctx context.Context) []listedCache {
	now := p.now()
	p.mu.Lock()
	if !p.listedAt.IsZero() && now.Sub(p.listedAt) < cacheListFor {
		listed := p.listed
		p.mu.Unlock()
		return listed
	}
	p.mu.Unlock()

	listed, err := p.list(ctx)
	if err != nil {
		p.log().Warn("could not list the prompt caches", "error", err)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.listed, p.listedAt = listed, now
	return listed
}

// makeCache makes the cache of system and tools for model and keeps it in e;
// "" when it could not be made, which holds the prompt back for
// cacheBackoff.
func (p *promptCache) makeCache(ctx context.Context, e *cacheEntry, model, system string, tools []ToolDefinition) string {
	now := p.now()
	start := time.Now()
	name, err := p.create(ctx, model, system, tools)
	p.logCreate(model, time.Since(start), err)
	p.mu.Lock()
	defer p.mu.Unlock()
	if err != nil {
		p.log().Warn("could not make the prompt cache; sending prompts whole", "model", model, "error", err)
		e.failed = now.Add(cacheBackoff)
		return ""
	}
	p.log().Info("prompt cache made", "model", model, "name", name)
	e.name, e.expires = name, now.Add(cacheTTL-cacheMargin)
	return name
}

// logCreate records how long making a cache took and whether it worked, at
// info for every outcome, so the time a turn waits on it can be measured
// before deciding whether to make caches without waiting. It is timed by
// the wall clock, not p.now, which tests hold still.
func (p *promptCache) logCreate(model string, took time.Duration, err error) {
	outcome := "made"
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		outcome = "timeout"
	case err != nil:
		outcome = "failed"
	}
	p.log().Info("prompt cache create", "model", model, "outcome", outcome, "ms", took.Milliseconds())
}

func (p *promptCache) log() *slog.Logger {
	if p.logger == nil {
		return slog.Default()
	}
	return p.logger
}

// drop forgets key's cache, which the provider refused, and holds the
// prompt back from caching for cacheBackoff.
func (p *promptCache) drop(key string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if e := p.entries[key]; e != nil {
		e.name, e.failed = "", p.now().Add(cacheBackoff)
	}
}

// create makes a cache of system and tools for model, named by its
// cacheKey for other instances to find.
func (p *promptCache) create(ctx context.Context, model, system string, tools []ToolDefinition) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, cacheCreateTimeout)
	defer cancel()
	decls := make([]map[string]any, len(tools))
	for i, t := range tools {
		params := t.Function.Parameters
		if len(params) == 0 {
			params = json.RawMessage(`{"type":"object"}`)
		}
		decls[i] = map[string]any{"name": t.Function.Name, "description": t.Function.Description, "parametersJsonSchema": params}
	}
	body, err := json.Marshal(map[string]any{
		"model":             "models/" + model,
		"displayName":       cacheKey(model, system, tools),
		"systemInstruction": map[string]any{"parts": []any{map[string]any{"text": system}}},
		"tools":             []any{map[string]any{"functionDeclarations": decls}},
		"ttl":               fmt.Sprintf("%ds", int(cacheTTL.Seconds())),
	})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.base+"/cachedContents", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	raw, err := p.send(req)
	if err != nil {
		return "", err
	}
	var made struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(raw, &made); err != nil || made.Name == "" {
		return "", errors.New("ai: the cache made has no name")
	}
	return made.Name, nil
}

// list asks Gemini for every cache made with the key, page by page.
func (p *promptCache) list(ctx context.Context) ([]listedCache, error) {
	ctx, cancel := context.WithTimeout(ctx, cacheListTimeout)
	defer cancel()
	var all []listedCache
	token := ""
	for {
		var page struct {
			CachedContents []listedCache `json:"cachedContents"`
			NextPageToken  string        `json:"nextPageToken"`
		}
		if err := p.get(ctx, token, &page); err != nil {
			return nil, err
		}
		all = append(all, page.CachedContents...)
		if page.NextPageToken == "" {
			return all, nil
		}
		token = page.NextPageToken
	}
}

// get reads one page of the list of caches, the first for token "", into
// page.
func (p *promptCache) get(ctx context.Context, token string, page any) error {
	query := url.Values{"pageSize": {"100"}}
	if token != "" {
		query.Set("pageToken", token)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.base+"/cachedContents?"+query.Encode(), nil)
	if err != nil {
		return err
	}
	raw, err := p.send(req)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, page)
}

// send makes req to Gemini's cache service and reads its answer.
func (p *promptCache) send(req *http.Request) ([]byte, error) {
	req.Header.Set("x-goog-api-key", p.key)
	resp, err := p.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if resp.StatusCode != http.StatusOK {
		return nil, statusError(resp, raw)
	}
	return raw, nil
}

// cachedPayload is payload sent with cache name: without the system prompt
// and the tools, which the cache holds.
type cachedPayload struct {
	chatRequest
	ExtraBody map[string]any `json:"extra_body"`
}

func withCache(payload chatRequest, name string) cachedPayload {
	payload.Messages = payload.Messages[1:]
	payload.Tools = nil
	return cachedPayload{chatRequest: payload, ExtraBody: map[string]any{"google": map[string]any{"cached_content": name}}}
}

// isCacheRefused reports a request the provider refused for its cache: a
// 4xx other than a rate limit, as for a cache gone or not this model's.
func isCacheRefused(err error) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.Status >= 400 && apiErr.Status < 500 && apiErr.Status != http.StatusTooManyRequests
}
