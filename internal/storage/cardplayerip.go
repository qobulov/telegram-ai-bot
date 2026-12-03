package storage

import (
	"context"
	"fmt"
	"time"
)

// PlayerIP is an address a player opened the cards app from and where it
// is; Located is false when that is not known.
type PlayerIP struct {
	IP                                            string
	Located                                       bool
	City, Region, Country, CountryCode, Continent string
	Latitude, Longitude                           float64
	ASN                                           int64
	ISP                                           string
	FirstSeen, LastSeen                           time.Time
}

// SeeCardPlayerIP records that userID opened the app from p.IP now, with
// where it is when p.Located; an address not located keeps what was found
// of it before. The user's profile takes the address and where it is.
func (s *Store) SeeCardPlayerIP(ctx context.Context, userID int64, p PlayerIP) error {
	query := `
		INSERT INTO card_player_ips (user_id, ip) VALUES ($1, $2)
		ON CONFLICT (user_id, ip) DO UPDATE SET last_seen = now()`
	args := []any{userID, p.IP}
	if p.Located {
		query = `
		INSERT INTO card_player_ips (user_id, ip, city, region, country, country_code, continent, latitude, longitude, asn, isp)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, NULLIF($10, 0), $11)
		ON CONFLICT (user_id, ip) DO UPDATE SET last_seen = now(),
			city = EXCLUDED.city, region = EXCLUDED.region, country = EXCLUDED.country,
			country_code = EXCLUDED.country_code, continent = EXCLUDED.continent,
			latitude = EXCLUDED.latitude, longitude = EXCLUDED.longitude, asn = EXCLUDED.asn, isp = EXCLUDED.isp`
		args = append(args, p.City, p.Region, p.Country, p.CountryCode, p.Continent, p.Latitude, p.Longitude, p.ASN, p.ISP)
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("storage: record a card player's address: %w", err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, query, args...); err != nil {
		return fmt.Errorf("storage: record a card player's address: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO user_profiles (user_id, last_ip, city, region, country, country_code, continent, latitude, longitude, asn, isp, ip_seen_at)
		SELECT user_id, ip, city, region, country, country_code, continent, latitude, longitude, asn, isp, last_seen
		FROM card_player_ips WHERE user_id = $1 AND ip = $2
		ON CONFLICT (user_id) DO UPDATE SET
			last_ip = EXCLUDED.last_ip, city = EXCLUDED.city, region = EXCLUDED.region, country = EXCLUDED.country,
			country_code = EXCLUDED.country_code, continent = EXCLUDED.continent, latitude = EXCLUDED.latitude,
			longitude = EXCLUDED.longitude, asn = EXCLUDED.asn, isp = EXCLUDED.isp, ip_seen_at = EXCLUDED.ip_seen_at`,
		userID, p.IP); err != nil {
		return fmt.Errorf("storage: copy a card player's address to the profile: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("storage: record a card player's address: %w", err)
	}
	return nil
}

// CardPlayerIPs gives the addresses userID opened the cards app from, the
// latest first.
func (s *Store) CardPlayerIPs(ctx context.Context, userID int64) ([]PlayerIP, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT ip, country_code <> '' OR asn IS NOT NULL, city, region, country, country_code, continent,
			coalesce(latitude, 0), coalesce(longitude, 0), coalesce(asn, 0), isp, first_seen, last_seen
		FROM card_player_ips WHERE user_id = $1 ORDER BY last_seen DESC`, userID)
	if err != nil {
		return nil, fmt.Errorf("storage: read a card player's addresses: %w", err)
	}
	defer rows.Close()
	var out []PlayerIP
	for rows.Next() {
		var p PlayerIP
		if err := rows.Scan(&p.IP, &p.Located, &p.City, &p.Region, &p.Country, &p.CountryCode, &p.Continent,
			&p.Latitude, &p.Longitude, &p.ASN, &p.ISP, &p.FirstSeen, &p.LastSeen); err != nil {
			return nil, fmt.Errorf("storage: read a card player's addresses: %w", err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
