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
// it, when they were last seen, and how many other accounts look to be the
// same person (Linked). The list stays light; a user's full record — place,
// devices, addresses — comes from PersonIPs, PersonDevices and the profile.
type Person struct {
	UserID   int64
	Name     string
	Username string
	LastSeen time.Time
	Linked   int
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

// linkedPairs is the rule for two accounts that look like one person: they
// came from the same address and on the very same device (its model, system
// and platform all equal, the model known). It yields directed pairs (a, b),
// where b is an account that looks like the same person as a.
const linkedPairs = `
	SELECT DISTINCT i.user_id AS a, i2.user_id AS b
	FROM user_ips i
	JOIN user_ips i2 ON i.ip = i2.ip AND i.user_id <> i2.user_id
	JOIN user_devices d ON d.user_id = i.user_id AND d.model <> ''
	JOIN user_devices d2 ON d2.user_id = i2.user_id
	    AND d2.model = d.model AND d2.os = d.os AND d2.platform = d.platform`

// peopleColumns and peopleJoins build a Person row from a `seen` CTE of
// (user_id, last_seen): the name from the latest group row or the card game,
// and how many other accounts link to it. The list carries no more than
// that; the column order matches scanPerson.
const peopleColumns = `s.user_id,
		coalesce(nullif(trim(u.first_name || ' ' || u.last_name), ''), nullif(n.first_name, ''), cp.name, ''),
		coalesce(nullif(u.username, ''), n.username, ''),
		s.last_seen, coalesce(lk.n, 0)`

const peopleJoins = `
	FROM seen s
	LEFT JOIN users u ON u.telegram_id = s.user_id
	LEFT JOIN card_players cp ON cp.user_id = s.user_id
	LEFT JOIN LATERAL (SELECT first_name, username FROM group_members WHERE user_id = s.user_id ORDER BY last_seen_at DESC LIMIT 1) n ON true
	LEFT JOIN (SELECT a, count(*) AS n FROM links GROUP BY a) lk ON lk.a = s.user_id`

func scanPerson(row pgx.CollectableRow) (Person, error) {
	var p Person
	err := row.Scan(&p.UserID, &p.Name, &p.Username, &p.LastSeen, &p.Linked)
	return p, err
}

// PeopleQuery asks for one page of the people list.
type PeopleQuery struct {
	// Text, when not empty, keeps those whose ID is it or whose name or
	// username holds it.
	Text  string
	Limit int
	// After is the last person of the page before: the list goes on past
	// them. The zero Person starts from the latest.
	After Person
}

// People are the users who opened the bot's apps or games, the latest first,
// one page of them; a page is ordered by when each was last seen and then by
// ID, so that people seen meanwhile neither repeat nor push anyone out.
func (s *Store) People(ctx context.Context, q PeopleQuery) ([]Person, error) {
	text := strings.TrimPrefix(strings.TrimSpace(q.Text), "@")
	id, _ := strconv.ParseInt(text, 10, 64)
	var afterSeen *time.Time
	if q.After.UserID != 0 {
		afterSeen = &q.After.LastSeen
	}
	rows, err := s.pool.Query(ctx, `
		WITH links AS (`+linkedPairs+`),
		seen AS (
			SELECT user_id, max(last_seen) AS last_seen
			FROM (SELECT user_id, last_seen FROM user_ips UNION ALL SELECT user_id, last_seen FROM user_devices) v
			GROUP BY user_id
		)
		SELECT `+peopleColumns+peopleJoins+`
		WHERE ($1 = '' OR s.user_id = $2
		   OR n.first_name ILIKE '%' || $1 || '%' OR n.username ILIKE '%' || $1 || '%' OR cp.name ILIKE '%' || $1 || '%'
		   OR u.first_name ILIKE '%' || $1 || '%' OR u.last_name ILIKE '%' || $1 || '%' OR u.username ILIKE '%' || $1 || '%')
		  AND ($4::timestamptz IS NULL OR (s.last_seen, s.user_id) < ($4, $5))
		ORDER BY s.last_seen DESC, s.user_id DESC
		LIMIT $3`, text, id, q.Limit, afterSeen, q.After.UserID)
	if err != nil {
		return nil, fmt.Errorf("storage: list people: %w", err)
	}
	people, err := pgx.CollectRows(rows, scanPerson)
	if err != nil {
		return nil, fmt.Errorf("storage: list people: %w", err)
	}
	return people, nil
}

// PersonLinks are the other accounts that look like the same person as
// userID, the latest first.
func (s *Store) PersonLinks(ctx context.Context, userID int64) ([]Person, error) {
	rows, err := s.pool.Query(ctx, `
		WITH links AS (`+linkedPairs+`),
		mine AS (SELECT b FROM links WHERE a = $1),
		seen AS (
			SELECT user_id, max(last_seen) AS last_seen
			FROM (
				SELECT user_id, last_seen FROM user_ips WHERE user_id IN (SELECT b FROM mine)
				UNION ALL
				SELECT user_id, last_seen FROM user_devices WHERE user_id IN (SELECT b FROM mine)
			) v
			GROUP BY user_id
		)
		SELECT `+peopleColumns+peopleJoins+`
		ORDER BY s.last_seen DESC`, userID)
	if err != nil {
		return nil, fmt.Errorf("storage: read a person's linked accounts: %w", err)
	}
	people, err := pgx.CollectRows(rows, scanPerson)
	if err != nil {
		return nil, fmt.Errorf("storage: read a person's linked accounts: %w", err)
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
