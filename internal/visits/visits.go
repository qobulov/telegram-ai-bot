// Package visits records where users open the bot's Mini Apps and games
// from: the address and, when the IP databases know it, its town, region,
// country and provider. Every app calls Recorder.See once it knows who is
// asking, so that one user's place is known whichever app they open.
package visits

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"telegram-ai-bot/internal/geoip"
	"telegram-ai-bot/internal/storage"
)

// Store keeps the addresses users came from.
type Store interface {
	SeeUserIP(ctx context.Context, userID int64, p storage.UserIP) error
}

// Locate tells where an address is.
type Locate func(ip net.IP) (geoip.Location, bool)

// recordEvery is how often one user's same address is written: the
// database moves last_seen at most once an hour too, and a game sends a
// request a tap.
const recordEvery = time.Hour

// keepSeen is how many user and address pairs are remembered before the
// old ones are let go.
const keepSeen = 10_000

type seenKey struct {
	userID int64
	ip     string
}

// Recorder records visits. A nil Recorder records nothing.
type Recorder struct {
	store  Store
	locate Locate
	logger *slog.Logger
	now    func() time.Time

	mu   sync.Mutex
	seen map[seenKey]time.Time
}

// New records into store, locating addresses with locate when it is not
// nil.
func New(store Store, locate Locate, logger *slog.Logger) *Recorder {
	if logger == nil {
		logger = slog.Default()
	}
	return &Recorder{store: store, locate: locate, logger: logger, now: time.Now, seen: map[seenKey]time.Time{}}
}

// See records that userID made req. Private and local addresses are not
// theirs on the internet and are skipped; a failure costs a log line only.
func (r *Recorder) See(ctx context.Context, userID int64, req *http.Request) {
	if r == nil || userID <= 0 {
		return
	}
	ip := ClientIP(req)
	if ip == nil || ip.IsPrivate() || ip.IsLoopback() || ip.IsUnspecified() || ip.IsLinkLocalUnicast() {
		return
	}
	if !r.due(seenKey{userID, ip.String()}) {
		return
	}
	seen := storage.UserIP{IP: ip.String()}
	if r.locate != nil {
		if loc, ok := r.locate(ip); ok {
			seen = located(seen.IP, loc)
		}
	}
	if err := r.store.SeeUserIP(ctx, userID, seen); err != nil {
		r.logger.Error("could not record a user's address", "user_id", userID, "error", err)
	}
}

// due reports whether key was not written within recordEvery, and notes it
// written now.
func (r *Recorder) due(key seenKey) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.now()
	if at, ok := r.seen[key]; ok && now.Sub(at) < recordEvery {
		return false
	}
	if len(r.seen) >= keepSeen {
		for k, at := range r.seen {
			if now.Sub(at) >= recordEvery {
				delete(r.seen, k)
			}
		}
	}
	r.seen[key] = now
	return true
}

// ClientIP is the address req came from. Behind Render's proxy, which
// Cloudflare fronts, the user's is the one Cloudflare names, or else the
// first X-Forwarded-For names; without a proxy it is the connection's. A
// user can forge the headers, which only misplaces them.
func ClientIP(req *http.Request) net.IP {
	for _, header := range []string{"CF-Connecting-IP", "True-Client-IP"} {
		if ip := net.ParseIP(strings.TrimSpace(req.Header.Get(header))); ip != nil {
			return ip
		}
	}
	if forwarded := req.Header.Get("X-Forwarded-For"); forwarded != "" {
		first, _, _ := strings.Cut(forwarded, ",")
		if ip := net.ParseIP(strings.TrimSpace(first)); ip != nil {
			return ip
		}
	}
	host, _, err := net.SplitHostPort(req.RemoteAddr)
	if err != nil {
		host = req.RemoteAddr
	}
	return net.ParseIP(host)
}

func located(ip string, loc geoip.Location) storage.UserIP {
	return storage.UserIP{IP: ip, Located: true, City: loc.City, Region: loc.Region, Country: loc.Country,
		CountryCode: loc.CountryCode, Continent: loc.Continent, Latitude: loc.Latitude, Longitude: loc.Longitude,
		ASN: int64(loc.ASN), ISP: loc.ISP}
}
