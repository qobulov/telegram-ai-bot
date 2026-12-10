package storage

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// deadlockTries is how many times inTx runs a transaction PostgreSQL ended
// as one side of a deadlock.
const deadlockTries = 3

// inTx runs fn in a transaction and, when PostgreSQL ends it to break a
// deadlock, runs it again from the start. Opening many cards bumps each
// card's card_catalog row in the order the cards come, so two openings at
// once can each wait on the other: the owners saw a Bleach opening of 50
// fail so (2026-12-10). fn must start what it gathers afresh on each run.
func (s *Store) inTx(ctx context.Context, fn func(pgx.Tx) error) error {
	var err error
	for range deadlockTries {
		err = pgx.BeginFunc(ctx, s.pool, fn)
		if !isDeadlock(err) {
			return err
		}
	}
	return err
}

// isDeadlock reports PostgreSQL's deadlock_detected.
func isDeadlock(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "40P01"
}
