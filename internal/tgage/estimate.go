// Package tgage approximates when a Telegram account was registered from its
// user ID. Telegram publishes no registration date; IDs only grow roughly
// with time, so this interpolates between known id→date anchors and is a
// guess, not a fact — callers must present it as approximate.
package tgage

import (
	"bufio"
	"bytes"
	_ "embed"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// anchors.tsv is "id<TAB>YYYY-MM-DD" per line, sorted by id: dates at which
// accounts with those IDs were seen to join, from a public dataset.
//
//go:embed anchors.tsv
var raw []byte

type anchor struct {
	id int64
	at time.Time
}

var (
	once    sync.Once
	anchors []anchor
)

func load() {
	scan := bufio.NewScanner(bytes.NewReader(raw))
	for scan.Scan() {
		id, date, ok := strings.Cut(strings.TrimSpace(scan.Text()), "\t")
		if !ok {
			continue
		}
		n, err := strconv.ParseInt(strings.TrimSpace(id), 10, 64)
		if err != nil {
			continue
		}
		at, err := time.Parse("2006-01-02", strings.TrimSpace(date))
		if err != nil {
			continue
		}
		anchors = append(anchors, anchor{n, at})
	}
	sort.Slice(anchors, func(i, j int) bool { return anchors[i].id < anchors[j].id })
}

// Estimate is roughly when the account behind userID was registered, found by
// interpolating between the surrounding anchors. ok is false when the id lies
// outside the anchored range (older than the earliest or newer than the
// latest known), where no honest guess can be made.
func Estimate(userID int64) (time.Time, bool) {
	once.Do(load)
	if len(anchors) < 2 || userID < anchors[0].id || userID > anchors[len(anchors)-1].id {
		return time.Time{}, false
	}
	i := sort.Search(len(anchors), func(i int) bool { return anchors[i].id >= userID })
	if anchors[i].id == userID {
		return anchors[i].at, true
	}
	lo, hi := anchors[i-1], anchors[i]
	frac := float64(userID-lo.id) / float64(hi.id-lo.id)
	return lo.at.Add(time.Duration(frac * float64(hi.at.Sub(lo.at)))), true
}
