package storage

import (
	"context"
	"fmt"
	"math/rand/v2"
	"slices"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
)

// catalogKeep is how long this process keeps the card catalog it read for
// draws and collection sizes before reading it again: the catalog changes
// with a migration or a new card, a few times a week, while drawing a card
// at random from it with ORDER BY random() was the database's busiest
// query (93 000 calls, as the owners saw on 2026-12-01). Tests set it to 0.
var catalogKeep = 5 * time.Minute

// catalogCache is the catalog as last read, shared by every Store of the
// process, since a serverless instance opens a Store per request.
var catalogCache struct {
	sync.Mutex
	cards []Card
	at    time.Time
}

// queryer runs a query on the pool or in a transaction.
type queryer interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// cachedCatalog is every card, read through q when the copy kept is older
// than catalogKeep. The cards are the caller's to read, never to change.
//
// The lock is not held while reading: the read may wait for a connection,
// and every connection may be held by a draw waiting for the lock.
func cachedCatalog(ctx context.Context, q queryer) ([]Card, error) {
	catalogCache.Lock()
	kept, at := catalogCache.cards, catalogCache.at
	catalogCache.Unlock()
	if kept != nil && time.Since(at) < catalogKeep {
		return kept, nil
	}
	rows, err := q.Query(ctx, `SELECT id, name, anime, image_url, favourites, rarity, attack, health, value, collection FROM card_catalog`)
	if err != nil {
		return nil, fmt.Errorf("storage: read the card catalog: %w", err)
	}
	cards, err := pgx.CollectRows(rows, scanCard)
	if err != nil {
		return nil, fmt.Errorf("storage: read the card catalog: %w", err)
	}
	catalogCache.Lock()
	catalogCache.cards, catalogCache.at = cards, time.Now()
	catalogCache.Unlock()
	return cards, nil
}

// forgetCatalog drops the catalog kept, so that the next read is fresh.
func forgetCatalog() {
	catalogCache.Lock()
	catalogCache.cards = nil
	catalogCache.Unlock()
}

// pickCard is one of the cards keep allows, at random; pgx.ErrNoRows when
// it allows none, as the query it replaced gave.
func pickCard(cards []Card, keep func(Card) bool) (Card, error) {
	var picked Card
	seen := 0
	for _, c := range cards {
		if !keep(c) {
			continue
		}
		seen++
		if rand.IntN(seen) == 0 {
			picked = c
		}
	}
	if seen == 0 {
		return Card{}, pgx.ErrNoRows
	}
	return picked, nil
}

// drawCard is a card of rarity at random from the catalog kept, of
// collection or of any when it is "": never one of but nor one no draw
// gives (a limited card, one only its event gives or any of an event's
// anime), unless it is one of extra.
func drawCard(ctx context.Context, q queryer, rarity int, collection string, but, extra []int64) (Card, error) {
	cards, err := cachedCatalog(ctx, q)
	if err != nil {
		return Card{}, err
	}
	undrawn := undrawnCardIDs()
	return pickCard(cards, func(c Card) bool {
		if c.Rarity != rarity || (collection != "" && c.Collection != collection) || slices.Contains(but, c.ID) {
			return false
		}
		if slices.Contains(extra, c.ID) {
			return true
		}
		return !slices.Contains(undrawn, c.ID) && !animeOf(c.Anime, EventAnimes)
	})
}
