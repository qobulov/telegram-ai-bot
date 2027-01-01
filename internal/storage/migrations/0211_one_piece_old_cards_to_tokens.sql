-- One Piece's cards are taken from all who hold them, as every event's anime
-- (the owners asked for the event on 2027-01-01): only that event gives them
-- from now on (storage.EventAnimes), and the old Luffy, Zoro, Shanks, Boa
-- Hancock and Yamato are put away for their event cards
-- (storage.ArchivedCards). Imu and Joy Boy, Mythics no event card takes the
-- place of, stay with their holders. Each holder gets a letter in the bag
-- with tokens for each such card held, once a card however many copies, by
-- its tier as for Naruto's (migrations 191 and 194): 75 for a Mythic, 50
-- Legendary, 25 Epic, 10 Rare, 5 Common. The holders lose the card's points
-- and the card from their count, arena and mode teams with any are dropped
-- and open trades for any are called off.
CREATE TEMP TABLE op_old AS
SELECT id FROM card_catalog
WHERE lower(anime) LIKE 'one piece%' AND id NOT IN (128130, 341936, 9000040, 9000062, 9000727, 9016342, 9176840, 46109);

INSERT INTO card_mail (user_id, note, tokens)
SELECT o.user_id,
       '🏴‍☠️ One Piece kartalari endi faqat One Piece eventida tushadi. Sizdagi kartalar uchun tokenlar (Mythic 75, Legendary 50, Epic 25, Rare 10, Common 5): '
           || string_agg(c.name, ', ' ORDER BY c.rarity DESC, c.name),
       sum(CASE c.rarity WHEN 4 THEN 75 WHEN 3 THEN 50 WHEN 2 THEN 25 WHEN 1 THEN 10 ELSE 5 END)
FROM card_owned o JOIN card_catalog c ON c.id = o.card_id
WHERE o.card_id IN (SELECT id FROM op_old) AND o.count > 0
GROUP BY o.user_id;

UPDATE card_players p SET points = greatest(p.points - s.value, 0), cards = greatest(p.cards - s.held, 0)
FROM (
    SELECT o.user_id, sum(c.value) AS value, count(*) AS held
    FROM card_owned o JOIN card_catalog c ON c.id = o.card_id
    WHERE o.card_id IN (SELECT id FROM op_old) AND o.count > 0
    GROUP BY o.user_id
) s
WHERE p.user_id = s.user_id;

DELETE FROM card_owned WHERE card_id IN (SELECT id FROM op_old);

DELETE FROM arena_teams WHERE front && ARRAY(SELECT id FROM op_old) OR back && ARRAY(SELECT id FROM op_old);
DELETE FROM mode_teams WHERE front && ARRAY(SELECT id FROM op_old) OR back && ARRAY(SELECT id FROM op_old);

UPDATE card_trades SET status = 'off', done_at = now()
WHERE status = 'open' AND (give_card IN (SELECT id FROM op_old) OR take_card IN (SELECT id FROM op_old));

DROP TABLE op_old;
