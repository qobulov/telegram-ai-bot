package storage

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// Birthdate is a person's birthday as Telegram gives it; Year is 0 when
// they did not give one.
type Birthdate struct {
	Day, Month, Year int
}

// Known reports a birthday with its day and month.
func (b Birthdate) Known() bool {
	return b.Day >= 1 && b.Day <= 31 && b.Month >= 1 && b.Month <= 12
}

// SetBirthdate keeps userID's birthday, which Telegram just showed the bot,
// on their users row, as public, writing only when it changed. An unknown
// one is not written.
func (s *Store) SetBirthdate(ctx context.Context, userID int64, b Birthdate) error {
	if !b.Known() {
		return nil
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO users (telegram_id, birth_day, birth_month, birth_year, birth_public, birthdate_at)
		VALUES ($1, $2::smallint, $3::smallint, NULLIF($4::smallint, 0), true, now())
		ON CONFLICT (telegram_id) DO UPDATE SET birth_day = EXCLUDED.birth_day,
			birth_month = EXCLUDED.birth_month, birth_year = EXCLUDED.birth_year, birth_public = true, birthdate_at = now()
		WHERE (users.birth_day, users.birth_month, users.birth_year, users.birth_public)
			IS DISTINCT FROM (EXCLUDED.birth_day, EXCLUDED.birth_month, EXCLUDED.birth_year, true)`,
		userID, b.Day, b.Month, b.Year)
	if err != nil {
		return fmt.Errorf("storage: set birthdate: %w", err)
	}
	return nil
}

// Birthdate is userID's kept birthday; ok is false when none is kept.
func (s *Store) Birthdate(ctx context.Context, userID int64) (b Birthdate, ok bool, err error) {
	err = s.pool.QueryRow(ctx, `
		SELECT birth_day, birth_month, coalesce(birth_year, 0) FROM users
		WHERE telegram_id = $1 AND birth_day IS NOT NULL AND birth_month IS NOT NULL`, userID).
		Scan(&b.Day, &b.Month, &b.Year)
	if errors.Is(err, pgx.ErrNoRows) {
		return Birthdate{}, false, nil
	}
	if err != nil {
		return Birthdate{}, false, fmt.Errorf("storage: birthdate: %w", err)
	}
	return b, true, nil
}
