package cards

import (
	"context"
	"net"
	"net/http"
	"strings"

	"telegram-ai-bot/internal/geoip"
	"telegram-ai-bot/internal/storage"
)

// clientIP is the address the request came from. Behind Render's proxy,
// which Cloudflare fronts, the player's is the one Cloudflare names, or
// else the first X-Forwarded-For names; without a proxy it is the
// connection's. A player can forge the headers, which only misplaces them.
func clientIP(r *http.Request) net.IP {
	for _, header := range []string{"CF-Connecting-IP", "True-Client-IP"} {
		if ip := net.ParseIP(strings.TrimSpace(r.Header.Get(header))); ip != nil {
			return ip
		}
	}
	if forwarded := r.Header.Get("X-Forwarded-For"); forwarded != "" {
		first, _, _ := strings.Cut(forwarded, ",")
		if ip := net.ParseIP(strings.TrimSpace(first)); ip != nil {
			return ip
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	return net.ParseIP(host)
}

// seeAddress records the address the player opened the app from and where
// it is, for their profile. Private and local addresses are not theirs on
// the internet, so they are skipped; a failure costs nothing but a log line.
func (h *handler) seeAddress(ctx context.Context, userID int64, r *http.Request) {
	ip := clientIP(r)
	if ip == nil || ip.IsPrivate() || ip.IsLoopback() || ip.IsUnspecified() || ip.IsLinkLocalUnicast() {
		return
	}
	seen := storage.PlayerIP{IP: ip.String()}
	if h.Locate != nil {
		if loc, ok := h.Locate(ip); ok {
			seen = playerIP(seen.IP, loc)
		}
	}
	if err := h.Store.SeeCardPlayerIP(ctx, userID, seen); err != nil {
		h.Logger.Error("could not record a player's address", "user_id", userID, "error", err)
	}
}

func playerIP(ip string, loc geoip.Location) storage.PlayerIP {
	return storage.PlayerIP{IP: ip, Located: true, City: loc.City, Region: loc.Region, Country: loc.Country,
		CountryCode: loc.CountryCode, Continent: loc.Continent, Latitude: loc.Latitude, Longitude: loc.Longitude,
		ASN: int64(loc.ASN), ISP: loc.ISP}
}
