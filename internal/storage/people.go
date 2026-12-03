package storage

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Person is one user who opened the bot's apps or games, as the owners'
// people page lists them: their name, as the groups or the card game know
// it, and where and on what they were last.
type Person struct {
	UserID   int64
	Name     string
	Username string
	CallName string
	LastSeen time.Time
	City     string
	Country  string
	Model    string
	OS       string
	Platform string
}

// IPVisit is an address a user came from, with all that is known of it.
type IPVisit struct {
	UserIP
	FirstSeen, LastSeen time.Time
}

// DeviceVisit is a device a user came on.
type DeviceVisit struct {
	UserDevice
	FirstSeen, LastSeen time.Time
}

// People are the users who opened the bot's apps or games, the latest first,
// at most limit; query, when not empty, keeps those whose ID is it or
// whose name or username holds it.
func (s *Store) People(ctx context.Context, query string, limit int) ([]Person, error) {
	query = strings.TrimPrefix(strings.TrimSpace(query), "@")
	id, _ := strconv.ParseInt(query, 10, 64)
	rows, err := s.pool.Query(ctx, `
		WITH seen AS (
			SELECT user_id, max(last_seen) AS last_seen
			FROM (SELECT user_id, last_seen FROM user_ips UNION ALL SELECT user_id, last_seen FROM user_devices) v
			GROUP BY user_id
		)
		SELECT s.user_id, coalesce(nullif(n.first_name, ''), cp.name, ''), coalesce(n.username, ''),
			coalesce(u.call_name, ''), s.last_seen, coalesce(ip.city, ''), coalesce(ip.country, ''),
			coalesce(d.model, ''), coalesce(d.os, ''), coalesce(d.platform, '')
		FROM seen s
		LEFT JOIN users u ON u.telegram_id = s.user_id
		LEFT JOIN card_players cp ON cp.user_id = s.user_id
		LEFT JOIN LATERAL (SELECT first_name, username FROM group_members WHERE user_id = s.user_id ORDER BY last_seen_at DESC LIMIT 1) n ON true
		LEFT JOIN LATERAL (SELECT city, country FROM user_ips WHERE user_id = s.user_id AND country <> '' ORDER BY last_seen DESC LIMIT 1) ip ON true
		LEFT JOIN LATERAL (SELECT model, os, platform FROM user_devices WHERE user_id = s.user_id ORDER BY last_seen DESC LIMIT 1) d ON true
		WHERE $1 = '' OR s.user_id = $2
		   OR n.first_name ILIKE '%' || $1 || '%' OR n.username ILIKE '%' || $1 || '%' OR cp.name ILIKE '%' || $1 || '%'
		ORDER BY s.last_seen DESC
		LIMIT $3`, query, id, limit)
	if err != nil {
		return nil, fmt.Errorf("storage: list people: %w", err)
	}
	people, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Person, error) {
		var p Person
		err := row.Scan(&p.UserID, &p.Name, &p.Username, &p.CallName, &p.LastSeen, &p.City, &p.Country, &p.Model, &p.OS, &p.Platform)
		return p, err
	})
	if err != nil {
		return nil, fmt.Errorf("storage: list people: %w", err)
	}
	return people, nil
}

// PersonIPs are all the addresses userID came from, the latest first.
func (s *Store) PersonIPs(ctx context.Context, userID int64) ([]IPVisit, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT host(ip), city, region, country, country_code, continent, coalesce(latitude, 0), coalesce(longitude, 0),
			coalesce(asn, 0), isp, first_seen, last_seen
		FROM user_ips WHERE user_id = $1 ORDER BY last_seen DESC`, userID)
	if err != nil {
		return nil, fmt.Errorf("storage: read a person's addresses: %w", err)
	}
	ips, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (IPVisit, error) {
		var v IPVisit
		err := row.Scan(&v.IP, &v.City, &v.Region, &v.Country, &v.CountryCode, &v.Continent, &v.Latitude, &v.Longitude,
			&v.ASN, &v.ISP, &v.FirstSeen, &v.LastSeen)
		return v, err
	})
	if err != nil {
		return nil, fmt.Errorf("storage: read a person's addresses: %w", err)
	}
	return ips, nil
}

// PersonDevices are all the devices userID came on, the latest first.
func (s *Store) PersonDevices(ctx context.Context, userID int64) ([]DeviceVisit, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT platform, model, os, first_seen, last_seen
		FROM user_devices WHERE user_id = $1 ORDER BY last_seen DESC`, userID)
	if err != nil {
		return nil, fmt.Errorf("storage: read a person's devices: %w", err)
	}
	devices, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (DeviceVisit, error) {
		var v DeviceVisit
		err := row.Scan(&v.Platform, &v.Model, &v.OS, &v.FirstSeen, &v.LastSeen)
		return v, err
	})
	if err != nil {
		return nil, fmt.Errorf("storage: read a person's devices: %w", err)
	}
	return devices, nil
}
