-- The arena week's place (ArenaWeekPlace, on every opening of the arena)
-- asks of each player whether they attacked since the week began: by
-- attacker and time, which the index by attacker and id could not answer
-- without reading all their battles (2026-12-01).
CREATE INDEX IF NOT EXISTS arena_battles_attacker_at_idx ON arena_battles (attacker, at);
