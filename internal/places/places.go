// Package places tells the town and region a point is in, from GeoNames
// data built into the binary, so that no coordinates leave the server.
package places

import (
	"bufio"
	"bytes"
	"compress/gzip"
	_ "embed"
	"math"
	"strconv"
	"strings"
	"sync"
)

//go:embed places.tsv.gz
var placesData []byte

//go:embed regions.tsv
var regionsData string

// Place is where a point is: its town, region and ISO country code.
type Place struct {
	City, Region, CountryCode string
}

type place struct {
	lat, lon float64
	town     bool
	name     string
	region   string
}

var (
	once    sync.Once
	all     []place
	regions map[string]string
)

// townRange is how far a town may be to name a point; farther, the
// nearest village names it.
const townRange = 30.0

// placeRange is how far the nearest place may be for a point to be placed
// at all: farther, it is at sea or in a desert.
const placeRange = 150.0

// Of tells where the point lat, lon is; ok is false when it is far from
// any place known.
func Of(lat, lon float64) (Place, bool) {
	once.Do(load)
	var town, any place
	townKm, anyKm := math.Inf(1), math.Inf(1)
	for _, p := range all {
		km := distance(lat, lon, p.lat, p.lon)
		if km < anyKm {
			any, anyKm = p, km
		}
		if p.town && km < townKm {
			town, townKm = p, km
		}
	}
	if anyKm > placeRange {
		return Place{}, false
	}
	named := any
	if townKm <= townRange {
		named = town
	}
	code, _, _ := strings.Cut(any.region, ".")
	return Place{City: named.name, Region: regions[any.region], CountryCode: code}, true
}

// distance is roughly how many kilometres apart two points are; close
// enough to pick the nearest place.
func distance(lat1, lon1, lat2, lon2 float64) float64 {
	const radians, earth = math.Pi / 180, 6371.0
	x := (lon2 - lon1) * radians * math.Cos((lat1+lat2)/2*radians)
	y := (lat2 - lat1) * radians
	return earth * math.Hypot(x, y)
}

func load() {
	regions = map[string]string{}
	for _, line := range strings.Split(regionsData, "\n") {
		if code, name, ok := strings.Cut(line, "\t"); ok {
			regions[code] = name
		}
	}
	reader, err := gzip.NewReader(bytes.NewReader(placesData))
	if err != nil {
		return
	}
	scanner := bufio.NewScanner(reader)
	for scanner.Scan() {
		f := strings.Split(scanner.Text(), "\t")
		if len(f) != 5 {
			continue
		}
		lat, err1 := strconv.ParseFloat(f[0], 64)
		lon, err2 := strconv.ParseFloat(f[1], 64)
		if err1 != nil || err2 != nil {
			continue
		}
		all = append(all, place{lat: lat, lon: lon, town: f[2] == "c", name: f[3], region: f[4]})
	}
}
