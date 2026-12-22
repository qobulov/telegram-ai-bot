-- High School DxD's cards are taken from all who hold them, as every event's
-- anime (the owners asked for the event on 2026-12-22): only that event gives
-- them from now on (storage.EventAnimes), and the old Rias, Akeno,
-- Rossweisse, Xenovia, Asia and Irina are put away for their event cards
-- (storage.ArchivedCards). Each holder gets a letter in the bag with tokens
-- for each such card held, once a card however many copies, by its tier as
-- for Chained Soldier's (migration 202): 50 for a Legendary, 25 Epic, 10
-- Rare, 5 Common. The holders lose the card's points and the card from their
-- count, arena and mode teams with any are dropped and open trades for any
-- are called off. The letters come at once, as the cards go before the event
-- begins.
CREATE TEMP TABLE dxd_old AS
SELECT id FROM card_catalog
WHERE lower(anime) LIKE 'high school dxd%' AND id NOT IN (9050389, 9051347, 9051341, 9051337, 9051335, 9051339);

INSERT INTO card_mail (user_id, note, tokens)
SELECT o.user_id,
       '😈 High School DxD kartalari endi faqat High School DxD eventida tushadi (25-dekabr 18:00 dan). Sizdagi kartalar uchun tokenlar (Legendary 50, Epic 25, Rare 10, Common 5): '
           || string_agg(c.name, ', ' ORDER BY c.rarity DESC, c.name),
       sum(CASE c.rarity WHEN 4 THEN 75 WHEN 3 THEN 50 WHEN 2 THEN 25 WHEN 1 THEN 10 ELSE 5 END)
FROM card_owned o JOIN card_catalog c ON c.id = o.card_id
WHERE o.card_id IN (SELECT id FROM dxd_old) AND o.count > 0
GROUP BY o.user_id;

UPDATE card_players p SET points = greatest(p.points - s.value, 0), cards = greatest(p.cards - s.held, 0)
FROM (
    SELECT o.user_id, sum(c.value) AS value, count(*) AS held
    FROM card_owned o JOIN card_catalog c ON c.id = o.card_id
    WHERE o.card_id IN (SELECT id FROM dxd_old) AND o.count > 0
    GROUP BY o.user_id
) s
WHERE p.user_id = s.user_id;

DELETE FROM card_owned WHERE card_id IN (SELECT id FROM dxd_old);

DELETE FROM arena_teams WHERE front && ARRAY(SELECT id FROM dxd_old) OR back && ARRAY(SELECT id FROM dxd_old);
DELETE FROM mode_teams WHERE front && ARRAY(SELECT id FROM dxd_old) OR back && ARRAY(SELECT id FROM dxd_old);

UPDATE card_trades SET status = 'off', done_at = now()
WHERE status = 'open' AND (give_card IN (SELECT id FROM dxd_old) OR take_card IN (SELECT id FROM dxd_old));

DROP TABLE dxd_old;
