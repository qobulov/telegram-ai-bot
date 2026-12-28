-- Twelve copies of every Mythic for the player 8378520213, as the owner asked
-- on 2026-12-28: loose, on top of the copies held, whose stars stay. Left out
-- are High School DxD's six, given two days before (migration 208), and the
-- two put away, which no one is to hold: Vegeta and Naruto Uzumaki
-- (storage.ArchivedCards). A card new to the player gives its points and its
-- place in the count once, as a draw does.
CREATE TEMP TABLE given_mythics AS
SELECT id, value FROM card_catalog
WHERE rarity = 4 AND id NOT IN (913, 17, 9050389, 9051347, 9051341, 9051337, 199919, 88080);

UPDATE card_players p SET points = p.points + s.value, cards = p.cards + s.n
FROM (
    SELECT sum(g.value) AS value, count(*) AS n FROM given_mythics g
    WHERE NOT EXISTS (SELECT 1 FROM card_owned o WHERE o.user_id = 8378520213 AND o.card_id = g.id)
) s
WHERE p.user_id = 8378520213 AND s.n > 0;

INSERT INTO card_owned (user_id, card_id, count)
SELECT 8378520213, id, 12 FROM given_mythics
WHERE EXISTS (SELECT 1 FROM card_players WHERE user_id = 8378520213)
ON CONFLICT (user_id, card_id) DO UPDATE SET count = card_owned.count + 12;

DROP TABLE given_mythics;
