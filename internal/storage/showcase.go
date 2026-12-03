package storage

import (
	"context"
	"fmt"
	"time"
)

// Gifts sums up the gifts a person shows on their profile page: how many,
// how many of them unique (upgraded), what the others cost in Stars, and
// the rarest unique one, with how many of every thousand upgrades get its
// model.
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

// ShowcaseMember is a group's member with what their profile showed when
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

// ShowcaseMembers is up to limit of a group's members, not bots and not
// gone, the most recently seen first, with what their profiles showed.
func (s *Store) ShowcaseMembers(ctx context.Context, chatID int64, limit int) ([]ShowcaseMember, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT gm.user_id, coalesce(nullif(trim(u.first_name || ' ' || u.last_name), ''), gm.first_name),
			CASE WHEN u.birth_public THEN coalesce(u.birth_day, 0) ELSE 0 END,
			CASE WHEN u.birth_public THEN coalesce(u.birth_month, 0) ELSE 0 END,
			CASE WHEN u.birth_public THEN coalesce(u.birth_year, 0) ELSE 0 END,
			coalesce(u.gift_count, 0), coalesce(u.gift_unique, 0), coalesce(u.gift_stars, 0),
			coalesce(u.gift_rarest, ''), coalesce(u.gift_rarest_permille, 0),
			coalesce(u.showcase_at, 'epoch'::timestamptz)
		FROM group_members gm LEFT JOIN users u ON u.telegram_id = gm.user_id
		WHERE gm.chat_id = $1 AND NOT gm.is_bot AND gm.status NOT IN ('left', 'kicked')
		ORDER BY gm.last_seen_at DESC, gm.user_id
		LIMIT $2`, chatID, limit)
	if err != nil {
		return nil, fmt.Errorf("storage: showcase members: %w", err)
	}
	defer rows.Close()
	var members []ShowcaseMember
	for rows.Next() {
		var m ShowcaseMember
		b, g := &m.Birthdate, &m.Gifts
		if err := rows.Scan(&m.UserID, &m.Name, &b.Day, &b.Month, &b.Year,
			&g.Count, &g.Unique, &g.Stars, &g.Rarest, &g.RarestPerMille, &m.CheckedAt); err != nil {
			return nil, fmt.Errorf("storage: showcase members: %w", err)
		}
		if m.CheckedAt.Unix() == 0 {
			m.CheckedAt = time.Time{}
		}
		members = append(members, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("storage: showcase members: %w", err)
	}
	return members, nil
}

// UserGroup is a group someone is in, with its title.
type UserGroup struct {
	ChatID int64
	Title  string
}

// UserGroups are up to limit of the groups userID is in that the bot is in
// too, the one they were last seen in first.
func (s *Store) UserGroups(ctx context.Context, userID int64, limit int) ([]UserGroup, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT gm.chat_id, coalesce(g.title, '')
		FROM group_members gm JOIN groups g ON g.chat_id = gm.chat_id
		WHERE gm.user_id = $1 AND gm.status NOT IN ('left', 'kicked')
			AND coalesce(g.bot_status, 'member') NOT IN ('left', 'kicked')
		ORDER BY gm.last_seen_at DESC, gm.chat_id
		LIMIT $2`, userID, limit)
	if err != nil {
		return nil, fmt.Errorf("storage: user groups: %w", err)
	}
	defer rows.Close()
	var groups []UserGroup
	for rows.Next() {
		var g UserGroup
		if err := rows.Scan(&g.ChatID, &g.Title); err != nil {
			return nil, fmt.Errorf("storage: user groups: %w", err)
		}
		groups = append(groups, g)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("storage: user groups: %w", err)
	}
	return groups, nil
}
