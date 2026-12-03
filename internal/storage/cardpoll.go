package storage

import (
	"context"
	"fmt"
)

// VoteCardPoll records userID's choice in poll, in place of an earlier one.
func (s *Store) VoteCardPoll(ctx context.Context, poll string, userID int64, choice int) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO card_poll_votes (poll, user_id, choice) VALUES ($1, $2, $3)
		ON CONFLICT (poll, user_id) DO UPDATE SET choice = EXCLUDED.choice, voted_at = now()`,
		poll, userID, choice)
	if err != nil {
		return fmt.Errorf("vote in card poll %s: %w", poll, err)
	}
	return nil
}

// CardPollTally counts poll's votes by choice, for options choices, and
// gives userID's choice, -1 for none.
func (s *Store) CardPollTally(ctx context.Context, poll string, userID int64, options int) (counts []int, mine int, err error) {
	rows, err := s.pool.Query(ctx, `
		SELECT choice, count(*), bool_or(user_id = $2) FROM card_poll_votes
		WHERE poll = $1 GROUP BY choice`, poll, userID)
	if err != nil {
		return nil, -1, fmt.Errorf("tally card poll %s: %w", poll, err)
	}
	defer rows.Close()
	counts, mine = make([]int, options), -1
	for rows.Next() {
		var choice, n int
		var theirs bool
		if err := rows.Scan(&choice, &n, &theirs); err != nil {
			return nil, -1, fmt.Errorf("tally card poll %s: %w", poll, err)
		}
		if choice < options {
			counts[choice] = n
		}
		if theirs {
			mine = choice
		}
	}
	if err := rows.Err(); err != nil {
		return nil, -1, fmt.Errorf("tally card poll %s: %w", poll, err)
	}
	return counts, mine, nil
}
