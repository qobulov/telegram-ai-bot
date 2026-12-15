package storage

import (
	"context"
	"fmt"
)

// SeeUserInstall records that userID opened one of the bot's apps in the
// Telegram install marked install, a random mark the app keeps in its
// page's storage: a row a user and mark, last_seen at most once an hour.
func (s *Store) SeeUserInstall(ctx context.Context, userID int64, install string) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO user_installs (user_id, install) VALUES ($1, $2)
		ON CONFLICT (user_id, install) DO UPDATE SET last_seen = now()
		WHERE user_installs.last_seen < now() - interval '1 hour'`,
		userID, install)
	if err != nil {
		return fmt.Errorf("storage: record a user's install: %w", err)
	}
	return nil
}
