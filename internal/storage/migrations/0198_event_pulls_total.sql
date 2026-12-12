-- Each event counts a player's pulls in all beside those in a row, which the
-- shop shows by the event, as the owners asked on 2026-12-12. Pulls before
-- were not kept, so a count starts at the pulls in a row it has: those
-- since the last of the event's cards, all of them for most players of the
-- Naruto event, begun that evening.
ALTER TABLE card_event_pulls ADD COLUMN IF NOT EXISTS total INTEGER NOT NULL DEFAULT 0;
UPDATE card_event_pulls SET total = pulls WHERE total < pulls;
