-- A poll asks the cards app's players one question (cards.Polls); each
-- player has one vote a poll and may change it while the poll runs
-- (2026-12-03: whether time-limited cards become seasonal, reset each season).
CREATE TABLE IF NOT EXISTS card_poll_votes (
    poll     text        NOT NULL,
    user_id  bigint      NOT NULL,
    choice   smallint    NOT NULL CHECK (choice >= 0),
    voted_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (poll, user_id)
);
