package storage

import (
	"context"
	"fmt"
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
