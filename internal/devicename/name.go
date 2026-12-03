// Package devicename turns a device's model code into the phone name a
// person would recognise: "Samsung SM-A546E" into "Galaxy A54 5G". The codes
// and names come from Google Play's public supported-devices list, trimmed to
// a code→name table and embedded gzipped.
package devicename

import (
	"bufio"
	"bytes"
	"compress/gzip"
	_ "embed"
	"strings"
	"sync"
)

//go:embed devices.tsv.gz
var dataset []byte

var (
	once  sync.Once
	names map[string]string
)

func load() {
	names = make(map[string]string)
	gz, err := gzip.NewReader(bytes.NewReader(dataset))
	if err != nil {
		return
	}
	defer gz.Close()
	scan := bufio.NewScanner(gz)
	scan.Buffer(make([]byte, 0, 64<<10), 1<<20)
	for scan.Scan() {
		if code, name, ok := strings.Cut(scan.Text(), "\t"); ok {
			names[code] = name
		}
	}
}

// Name is the marketing name for a stored device model string, or "" when
// none is known. The stored string is "Brand code" (e.g. "Samsung SM-A546E",
// "Xiaomi Redmi 8"), so the brand is dropped to find the code; a string that
// is itself a code is looked up whole. "" leaves the caller showing the code.
func Name(model string) string {
	once.Do(load)
	if name, ok := names[model]; ok {
		return name
	}
	if _, code, ok := strings.Cut(model, " "); ok {
		return names[code]
	}
	return ""
}
