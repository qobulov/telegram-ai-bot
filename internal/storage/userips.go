package storage

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// UserIP is an address a user opened one of the bot's apps from, and what
// the IP databases tell of it, empty when not known: where it is, kept for
// the owners' statistics and the bot's sense of place, and its provider.
type UserIP struct {
	IP                                            string
	City, Region, Country, CountryCode, Continent string
	Latitude, Longitude                           float64
	ASN                                           int64
	ISP                                           string
}

// located reports whether where the address is is known.
func (p UserIP) located() bool {
	return p.City != "" || p.Country != ""
}

// SeeUserIP records that userID opened one of the bot's apps from p.IP
// now: a row a user and address, whose place is written when it is known
// and changed, or a month old, and last_seen at most once an hour, so that
// a visit mostly writes nothing. An address seen again unlocated keeps its
// place.
func (s *Store) SeeUserIP(ctx context.Context, userID int64, p UserIP) error {
	located := p.located()
	var lat, lon *float64
	if located {
		lat, lon = &p.Latitude, &p.Longitude
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO user_ips (user_id, ip, city, region, country, country_code, continent, latitude, longitude, asn, isp, located_at)
		VALUES ($1, $2::inet, $3, $4, $5, $6, $7, $8, $9, NULLIF($10::bigint, 0), $11, CASE WHEN $12 THEN now() END)
		ON CONFLICT (user_id, ip) DO UPDATE SET last_seen = now(),
			city = CASE WHEN $12 THEN EXCLUDED.city ELSE user_ips.city END,
			region = CASE WHEN $12 THEN EXCLUDED.region ELSE user_ips.region END,
			country = CASE WHEN $12 THEN EXCLUDED.country ELSE user_ips.country END,
			country_code = CASE WHEN $12 THEN EXCLUDED.country_code ELSE user_ips.country_code END,
			continent = CASE WHEN $12 THEN EXCLUDED.continent ELSE user_ips.continent END,
			latitude = CASE WHEN $12 THEN EXCLUDED.latitude ELSE user_ips.latitude END,
			longitude = CASE WHEN $12 THEN EXCLUDED.longitude ELSE user_ips.longitude END,
			asn = CASE WHEN $12 THEN EXCLUDED.asn ELSE user_ips.asn END,
			isp = CASE WHEN $12 THEN EXCLUDED.isp ELSE user_ips.isp END,
			located_at = CASE WHEN $12 THEN now() ELSE user_ips.located_at END
		WHERE user_ips.last_seen < now() - interval '1 hour'
		   OR ($12 AND (user_ips.located_at IS NULL OR user_ips.located_at < now() - interval '30 days'
		      OR (user_ips.city, user_ips.region, user_ips.country) IS DISTINCT FROM (EXCLUDED.city, EXCLUDED.region, EXCLUDED.country)))`,
		userID, p.IP, p.City, p.Region, p.Country, p.CountryCode, p.Continent, lat, lon, p.ASN, p.ISP, located)
	if err != nil {
		return fmt.Errorf("storage: record a user's address: %w", err)
	}
	return nil
}

// UnlocatedIPs are the addresses kept without where they are, at most
// limit, for looking them up again: never looked up, or looked up while
// only the network's database was in.
func (s *Store) UnlocatedIPs(ctx context.Context, limit int) ([]string, error) {
	rows, err := s.pool.Query(ctx, `SELECT DISTINCT host(ip) FROM user_ips
		WHERE located_at IS NULL OR (city = '' AND country = '') LIMIT $1`, limit)
	if err != nil {
		return nil, fmt.Errorf("storage: read unlocated addresses: %w", err)
	}
	ips, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("storage: read unlocated addresses: %w", err)
	}
	return ips, nil
}

// LocateIP writes where p.IP is onto every user's row of it; an address
// whose place is not known is left as it is.
func (s *Store) LocateIP(ctx context.Context, p UserIP) error {
	if !p.located() {
		return nil
	}
	_, err := s.pool.Exec(ctx, `
		UPDATE user_ips SET city = $2, region = $3, country = $4, country_code = $5, continent = $6,
			latitude = $7, longitude = $8, asn = NULLIF($9::bigint, 0), isp = $10, located_at = now()
		WHERE ip = $1::inet`,
		p.IP, p.City, p.Region, p.Country, p.CountryCode, p.Continent, p.Latitude, p.Longitude, p.ASN, p.ISP)
	if err != nil {
		return fmt.Errorf("storage: locate an address: %w", err)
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
