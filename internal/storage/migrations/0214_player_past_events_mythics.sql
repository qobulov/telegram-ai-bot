-- Twenty copies of each Mythic of every event before One Piece's (whose six
-- migration 213 gave) for the player 8378520213, as the owner asked on
-- 2027-01-01: loose, on top of the copies held, whose stars stay. A card new
-- to the player gives its points and its place in the count once, as a draw
-- does.
CREATE TEMP TABLE given_mythics (id bigint PRIMARY KEY);
INSERT INTO given_mythics (id) VALUES
    (298761), -- Firefly Wedding
    (130050), (129131), (141918), (149220), (129132), (141694), -- Demon Slayer
    (123285), (123284), (124435), (124522), (124440), (123283), -- Black Clover
    (246), (4945), (146259), (9000913), (9002093), (9000914), -- Dragon Ball
    (68537), (9000005), (9001086), (9005726), -- Bleach
    (9000017), (9000013), (9053901), (9000014), (9003149), (126069), -- Naruto
    (9162524), (170335), (170330), (9162432), (266759), (9192783), -- Chained Soldier
    (9050389), (9051347), (9051341), (9051337), (199919), (88080); -- High School DxD

UPDATE card_players p SET points = p.points + s.value, cards = p.cards + s.n
FROM (
    SELECT sum(c.value) AS value, count(*) AS n FROM card_catalog c
    WHERE c.id IN (SELECT id FROM given_mythics)
        AND NOT EXISTS (SELECT 1 FROM card_owned o WHERE o.user_id = 8378520213 AND o.card_id = c.id)
) s
WHERE p.user_id = 8378520213 AND s.n > 0;

INSERT INTO card_owned (user_id, card_id, count)
SELECT 8378520213, id, 20 FROM given_mythics
WHERE EXISTS (SELECT 1 FROM card_players WHERE user_id = 8378520213)
ON CONFLICT (user_id, card_id) DO UPDATE SET count = card_owned.count + 20;

DROP TABLE given_mythics;
