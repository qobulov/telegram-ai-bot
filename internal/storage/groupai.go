package storage

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// GroupAIPurchase is a week of AI, or Days of it, bought for a group in
// Telegram Stars by one of its members.
type GroupAIPurchase struct {
	ChargeID string
	ChatID   int64
	UserID   int64
	Name     string
	Stars    int
	Days     int
}

// RecordGroupAIPurchase keeps a payment for a group's AI: its days start
// when the group's paid AI ends, or now when none lasts, so that paying
// early loses nothing. It returns when the group's paid AI now ends.
// Telegram may deliver a payment twice; recorded is false the second time,
// which changes nothing.
func (s *Store) RecordGroupAIPurchase(ctx context.Context, p GroupAIPurchase) (until time.Time, recorded bool, err error) {
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// One payment at a time per group, so that two at once do not
		// start at the same moment.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('group_ai'), hashtext($1::text))`, p.ChatID); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `
			INSERT INTO group_ai_purchases (charge_id, chat_id, user_id, name, stars, days, starts_at, ends_at)
			SELECT $1, $2, $3, $4, $5, $6, starts, starts + make_interval(days => $6)
			FROM (SELECT greatest(now(), (SELECT max(ends_at) FROM group_ai_purchases
				WHERE chat_id = $2 AND refunded_at IS NULL)) AS starts) s
			ON CONFLICT (charge_id) DO NOTHING`,
			p.ChargeID, p.ChatID, p.UserID, p.Name, p.Stars, p.Days)
		if err != nil {
			return err
		}
		recorded = tag.RowsAffected() == 1
		until, err = groupAIUntil(ctx, tx, p.ChatID)
		return err
	})
	if err != nil {
		return time.Time{}, false, fmt.Errorf("storage: record group AI purchase: %w", err)
	}
	return until, recorded, nil
}

// GroupAIUntil is when the AI paid for in a group ends: the end of the span
// that lasts now, zero when none does.
func (s *Store) GroupAIUntil(ctx context.Context, chatID int64) (time.Time, error) {
	until, err := groupAIUntil(ctx, s.pool, chatID)
	if err != nil {
		return time.Time{}, fmt.Errorf("storage: group AI until: %w", err)
	}
	return until, nil
}

// groupAIUntil reads the end of the group's paid spans that run on from
// now without a gap; a refund can leave one.
func groupAIUntil(ctx context.Context, db queryRower, chatID int64) (time.Time, error) {
	var until *time.Time
	err := db.QueryRow(ctx, `
		WITH RECURSIVE chain AS (
			SELECT ends_at FROM group_ai_purchases
			WHERE chat_id = $1 AND refunded_at IS NULL AND starts_at <= now() AND ends_at > now()
			UNION
			SELECT p.ends_at FROM group_ai_purchases p JOIN chain c ON p.starts_at = c.ends_at
			WHERE p.chat_id = $1 AND p.refunded_at IS NULL)
		SELECT max(ends_at) FROM chain`, chatID).Scan(&until)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, err
	}
	if until == nil {
		return time.Time{}, nil
	}
	return *until, nil
}

// MarkGroupAIRefunded records a payment for a group's AI given back; its
// days no longer count. refunded is false when it was not found or was
// given back already.
func (s *Store) MarkGroupAIRefunded(ctx context.Context, chargeID string) (refunded bool, err error) {
	tag, err := s.pool.Exec(ctx, `UPDATE group_ai_purchases SET refunded_at = now() WHERE charge_id = $1 AND refunded_at IS NULL`, chargeID)
	if err != nil {
		return false, fmt.Errorf("storage: mark group AI refunded: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}
