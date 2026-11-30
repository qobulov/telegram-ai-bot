-- card_owned had only its key, (user_id, card_id), so a limited card's
-- serial, counted among its holders by card_id in the order they got it,
-- read all 84 000 rows each time a collection was shown: some 120 000
-- times, up to ten seconds at once, when the database ran out of memory on
-- 2026-11-30. This index finds a card's holders in that order.
CREATE INDEX IF NOT EXISTS card_owned_card_first_idx ON card_owned (card_id, first_at, user_id);
