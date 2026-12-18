-- Chained Soldier's cards are taken from all who hold them, as the owners
-- asked on 2026-12-18 with the Chained Soldier event: only that event gives
-- them from now on (storage.EventAnimes), and the old Kyouka Uzen, Tenka
-- Izumo and Ren Yamashiro are put away for their event forms
-- (storage.ArchivedCards). Each holder gets a letter in the bag with tokens
-- for each such card held, once a card however many copies, by its tier as
-- for Naruto's (migration 191): 50 for a Legendary, 25 Epic, 10 Rare, 5
-- Common. The holders lose the card's points and the card from their count,
-- arena and mode teams with any are dropped and open trades for any are
-- called off. The letters are dated 2026-12-18 18:00 in Tashkent, when the
-- event starts, and the bag shows none before (CardMailbox), as the owners
-- asked that the event stay unseen until then.
CREATE TEMP TABLE cs_old AS
SELECT id FROM card_catalog
WHERE lower(anime) LIKE 'chained soldier%' AND id NOT IN (9162524, 170335, 170330, 9162432, 266759, 9192783);

INSERT INTO card_mail (user_id, note, tokens, created_at)
SELECT o.user_id,
       '⛓️ Chained Soldier kartalari endi faqat Chained Soldier eventida tushadi. Sizdagi kartalar uchun tokenlar (Legendary 50, Epic 25, Rare 10, Common 5): '
           || string_agg(c.name, ', ' ORDER BY c.rarity DESC, c.name),
       sum(CASE c.rarity WHEN 4 THEN 75 WHEN 3 THEN 50 WHEN 2 THEN 25 WHEN 1 THEN 10 ELSE 5 END),
       timestamptz '2026-12-18 18:00:00+05'
FROM card_owned o JOIN card_catalog c ON c.id = o.card_id
WHERE o.card_id IN (SELECT id FROM cs_old) AND o.count > 0
GROUP BY o.user_id;

UPDATE card_players p SET points = greatest(p.points - s.value, 0), cards = greatest(p.cards - s.held, 0)
FROM (
    SELECT o.user_id, sum(c.value) AS value, count(*) AS held
    FROM card_owned o JOIN card_catalog c ON c.id = o.card_id
    WHERE o.card_id IN (SELECT id FROM cs_old) AND o.count > 0
    GROUP BY o.user_id
) s
WHERE p.user_id = s.user_id;

DELETE FROM card_owned WHERE card_id IN (SELECT id FROM cs_old);

DELETE FROM arena_teams WHERE front && ARRAY(SELECT id FROM cs_old) OR back && ARRAY(SELECT id FROM cs_old);
DELETE FROM mode_teams WHERE front && ARRAY(SELECT id FROM cs_old) OR back && ARRAY(SELECT id FROM cs_old);

UPDATE card_trades SET status = 'off', done_at = now()
WHERE status = 'open' AND (give_card IN (SELECT id FROM cs_old) OR take_card IN (SELECT id FROM cs_old));

DROP TABLE cs_old;
