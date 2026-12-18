-- The Chained Soldier event's six Mythics at ★5 for the owner (user
-- 1688909825), as they asked on 2026-12-18: held as if fused, eleven copies with the ten that
-- raised it to ★5 melted (cards.FuseCost), each card's points and its place
-- in the count given once, as a draw gives them.
CREATE TEMP TABLE owner_mythics (id bigint PRIMARY KEY);
INSERT INTO owner_mythics (id) VALUES (9162524), (170335), (170330), (9162432), (266759), (9192783);

UPDATE card_players p SET points = p.points + s.value, cards = p.cards + s.n
FROM (
    SELECT sum(c.value) AS value, count(*) AS n FROM card_catalog c
    WHERE c.id IN (SELECT id FROM owner_mythics)
        AND NOT EXISTS (SELECT 1 FROM card_owned o WHERE o.user_id = 1688909825 AND o.card_id = c.id)
) s
WHERE p.user_id = 1688909825 AND s.n > 0;

INSERT INTO card_owned (user_id, card_id, count, melted, stars)
SELECT 1688909825, id, 11, 10, 5 FROM owner_mythics
WHERE EXISTS (SELECT 1 FROM card_players WHERE user_id = 1688909825)
ON CONFLICT (user_id, card_id) DO UPDATE
SET count = greatest(card_owned.count, card_owned.melted + 1, 11),
    melted = greatest(card_owned.melted, 10), stars = 5;

DROP TABLE owner_mythics;
