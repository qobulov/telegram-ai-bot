-- Lighter reads and writes, as the owners asked after reading the database's
-- statistics on 2026-12-03.

-- ExchangesElsewhere finds the bot's answer to each question by the
-- question's Telegram id; with only (conversation_id, id) it read a group's
-- whole conversation for each, some 6 000 rows, and took 180 ms.
CREATE INDEX IF NOT EXISTS messages_answers_idx
    ON messages (conversation_id, reply_to_message_id) WHERE role = 'assistant';

-- No query reads them (none in nine days of statistics), while every trade
-- done or taken off wrote to them.
DROP INDEX IF EXISTS card_trades_from_idx;
DROP INDEX IF EXISTS card_trades_to_idx;

-- A player's cards are counted and serialled by index alone only where the
-- table's pages are marked all-visible, which vacuum does: with the default
-- a fifth of 120 000 rows had to change first, and the serial counts went
-- to the table for nearly every row (2 439 heap fetches of 2 457).
ALTER TABLE card_owned SET (
    autovacuum_vacuum_scale_factor = 0.02,
    autovacuum_vacuum_insert_scale_factor = 0.02,
    autovacuum_analyze_scale_factor = 0.02
);
