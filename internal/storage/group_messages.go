package storage

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// GroupMessage is one message seen in a group.
type GroupMessage struct {
	ChatID int64
	// ChatTitle and ChatUsername update the group's entry in groups. The
	// bot's own messages leave them empty, which keeps what is stored.
	ChatTitle    string
	ChatUsername string
	MessageID    int64
	AuthorID     int64
	AuthorName   string
	Text         string
	SentAt       time.Time
}

// AppendGroupMessage records a group message for the log, and notes the
// group as one the bot is in.
//
// A message already logged in that chat is not logged again: Telegram
// redelivers an update when the bot was slow to answer it, and the second
// delivery must not repeat the line. Redeliveries come within minutes, so
// only the last day is checked, which the (chat_id, created_at) index keeps
// cheap. The bot's own lines have no message ID and are always added.
func (s *Store) AppendGroupMessage(ctx context.Context, m GroupMessage) error {
	_, err := s.pool.Exec(ctx, `
		WITH seen AS (
			INSERT INTO groups (chat_id, title, username) VALUES ($1, $6, nullif($7, ''))
			ON CONFLICT (chat_id) DO UPDATE
			SET title = coalesce(nullif(EXCLUDED.title, ''), groups.title),
			    username = CASE WHEN EXCLUDED.title = '' THEN groups.username ELSE EXCLUDED.username END,
			    last_seen_at = now()
			-- The group's row is written when its name changed or it was
			-- last seen minutes ago, not on every message (27 000 writes
			-- for 58 groups, 2026-12-03).
			WHERE groups.last_seen_at < now() - interval '5 minutes'
			   OR (nullif(EXCLUDED.title, '') IS NOT NULL
			       AND (groups.title, groups.username) IS DISTINCT FROM (EXCLUDED.title, EXCLUDED.username))
		)
		INSERT INTO group_messages (chat_id, message_id, author_id, author_name, text)
		SELECT $1, $2, $3, $4, $5
		WHERE $2::bigint IS NULL OR NOT EXISTS (
			SELECT 1 FROM group_messages
			WHERE chat_id = $1 AND message_id = $2 AND created_at > now() - interval '1 day')`,
		m.ChatID, nonZero(m.MessageID), nonZero(m.AuthorID), m.AuthorName, m.Text, m.ChatTitle, m.ChatUsername)
	if err != nil {
		return fmt.Errorf("storage: append group message: %w", err)
	}
	return nil
}

// GroupMessagesSince returns up to limit of a group's newest messages sent
// at or after since, oldest first: the whole log, for the statistics, the
// flood guard and the owners.
func (s *Store) GroupMessagesSince(ctx context.Context, chatID int64, since time.Time, limit int) ([]GroupMessage, error) {
	return s.groupMessages(ctx, chatID, since, limit, false)
}

// GroupContextSince is GroupMessagesSince for what the bot reads back when
// it answers: nothing from before the group last muted or unmuted it, so
// that what was said before or during a mute never resurfaces. The log
// itself is kept, for the statistics (it used to be wiped on each change).
func (s *Store) GroupContextSince(ctx context.Context, chatID int64, since time.Time, limit int) ([]GroupMessage, error) {
	return s.groupMessages(ctx, chatID, since, limit, true)
}

func (s *Store) groupMessages(ctx context.Context, chatID int64, since time.Time, limit int, afterMute bool) ([]GroupMessage, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT chat_id, coalesce(message_id, 0), coalesce(author_id, 0), author_name, text, created_at
		FROM (
			SELECT * FROM group_messages
			WHERE chat_id = $1 AND created_at >= $2
				AND (NOT $4 OR created_at >= coalesce((SELECT updated_at FROM chats WHERE chat_id = $1), $2))
			ORDER BY created_at DESC, id DESC
			LIMIT $3
		) recent
		ORDER BY created_at, id`, chatID, since, limit, afterMute)
	if err != nil {
		return nil, fmt.Errorf("storage: read group messages: %w", err)
	}
	messages, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (GroupMessage, error) {
		var m GroupMessage
		err := row.Scan(&m.ChatID, &m.MessageID, &m.AuthorID, &m.AuthorName, &m.Text, &m.SentAt)
		return m, err
	})
	if err != nil {
		return nil, fmt.Errorf("storage: read group messages: %w", err)
	}
	return messages, nil
}

// AuthorMessageIDs returns the Telegram IDs of up to limit messages one
// member wrote in a group at or after since, as the log has them, oldest
// first: what purge deletes. The bot's own lines have no ID and are none.
func (s *Store) AuthorMessageIDs(ctx context.Context, chatID, authorID int64, since time.Time, limit int) ([]int64, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT message_id FROM (
			SELECT DISTINCT message_id FROM group_messages
			WHERE chat_id = $1 AND author_id = $2 AND created_at >= $3 AND message_id IS NOT NULL
			ORDER BY message_id DESC
			LIMIT $4
		) newest
		ORDER BY message_id`, chatID, authorID, since, limit)
	if err != nil {
		return nil, fmt.Errorf("storage: read an author's message IDs: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return nil, fmt.Errorf("storage: read an author's message IDs: %w", err)
	}
	return ids, nil
}

// AuthorTextsSince returns the texts of up to limit of the newest messages
// one member wrote in a group at or after since, newest first: what a name
// call typed in Cyrillic reads to tell the language its sender writes. The
// (chat_id, created_at) index keeps the read to the chat's rows since then,
// so since also bounds the scan for a member who has not written lately.
func (s *Store) AuthorTextsSince(ctx context.Context, chatID, authorID int64, since time.Time, limit int) ([]string, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT text FROM group_messages
		WHERE chat_id = $1 AND created_at >= $3 AND author_id = $2
		ORDER BY created_at DESC, id DESC
		LIMIT $4`, chatID, authorID, since, limit)
	if err != nil {
		return nil, fmt.Errorf("storage: read an author's texts: %w", err)
	}
	texts, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("storage: read an author's texts: %w", err)
	}
	return texts, nil
}

// AuthorMessageCount counts one member's logged messages in a group, up to
// limit: whether they wrote at least that many is all the newcomer guard
// asks, so the count stops there.
func (s *Store) AuthorMessageCount(ctx context.Context, chatID, authorID int64, limit int) (int, error) {
	var count int
	err := s.pool.QueryRow(ctx, `
		SELECT count(*) FROM (
			SELECT 1 FROM group_messages WHERE chat_id = $1 AND author_id = $2 LIMIT $3
		) found`, chatID, authorID, limit).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("storage: count an author's messages: %w", err)
	}
	return count, nil
}

// ExpireQuietGroups removes the logged messages older than before in the
// groups the bot has not answered since quietSince: where nobody talks to it,
// the log serves only the week's statistics, and one group of that kind held
// over a third of all messages. It reports how many it removed.
func (s *Store) ExpireQuietGroups(ctx context.Context, before, quietSince time.Time) (int64, error) {
	tag, err := s.pool.Exec(ctx, `
		DELETE FROM group_messages m
		WHERE m.created_at < $1
		  AND NOT EXISTS (SELECT 1 FROM group_replies r WHERE r.chat_id = m.chat_id AND r.created_at >= $2)`,
		before, quietSince)
	if err != nil {
		return 0, fmt.Errorf("storage: expire quiet groups: %w", err)
	}
	return tag.RowsAffected(), nil
}

// ExpireGroupsWithoutAI removes the logged messages older than before in the
// groups whose owners did not turn AI on: the owners keep nothing of those,
// and their lines, kept without words for the flood guard alone, are needed
// for a minute. It reports how many it removed.
func (s *Store) ExpireGroupsWithoutAI(ctx context.Context, before time.Time) (int64, error) {
	tag, err := s.pool.Exec(ctx, `
		DELETE FROM group_messages m
		WHERE m.created_at < $1
		  AND NOT EXISTS (SELECT 1 FROM group_settings g WHERE g.chat_id = m.chat_id AND g.key = $2 AND g.value = 'on')`,
		before, SettingAI)
	if err != nil {
		return 0, fmt.Errorf("storage: expire groups without AI: %w", err)
	}
	return tag.RowsAffected(), nil
}

// ClearGroupMessages deletes a group's logged messages.
func (s *Store) ClearGroupMessages(ctx context.Context, chatID int64) error {
	if _, err := s.pool.Exec(ctx, `DELETE FROM group_messages WHERE chat_id = $1`, chatID); err != nil {
		return fmt.Errorf("storage: clear group messages: %w", err)
	}
	return nil
}

// AuthorByUsername returns the member of the group chatID known by the
// @username: from the member list, or else the last author under it in the
// day's log ("Ann @ann"); ErrUnknownAuthor when there is none. It is only a lead: the caller must have Telegram confirm
// the account still has that username, since usernames change hands.
func (s *Store) AuthorByUsername(ctx context.Context, chatID int64, username string) (int64, error) {
	username = strings.ToLower(username)
	if !isUsername(username) {
		return 0, ErrUnknownAuthor
	}
	// The member list keeps each member's current username for good; the
	// day's log only for a day, and it is read when the list has nobody.
	var id int64
	err := s.pool.QueryRow(ctx, `
		SELECT user_id FROM (
			(SELECT user_id, 1 AS source FROM group_members
			 WHERE chat_id = $1 AND lower(username) = $2
			 ORDER BY last_seen_at DESC LIMIT 1)
			UNION ALL
			(SELECT author_id, 2 FROM group_messages
			 WHERE chat_id = $1 AND author_id IS NOT NULL
			   AND lower(author_name) ~ ('(^|\s)@' || $2 || '(\s|$)')
			 ORDER BY id DESC LIMIT 1)
		) found
		ORDER BY source
		LIMIT 1`, chatID, username).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrUnknownAuthor
	}
	if err != nil {
		return 0, fmt.Errorf("storage: author by username: %w", err)
	}
	return id, nil
}

// isUsername reports a Telegram username: 4 to 32 letters, digits and
// underscores. Only such text goes into the pattern above.
func isUsername(s string) bool {
	if len(s) < 4 || len(s) > 32 {
		return false
	}
	for _, r := range s {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '_' {
			return false
		}
	}
	return true
}
