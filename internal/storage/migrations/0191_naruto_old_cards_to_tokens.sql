-- Naruto's cards are taken from all who hold them, as the owners asked on
-- 2026-12-12 with the Naruto event: only that event gives them from now on
-- (storage.EventAnimes), and the old Sasuke, Itachi, Madara and Tobi are put
-- away for their event forms (storage.ArchivedCards). Naruto Uzumaki stays
-- with his holders, as they asked, and so do the event's own six. Each
-- holder gets a letter in the bag with tokens for each such card held, once
-- a card however many copies, by its tier as the owners set: 50 for a
-- Legendary, 25 Epic, 10 Rare, 5 Common (Naruto has no other Mythic). The
-- holders lose the card's points and the card from their count, arena and
-- mode teams with any are dropped (a team of cards not held cannot fight)
-- and open trades for any are called off.
CREATE TEMP TABLE naruto_old AS
SELECT id FROM card_catalog
WHERE lower(anime) LIKE 'naruto%' AND id NOT IN (17, 9000017, 9000013, 9053901, 9000014, 9003149, 126069);

INSERT INTO card_mail (user_id, note, tokens)
SELECT o.user_id,
       '🍥 Naruto kartalari endi faqat Naruto eventida tushadi. Sizdagi kartalar uchun tokenlar (Legendary 50, Epic 25, Rare 10, Common 5): '
           || string_agg(c.name, ', ' ORDER BY c.rarity DESC, c.name),
       sum(CASE c.rarity WHEN 4 THEN 75 WHEN 3 THEN 50 WHEN 2 THEN 25 WHEN 1 THEN 10 ELSE 5 END)
FROM card_owned o JOIN card_catalog c ON c.id = o.card_id
WHERE o.card_id IN (SELECT id FROM naruto_old) AND o.count > 0
GROUP BY o.user_id;

UPDATE card_players p SET points = greatest(p.points - s.value, 0), cards = greatest(p.cards - s.held, 0)
FROM (
    SELECT o.user_id, sum(c.value) AS value, count(*) AS held
    FROM card_owned o JOIN card_catalog c ON c.id = o.card_id
    WHERE o.card_id IN (SELECT id FROM naruto_old) AND o.count > 0
    GROUP BY o.user_id
) s
WHERE p.user_id = s.user_id;

DELETE FROM card_owned WHERE card_id IN (SELECT id FROM naruto_old);

DELETE FROM arena_teams WHERE front && ARRAY(SELECT id FROM naruto_old) OR back && ARRAY(SELECT id FROM naruto_old);
DELETE FROM mode_teams WHERE front && ARRAY(SELECT id FROM naruto_old) OR back && ARRAY(SELECT id FROM naruto_old);

UPDATE card_trades SET status = 'off', done_at = now()
WHERE status = 'open' AND (give_card IN (SELECT id FROM naruto_old) OR take_card IN (SELECT id FROM naruto_old));

DROP TABLE naruto_old;
