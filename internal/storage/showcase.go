package storage

import (
	"context"
	"fmt"
	"time"
)

// Gifts sums up the gifts a person shows on their profile page: how many,
// how many of them unique (upgraded), what they are worth in Stars (a
// regular one at its price, a unique one at its gift's price and upgrade,
// when those are known), and the rarest unique one, with how many of every
// thousand upgrades get its model.
type Gifts struct {
	Count, Unique, Stars int
	Rarest               string
	RarestPerMille       int
}

// Showcase is what a person shows on their Telegram profile: a birthday
// that is not Known when they hide it, and their gifts.
type Showcase struct {
	Birthdate Birthdate
	Gifts     Gifts
}

// ShowcaseMember is a person with what their profile showed when
// Telegram was last asked, at CheckedAt (zero when never). Birthdate is
// set only when it is public.
type ShowcaseMember struct {
	UserID    int64
	Name      string
	Birthdate Birthdate
	Gifts     Gifts
	CheckedAt time.Time
}

// KeepShowcase keeps what userID's profile shows. A public birthday is
// kept as SetBirthdate keeps it; a hidden one is marked hidden, the one
// kept before staying for the owners.
func (s *Store) KeepShowcase(ctx context.Context, userID int64, sc Showcase) error {
	if err := s.SetBirthdate(ctx, userID, sc.Birthdate); err != nil {
		return err
	}
	g := sc.Gifts
	_, err := s.pool.Exec(ctx, `
		INSERT INTO users (telegram_id, birth_public, gift_count, gift_unique, gift_stars, gift_rarest, gift_rarest_permille, showcase_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, now())
		ON CONFLICT (telegram_id) DO UPDATE SET birth_public = EXCLUDED.birth_public,
			gift_count = EXCLUDED.gift_count, gift_unique = EXCLUDED.gift_unique, gift_stars = EXCLUDED.gift_stars,
			gift_rarest = EXCLUDED.gift_rarest, gift_rarest_permille = EXCLUDED.gift_rarest_permille, showcase_at = now()`,
		userID, sc.Birthdate.Known(), g.Count, g.Unique, g.Stars, g.Rarest, g.RarestPerMille)
	if err != nil {
		return fmt.Errorf("storage: keep showcase: %w", err)
	}
	return nil
}

// ShowcaseEveryone is up to limit of the people the bot knows, not bots:
// those in its groups who have not left, and those who opened its apps,
// with what their profiles showed, the ones read longest ago (or never)
// first.
func (s *Store) ShowcaseEveryone(ctx context.Context, limit int) ([]ShowcaseMember, error) {
	rows, err := s.pool.Query(ctx, `
		WITH seen AS (
			SELECT DISTINCT ON (user_id) user_id, first_name FROM group_members
			WHERE NOT is_bot AND status NOT IN ('left', 'kicked')
			ORDER BY user_id, last_seen_at DESC),
		ids AS (SELECT user_id FROM seen UNION SELECT telegram_id FROM users WHERE first_name <> '')
		SELECT ids.user_id, coalesce(nullif(trim(u.first_name || ' ' || u.last_name), ''), s.first_name, ''),
			CASE WHEN u.birth_public THEN coalesce(u.birth_day, 0) ELSE 0 END,
			CASE WHEN u.birth_public THEN coalesce(u.birth_month, 0) ELSE 0 END,
			CASE WHEN u.birth_public THEN coalesce(u.birth_year, 0) ELSE 0 END,
			coalesce(u.gift_count, 0), coalesce(u.gift_unique, 0), coalesce(u.gift_stars, 0),
			coalesce(u.gift_rarest, ''), coalesce(u.gift_rarest_permille, 0),
			coalesce(u.showcase_at, 'epoch'::timestamptz)
		FROM ids LEFT JOIN users u ON u.telegram_id = ids.user_id LEFT JOIN seen s ON s.user_id = ids.user_id
		WHERE ids.user_id > 0
		ORDER BY coalesce(u.showcase_at, 'epoch'::timestamptz), ids.user_id
		LIMIT $1`, limit)
	if err != nil {
		return nil, fmt.Errorf("storage: showcase everyone: %w", err)
	}
	defer rows.Close()
	var people []ShowcaseMember
	for rows.Next() {
		var m ShowcaseMember
		b, g := &m.Birthdate, &m.Gifts
		if err := rows.Scan(&m.UserID, &m.Name, &b.Day, &b.Month, &b.Year,
			&g.Count, &g.Unique, &g.Stars, &g.Rarest, &g.RarestPerMille, &m.CheckedAt); err != nil {
			return nil, fmt.Errorf("storage: showcase everyone: %w", err)
		}
		if m.CheckedAt.Unix() == 0 {
			m.CheckedAt = time.Time{}
		}
		people = append(people, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("storage: showcase everyone: %w", err)
	}
	return people, nil
}
