package storage

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// UserProfile is what a person asked the bot to remember about talking to
// them: the name to call them. "siz" is everyone's, so it is not kept.
type UserProfile struct {
	UserID   int64
	CallName string
}

// Empty reports a profile that asks for nothing.
func (p UserProfile) Empty() bool {
	return p.CallName == ""
}

// Profile returns the user's profile, empty when they have none.
func (s *Store) Profile(ctx context.Context, userID int64) (UserProfile, error) {
	p := UserProfile{UserID: userID}
	err := s.pool.QueryRow(ctx, `SELECT call_name FROM users WHERE telegram_id = $1`, userID).Scan(&p.CallName)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, nil
	}
	if err != nil {
		return UserProfile{}, fmt.Errorf("storage: profile: %w", err)
	}
	return p, nil
}

// SetProfile saves the user's profile. An empty one is removed.
func (s *Store) SetProfile(ctx context.Context, p UserProfile) error {
	if p.Empty() {
		return s.ClearProfile(ctx, p.UserID)
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO users (telegram_id, call_name, call_name_at) VALUES ($1, $2, now())
		ON CONFLICT (telegram_id) DO UPDATE SET call_name = EXCLUDED.call_name, call_name_at = now()`,
		p.UserID, p.CallName)
	if err != nil {
		return fmt.Errorf("storage: set profile: %w", err)
	}
	return nil
}

// ClearProfile forgets the name to call the user; the rest of their users
// row stays. Where they open the bot's apps from is kept apart, in user_ips
// (user_locations).
func (s *Store) ClearProfile(ctx context.Context, userID int64) error {
	if _, err := s.pool.Exec(ctx, `UPDATE users SET call_name = '', call_name_at = now() WHERE telegram_id = $1 AND call_name <> ''`, userID); err != nil {
		return fmt.Errorf("storage: clear profile: %w", err)
	}
	return nil
}
