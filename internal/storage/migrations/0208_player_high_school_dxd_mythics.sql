-- Twelve copies of each of the High School DxD event's six Mythics for the
-- player 8378520213, as the owner asked on 2026-12-26: loose at ★1, so the
-- player fuses them as they like, on top of any copies held. A card new to
-- the player gives its points and its place in the count once, as a draw does.
CREATE TEMP TABLE given_mythics (id bigint PRIMARY KEY);
INSERT INTO given_mythics (id) VALUES (9050389), (9051347), (9051341), (9051337), (199919), (88080);

UPDATE card_players p SET points = p.points + s.value, cards = p.cards + s.n
FROM (
    SELECT sum(c.value) AS value, count(*) AS n FROM card_catalog c
    WHERE c.id IN (SELECT id FROM given_mythics)
        AND NOT EXISTS (SELECT 1 FROM card_owned o WHERE o.user_id = 8378520213 AND o.card_id = c.id)
) s
WHERE p.user_id = 8378520213 AND s.n > 0;

INSERT INTO card_owned (user_id, card_id, count)
SELECT 8378520213, id, 12 FROM given_mythics
WHERE EXISTS (SELECT 1 FROM card_players WHERE user_id = 8378520213)
ON CONFLICT (user_id, card_id) DO UPDATE SET count = card_owned.count + 12;

DROP TABLE given_mythics;
