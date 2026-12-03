// Package geoip finds where an IP address is, from DB-IP's free IP to City
// Lite and IP to ASN Lite databases (CC BY 4.0, https://db-ip.com), which
// it downloads when it starts.
package geoip

import (
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"github.com/oschwald/maxminddb-golang"
)

// Location is what the databases tell of an address; fields they leave out
// are empty.
type Location struct {
	City, Region, Country, CountryCode, Continent string
	Latitude, Longitude                           float64
	ASN                                           uint
	ISP                                           string
}

// DownloadURL is where DB-IP's monthly lite databases are, by name and
// month (2026-12); tests point it elsewhere.
var DownloadURL = "https://download.db-ip.com/free/%s-%s.mmdb.gz"

// Locator looks addresses up once its databases are in; until then, and if
// they never come, it finds nothing.
type Locator struct {
	city, asn atomic.Pointer[maxminddb.Reader]
	loaded    chan struct{}
}

// Loaded is closed once Load has tried every database, loaded or not;
// a Locator from Open is loaded from the start.
func (l *Locator) Loaded() <-chan struct{} {
	if l.loaded == nil {
		done := make(chan struct{})
		close(done)
		return done
	}
	return l.loaded
}

// Load returns a Locator and fetches its databases into dir in the
// background: this month's, or last month's while this month's is not out.
func Load(ctx context.Context, client *http.Client, dir string, now time.Time, logger *slog.Logger) *Locator {
	l := &Locator{loaded: make(chan struct{})}
	go func() {
		defer close(l.loaded)
		for _, db := range []struct {
			name string
			into *atomic.Pointer[maxminddb.Reader]
		}{{"dbip-asn-lite", &l.asn}, {"dbip-city-lite", &l.city}} {
			reader, err := fetch(ctx, client, dir, db.name, now)
			if err != nil {
				logger.Error("could not load an IP database", "database", db.name, "error", err)
				continue
			}
			db.into.Store(reader)
		}
	}()
	return l
}

// Open returns a Locator of databases already on disk; "" skips one.
func Open(cityPath, asnPath string) (*Locator, error) {
	l := &Locator{}
	for _, db := range []struct {
		path string
		into *atomic.Pointer[maxminddb.Reader]
	}{{cityPath, &l.city}, {asnPath, &l.asn}} {
		if db.path == "" {
			continue
		}
		reader, err := maxminddb.Open(db.path)
		if err != nil {
			return nil, fmt.Errorf("geoip: open %s: %w", db.path, err)
		}
		db.into.Store(reader)
	}
	return l, nil
}

func fetch(ctx context.Context, client *http.Client, dir, name string, now time.Time) (*maxminddb.Reader, error) {
	var last error
	for _, month := range []time.Time{now, now.AddDate(0, -1, 0)} {
		path := filepath.Join(dir, name+"-"+month.Format("2006-01")+".mmdb")
		if _, err := os.Stat(path); err != nil {
			if last = download(ctx, client, fmt.Sprintf(DownloadURL, name, month.Format("2006-01")), path); last != nil {
				continue
			}
		}
		return maxminddb.Open(path)
	}
	return nil, last
}

func download(ctx context.Context, client *http.Client, url, path string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("geoip: download %s: %w", url, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("geoip: download %s: status %d", url, resp.StatusCode)
	}
	unzipped, err := gzip.NewReader(resp.Body)
	if err != nil {
		return fmt.Errorf("geoip: unzip %s: %w", url, err)
	}
	part := path + ".part"
	file, err := os.Create(part)
	if err != nil {
		return err
	}
	if _, err := io.Copy(file, unzipped); err != nil {
		file.Close()
		os.Remove(part)
		return fmt.Errorf("geoip: save %s: %w", url, err)
	}
	if err := file.Close(); err != nil {
		os.Remove(part)
		return err
	}
	return os.Rename(part, path)
}

type cityRecord struct {
	City struct {
		Names map[string]string `maxminddb:"names"`
	} `maxminddb:"city"`
	Subdivisions []struct {
		Names map[string]string `maxminddb:"names"`
	} `maxminddb:"subdivisions"`
	Country struct {
		ISOCode string            `maxminddb:"iso_code"`
		Names   map[string]string `maxminddb:"names"`
	} `maxminddb:"country"`
	Continent struct {
		Names map[string]string `maxminddb:"names"`
	} `maxminddb:"continent"`
	Location struct {
		Latitude  float64 `maxminddb:"latitude"`
		Longitude float64 `maxminddb:"longitude"`
	} `maxminddb:"location"`
}

type asnRecord struct {
	Number uint   `maxminddb:"autonomous_system_number"`
	Org    string `maxminddb:"autonomous_system_organization"`
}

// Lookup tells where ip is; ok is false when no database knows it.
func (l *Locator) Lookup(ip net.IP) (loc Location, ok bool) {
	if l == nil || ip == nil {
		return Location{}, false
	}
	if reader := l.city.Load(); reader != nil {
		var r cityRecord
		if err := reader.Lookup(ip, &r); err == nil && r.Country.ISOCode != "" {
			ok = true
			loc.City, loc.Country, loc.CountryCode = r.City.Names["en"], r.Country.Names["en"], r.Country.ISOCode
			loc.Continent, loc.Latitude, loc.Longitude = r.Continent.Names["en"], r.Location.Latitude, r.Location.Longitude
			if len(r.Subdivisions) > 0 {
				loc.Region = r.Subdivisions[0].Names["en"]
			}
		}
	}
	if reader := l.asn.Load(); reader != nil {
		var r asnRecord
		if err := reader.Lookup(ip, &r); err == nil && r.Number != 0 {
			ok = true
			loc.ASN, loc.ISP = r.Number, r.Org
		}
	}
	return loc, ok
}
