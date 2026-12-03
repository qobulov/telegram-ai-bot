package storage

import (
	"context"
	"fmt"
	"time"
)

// PlayerIP is an address a user opened the cards app from and where it is;
// Located is false when that is not known.
type PlayerIP struct {
	IP                                            string
	Located                                       bool
	City, Region, Country, CountryCode, Continent string
	Latitude, Longitude                           float64
	ASN                                           int64
	ISP                                           string
	FirstSeen, LastSeen                           time.Time
}

// SeeCardPlayerIP records, in one statement, that userID opened the app from
// p.IP now, and where the address is when p.Located. Each country, network
// and address is kept once (migration 0168): an address's place is written
// again only when a month old, a country's or network's name only when it
// changed, and the user's last_seen at most once an hour, so that a visit
// mostly writes nothing.
func (s *Store) SeeCardPlayerIP(ctx context.Context, userID int64, p PlayerIP) error {
	_, err := s.pool.Exec(ctx, `
		WITH country AS (
			INSERT INTO countries (code, name, continent)
			SELECT $5::text, $6::text, $7::text WHERE $3::boolean AND $5::text <> ''
			ON CONFLICT (code) DO UPDATE SET name = EXCLUDED.name, continent = EXCLUDED.continent
			WHERE (countries.name, countries.continent) IS DISTINCT FROM (EXCLUDED.name, EXCLUDED.continent)
		), network AS (
			INSERT INTO ip_networks (asn, name)
			SELECT $10::bigint, $11::text WHERE $3::boolean AND $10::bigint > 0
			ON CONFLICT (asn) DO UPDATE SET name = EXCLUDED.name
			WHERE ip_networks.name IS DISTINCT FROM EXCLUDED.name
		), place AS (
			INSERT INTO ip_locations (ip, city, region, country_code, latitude, longitude, asn)
			SELECT $2::inet, $4::text, $12::text, NULLIF($5::text, ''), $8::float8, $9::float8, NULLIF($10::bigint, 0) WHERE $3::boolean
			ON CONFLICT (ip) DO UPDATE SET city = EXCLUDED.city, region = EXCLUDED.region,
				country_code = EXCLUDED.country_code, latitude = EXCLUDED.latitude,
				longitude = EXCLUDED.longitude, asn = EXCLUDED.asn, located_at = now()
			WHERE ip_locations.located_at < now() - interval '30 days'
		)
		INSERT INTO user_ips (user_id, ip) VALUES ($1, $2::inet)
		ON CONFLICT (user_id, ip) DO UPDATE SET last_seen = now()
		WHERE user_ips.last_seen < now() - interval '1 hour'`,
		userID, p.IP, p.Located, p.City, p.CountryCode, p.Country, p.Continent,
		p.Latitude, p.Longitude, p.ASN, p.ISP, p.Region)
	if err != nil {
		return fmt.Errorf("storage: record a user's address: %w", err)
	}
	return nil
}

// CardPlayerIPs gives the addresses userID opened the cards app from, the
// latest first, with where each is.
func (s *Store) CardPlayerIPs(ctx context.Context, userID int64) ([]PlayerIP, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT host(u.ip), l.ip IS NOT NULL, coalesce(l.city, ''), coalesce(l.region, ''),
			coalesce(c.name, ''), coalesce(c.code, ''), coalesce(c.continent, ''),
			coalesce(l.latitude, 0), coalesce(l.longitude, 0), coalesce(n.asn, 0), coalesce(n.name, ''),
			u.first_seen, u.last_seen
		FROM user_ips u
		LEFT JOIN ip_locations l ON l.ip = u.ip
		LEFT JOIN countries c ON c.code = l.country_code
		LEFT JOIN ip_networks n ON n.asn = l.asn
		WHERE u.user_id = $1 ORDER BY u.last_seen DESC`, userID)
	if err != nil {
		return nil, fmt.Errorf("storage: read a user's addresses: %w", err)
	}
	defer rows.Close()
	var out []PlayerIP
	for rows.Next() {
		var p PlayerIP
		if err := rows.Scan(&p.IP, &p.Located, &p.City, &p.Region, &p.Country, &p.CountryCode, &p.Continent,
			&p.Latitude, &p.Longitude, &p.ASN, &p.ISP, &p.FirstSeen, &p.LastSeen); err != nil {
			return nil, fmt.Errorf("storage: read a user's addresses: %w", err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
