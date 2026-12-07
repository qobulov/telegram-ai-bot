-- Bleach's cards are taken from all who hold them, as the owners asked on
-- 2026-12-07 as its event began: only that event gives them from now on
-- (storage.BleachCards and storage.BleachClosed). Each holder gets a letter
-- in the bag with tokens for each such card held, once a card however many
-- copies (as migration 156 paid), by its rarity: 150 for a Mythic, 100
-- Legendary, 50 Epic, 25 Rare, 10 Common. Yhwach is paid as the Common he
-- was before migration 180 made him the event's Mythic. The holders lose
-- the card's points and the card from their count, arena and mode teams
-- with any are dropped (a team of cards not held cannot fight) and open
-- trades for any are called off.
CREATE TEMP TABLE bleach_cards (id bigint PRIMARY KEY);
INSERT INTO bleach_cards (id) VALUES
    (5), (210), (909), (1081), (6), (245), (907), (908), (1080), (1086), (7), (564), (575), (904), (905), (906),
    (910), (911), (1084), (1087), (1088), (1089), (1095), (1151), (1168), (3100), (3212), (3217), (3845), (4730), (5726), (39609),
    (68537), (9000005), (9001086), (9005726);

INSERT INTO card_mail (user_id, note, tokens)
SELECT o.user_id,
       '💀 Bleach kartalari endi faqat Bleach eventida tushadi. Sizdagi kartalar uchun tokenlar (Mythic 150, Legendary 100, Epic 50, Rare 25, Common 10): '
           || string_agg(c.name, ', ' ORDER BY c.rarity DESC, c.name),
       sum(CASE WHEN c.id = 68537 THEN 10 ELSE CASE c.rarity WHEN 4 THEN 150 WHEN 3 THEN 100 WHEN 2 THEN 50 WHEN 1 THEN 25 ELSE 10 END END)
FROM card_owned o JOIN card_catalog c ON c.id = o.card_id
WHERE o.card_id IN (SELECT id FROM bleach_cards) AND o.count > 0
GROUP BY o.user_id;

UPDATE card_players p SET points = greatest(p.points - s.value, 0), cards = greatest(p.cards - s.held, 0)
FROM (
    SELECT o.user_id, sum(c.value) AS value, count(*) AS held
    FROM card_owned o JOIN card_catalog c ON c.id = o.card_id
    WHERE o.card_id IN (SELECT id FROM bleach_cards) AND o.count > 0
    GROUP BY o.user_id
) s
WHERE p.user_id = s.user_id;

DELETE FROM card_owned WHERE card_id IN (SELECT id FROM bleach_cards);

DELETE FROM arena_teams WHERE front && ARRAY(SELECT id FROM bleach_cards) OR back && ARRAY(SELECT id FROM bleach_cards);
DELETE FROM mode_teams WHERE front && ARRAY(SELECT id FROM bleach_cards) OR back && ARRAY(SELECT id FROM bleach_cards);

UPDATE card_trades SET status = 'off', done_at = now()
WHERE status = 'open' AND (give_card IN (SELECT id FROM bleach_cards) OR take_card IN (SELECT id FROM bleach_cards));

DROP TABLE bleach_cards;
