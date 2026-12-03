package storage

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// UserIP is an address a user opened one of the bot's apps from, and the
// town, region and country it is in, empty when not known.
type UserIP struct {
	IP                    string
	City, Region, Country string
}

// located reports whether where the address is is known.
func (p UserIP) located() bool {
	return p.City != "" || p.Country != ""
}

// SeeUserIP records that userID opened one of the bot's apps from p.IP
// now: a row a user and address, whose place is written when it is known
// and changed, and last_seen at most once an hour, so that a visit mostly
// writes nothing. An address seen again unlocated keeps its place.
func (s *Store) SeeUserIP(ctx context.Context, userID int64, p UserIP) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO user_ips (user_id, ip, city, region, country) VALUES ($1, $2::inet, $3, $4, $5)
		ON CONFLICT (user_id, ip) DO UPDATE SET last_seen = now(),
			city = CASE WHEN $6 THEN EXCLUDED.city ELSE user_ips.city END,
			region = CASE WHEN $6 THEN EXCLUDED.region ELSE user_ips.region END,
			country = CASE WHEN $6 THEN EXCLUDED.country ELSE user_ips.country END
		WHERE user_ips.last_seen < now() - interval '1 hour'
		   OR ($6 AND (user_ips.city, user_ips.region, user_ips.country) IS DISTINCT FROM (EXCLUDED.city, EXCLUDED.region, EXCLUDED.country))`,
		userID, p.IP, p.City, p.Region, p.Country, p.located())
	if err != nil {
		return fmt.Errorf("storage: record a user's address: %w", err)
	}
	return nil
}

// UserPlace is roughly where a user is: the town, region and country of the
// address they last opened one of the bot's apps from. The address itself is never
// part of it, so that nothing reading it can tell anyone their IP.
type UserPlace struct {
	City, Region, Country string
}

// placeFresh is how long where a user last opened one of the bot's apps from is
// taken as where they are.
const placeFresh = 30 * 24 * time.Hour

// UserPlace gives where userID is, from the address they last opened one of
// the bot's apps from within placeFresh; false when it is not known.
func (s *Store) UserPlace(ctx context.Context, userID int64) (UserPlace, bool, error) {
	var p UserPlace
	err := s.pool.QueryRow(ctx, `
		SELECT city, region, country
		FROM user_ips
		WHERE user_id = $1 AND last_seen > $2 AND (city <> '' OR country <> '')
		ORDER BY last_seen DESC
		LIMIT 1`,
		userID, time.Now().Add(-placeFresh)).Scan(&p.City, &p.Region, &p.Country)
	if errors.Is(err, pgx.ErrNoRows) {
		return UserPlace{}, false, nil
	}
	if err != nil {
		return UserPlace{}, false, fmt.Errorf("storage: read where a user is: %w", err)
	}
	return p, p.City != "" || p.Country != "", nil
}
