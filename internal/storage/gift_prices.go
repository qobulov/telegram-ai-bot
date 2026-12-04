package storage

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// GiftPrice is what a regular gift costs in Stars, and what making it
// unique costs (0 when not known).
type GiftPrice struct {
	GiftID         string
	Stars, Upgrade int
}

// Worth is what a unique gift made from this one took: its price and the
// upgrade.
func (p GiftPrice) Worth() int { return p.Stars + p.Upgrade }

// KeepGiftPrices keeps the prices Telegram told; an upgrade price it did not
// tell leaves the one kept before.
func (s *Store) KeepGiftPrices(ctx context.Context, prices []GiftPrice) error {
	batch := &pgx.Batch{}
	for _, p := range prices {
		if p.GiftID == "" || p.Stars <= 0 {
			continue
		}
		batch.Queue(`
			INSERT INTO gift_prices (gift_id, star_count, upgrade_star_count, seen_at) VALUES ($1, $2, $3, now())
			ON CONFLICT (gift_id) DO UPDATE SET star_count = EXCLUDED.star_count,
				upgrade_star_count = CASE WHEN EXCLUDED.upgrade_star_count > 0 THEN EXCLUDED.upgrade_star_count
					ELSE gift_prices.upgrade_star_count END,
				seen_at = now()
			WHERE (gift_prices.star_count, gift_prices.upgrade_star_count) IS DISTINCT FROM
				(EXCLUDED.star_count, CASE WHEN EXCLUDED.upgrade_star_count > 0 THEN EXCLUDED.upgrade_star_count
					ELSE gift_prices.upgrade_star_count END)`, p.GiftID, p.Stars, p.Upgrade)
	}
	if batch.Len() == 0 {
		return nil
	}
	if err := s.pool.SendBatch(ctx, batch).Close(); err != nil {
		return fmt.Errorf("storage: keep gift prices: %w", err)
	}
	return nil
}

// GiftPrices are the kept prices of the gifts with these IDs; one not kept
// is missing from the map.
func (s *Store) GiftPrices(ctx context.Context, giftIDs []string) (map[string]GiftPrice, error) {
	prices := map[string]GiftPrice{}
	if len(giftIDs) == 0 {
		return prices, nil
	}
	rows, err := s.pool.Query(ctx, `
		SELECT gift_id, star_count, upgrade_star_count FROM gift_prices WHERE gift_id = ANY($1)`, giftIDs)
	if err != nil {
		return nil, fmt.Errorf("storage: read gift prices: %w", err)
	}
	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (GiftPrice, error) {
		var p GiftPrice
		err := row.Scan(&p.GiftID, &p.Stars, &p.Upgrade)
		return p, err
	})
	if err != nil {
		return nil, fmt.Errorf("storage: read gift prices: %w", err)
	}
	for _, p := range found {
		prices[p.GiftID] = p
	}
	return prices, nil
}
