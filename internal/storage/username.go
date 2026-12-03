package storage

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// UserName is a person's name and username as Telegram gives them.
type UserName struct {
	FirstName, LastName, Username string
}

// SeeUserName keeps userID's name and username on their users row,
// writing only when they changed.
func (s *Store) SeeUserName(ctx context.Context, userID int64, n UserName) error {
	if n.FirstName == "" && n.Username == "" {
		return nil
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO users (telegram_id, first_name, last_name, username, name_at) VALUES ($1, $2, $3, $4, now())
		ON CONFLICT (telegram_id) DO UPDATE SET first_name = EXCLUDED.first_name, last_name = EXCLUDED.last_name,
			username = EXCLUDED.username, name_at = now()
		WHERE (users.first_name, users.last_name, users.username)
			IS DISTINCT FROM (EXCLUDED.first_name, EXCLUDED.last_name, EXCLUDED.username)`,
		userID, n.FirstName, n.LastName, n.Username)
	if err != nil {
		return fmt.Errorf("storage: see user name: %w", err)
	}
	return nil
}

// KeptUserName is the name last kept of userID, from a Mini App or Telegram;
// ok is false when none was.
func (s *Store) KeptUserName(ctx context.Context, userID int64) (UserName, bool, error) {
	var n UserName
	err := s.pool.QueryRow(ctx, `
		SELECT coalesce(first_name, ''), coalesce(last_name, ''), coalesce(username, '')
		FROM users WHERE telegram_id = $1 AND (coalesce(first_name, '') <> '' OR coalesce(username, '') <> '')`,
		userID).Scan(&n.FirstName, &n.LastName, &n.Username)
	if errors.Is(err, pgx.ErrNoRows) {
		return UserName{}, false, nil
	}
	if err != nil {
		return UserName{}, false, fmt.Errorf("storage: read a kept user name: %w", err)
	}
	return n, true, nil
}
