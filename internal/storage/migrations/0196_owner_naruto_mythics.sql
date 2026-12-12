-- The Naruto event's six Mythics at ★5 for the owner (user 1688909825), as
-- they asked on 2026-12-12, held as if fused as migration 186 gave Bleach's:
-- eleven copies with the ten that raised each to ★5 melted, each card's
-- points and its place in the count given once. They asked too that their
-- cards below Mythic be taken away: their points and places in the count go
-- with them, their arena and mode teams with any are dropped and their open
-- trades giving one are called off. Nothing is done where the owner is not
-- a player (as in the tests' empty databases).
CREATE TEMP TABLE owner_naruto (id bigint PRIMARY KEY);
INSERT INTO owner_naruto (id) VALUES (9000017), (9000013), (9053901), (9000014), (9003149), (126069);

UPDATE card_players p SET points = p.points + s.value, cards = p.cards + s.n
FROM (
    SELECT sum(c.value) AS value, count(*) AS n FROM card_catalog c
    WHERE c.id IN (SELECT id FROM owner_naruto)
        AND NOT EXISTS (SELECT 1 FROM card_owned o WHERE o.user_id = 1688909825 AND o.card_id = c.id AND o.count > 0)
) s
WHERE p.user_id = 1688909825 AND s.n > 0;

INSERT INTO card_owned (user_id, card_id, count, melted, stars)
SELECT 1688909825, id, 11, 10, 5 FROM owner_naruto
WHERE EXISTS (SELECT 1 FROM card_players WHERE user_id = 1688909825)
    AND EXISTS (SELECT 1 FROM card_catalog c WHERE c.id = owner_naruto.id)
ON CONFLICT (user_id, card_id) DO UPDATE
SET count = greatest(card_owned.count, card_owned.melted + 1, 11),
    melted = greatest(card_owned.melted, 10), stars = 5;

DROP TABLE owner_naruto;

CREATE TEMP TABLE owner_lesser AS
SELECT o.card_id AS id FROM card_owned o JOIN card_catalog c ON c.id = o.card_id
WHERE o.user_id = 1688909825 AND c.rarity < 4;

UPDATE card_players p SET points = greatest(p.points - s.value, 0), cards = greatest(p.cards - s.n, 0)
FROM (
    SELECT sum(c.value) AS value, count(*) AS n
    FROM card_owned o JOIN card_catalog c ON c.id = o.card_id
    WHERE o.user_id = 1688909825 AND o.card_id IN (SELECT id FROM owner_lesser) AND o.count > 0
) s
WHERE p.user_id = 1688909825 AND s.n > 0;

DELETE FROM card_owned WHERE user_id = 1688909825 AND card_id IN (SELECT id FROM owner_lesser);

DELETE FROM arena_teams WHERE user_id = 1688909825
    AND (front && ARRAY(SELECT id FROM owner_lesser) OR back && ARRAY(SELECT id FROM owner_lesser));
DELETE FROM mode_teams WHERE user_id = 1688909825
    AND (front && ARRAY(SELECT id FROM owner_lesser) OR back && ARRAY(SELECT id FROM owner_lesser));

UPDATE card_trades SET status = 'off', done_at = now()
WHERE status = 'open' AND from_id = 1688909825 AND give_card IN (SELECT id FROM owner_lesser);

DROP TABLE owner_lesser;
