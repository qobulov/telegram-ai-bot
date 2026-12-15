// Package visits records where and on what users open the bot's Mini Apps
// and games: the address and, when the IP databases know it, its town,
// region, country, coordinates and provider; and the device, only its
// platform, system and model. Every app calls Recorder.See once it knows
// who is asking, so that it is known whichever app they open.
package visits

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"telegram-ai-bot/internal/geoip"
	"telegram-ai-bot/internal/storage"
)

// Store keeps the addresses and devices users came from.
type Store interface {
	SeeUserIP(ctx context.Context, userID int64, p storage.UserIP) error
	SeeUserDevice(ctx context.Context, userID int64, d storage.UserDevice) error
}

// InstallStore keeps the marks of the Telegram installs users came from; a
// Store that is one keeps them too.
type InstallStore interface {
	SeeUserInstall(ctx context.Context, userID int64, install string) error
}

// NameStore keeps users' names; a Store that is one keeps them too.
type NameStore interface {
	SeeUserName(ctx context.Context, userID int64, n storage.UserName) error
}

// Locate tells where an address is.
type Locate func(ip net.IP) (geoip.Location, bool)

// recordEvery is how often one user's same address or device is written: the
// database moves last_seen at most once an hour too, and a game sends a
// request a tap.
const recordEvery = time.Hour

// keepSeen is how many user and address or device pairs are remembered before the
// old ones are let go.
const keepSeen = 10_000

type seenKey struct {
	userID int64
	// what is the address, or "device " and the platform and model.
	what string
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

// See records that userID made req. A failure costs a log line only.
func (r *Recorder) See(ctx context.Context, userID int64, req *http.Request) {
	if r == nil || userID <= 0 {
		return
	}
	r.seeAddress(ctx, userID, req)
	r.seeDevice(ctx, userID, req)
	r.seeInstall(ctx, userID, req)
}

// headerInstall is the random mark an app keeps in its page's storage and
// sends beside its requests: the same in every account opened in one
// Telegram install, if Telegram shares the storage, and in no other.
const headerInstall = "X-TG-Install"

// installMark is a mark as the apps make it: 32 hex digits.
var installMark = regexp.MustCompile(`^[0-9a-f]{32}$`)

// seeInstall records the install req came from, when it names one.
func (r *Recorder) seeInstall(ctx context.Context, userID int64, req *http.Request) {
	installs, ok := r.store.(InstallStore)
	install := req.Header.Get(headerInstall)
	if !ok || !installMark.MatchString(install) || !r.due(seenKey{userID, "install " + install}) {
		return
	}
	if err := installs.SeeUserInstall(ctx, userID, install); err != nil {
		r.logger.Error("could not record a user's install", "user_id", userID, "error", err)
	}
}

// SeeName records userID's name and username as Telegram gave them to a
// Mini App, so that the owners' list names someone who never wrote in a
// group with the bot. A failure costs a log line only.
func (r *Recorder) SeeName(ctx context.Context, userID int64, n storage.UserName) {
	names, ok := r.storeNames()
	if !ok || userID <= 0 || !r.due(seenKey{userID, "name " + n.FirstName + "\x00" + n.LastName + "\x00" + n.Username}) {
		return
	}
	if err := names.SeeUserName(ctx, userID, n); err != nil {
		r.logger.Error("could not record a user's name", "user_id", userID, "error", err)
	}
}

func (r *Recorder) storeNames() (NameStore, bool) {
	if r == nil {
		return nil, false
	}
	names, ok := r.store.(NameStore)
	return names, ok
}

// seeAddress records where req came from. Private and local addresses are
// not the user's on the internet and are skipped.
func (r *Recorder) seeAddress(ctx context.Context, userID int64, req *http.Request) {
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

// seeDevice records what req came from, when it tells anything.
func (r *Recorder) seeDevice(ctx context.Context, userID int64, req *http.Request) {
	d := Device(req)
	if d.Empty() || !r.due(seenKey{userID, "device " + d.Platform + " " + d.Model}) {
		return
	}
	if err := r.store.SeeUserDevice(ctx, userID, d); err != nil {
		r.logger.Error("could not record a user's device", "user_id", userID, "error", err)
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
	return storage.UserIP{IP: ip, City: loc.City, Region: loc.Region, Country: loc.Country,
		CountryCode: loc.CountryCode, Continent: loc.Continent, Latitude: loc.Latitude, Longitude: loc.Longitude,
		ASN: int64(loc.ASN), ISP: loc.ISP}
}

// Backfiller is the store's side of looking kept addresses up again.
type Backfiller interface {
	UnlocatedIPs(ctx context.Context, limit int) ([]string, error)
	LocateIP(ctx context.Context, p storage.UserIP) error
}

// Backfill looks up the addresses kept without where they are and writes
// it, returning how many it located; those the databases cannot place
// stay as they are.
func Backfill(ctx context.Context, store Backfiller, locate Locate) (int, error) {
	ips, err := store.UnlocatedIPs(ctx, keepSeen)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, ip := range ips {
		loc, _ := locate(net.ParseIP(ip))
		if loc.City == "" && loc.Country == "" {
			continue
		}
		if err := store.LocateIP(ctx, located(ip, loc)); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}
