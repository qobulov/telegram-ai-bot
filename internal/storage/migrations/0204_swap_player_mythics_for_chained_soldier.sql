-- Player 8378520213's six least loved one-star Mythics no event gives
-- (Lancelot, Escanor, Spike Spiegel, Gon Freecss, Light Yagami and Mai
-- Sakurajima, one copy each; Satoko Kirigaya kept) are taken and the
-- Chained Soldier event's six Mythics given in their place, one copy each at
-- ★1, as the owners asked on 2026-12-18. A card is taken only as it was
-- then (one copy, ★1, none melted), and only while the player holds none of
-- the six; the points and the count change by what was taken and given, and
-- open trades for a taken card are called off.
CREATE TEMP TABLE swap_taken AS
SELECT o.card_id FROM card_owned o
WHERE o.user_id = 8378520213 AND o.card_id IN (265209, 90202, 1, 30, 80, 127222)
    AND o.count = 1 AND o.melted = 0 AND o.stars = 1
    AND NOT EXISTS (SELECT 1 FROM card_owned n WHERE n.user_id = 8378520213
        AND n.card_id IN (9162524, 170335, 170330, 9162432, 266759, 9192783));

CREATE TEMP TABLE swap_given AS
SELECT c.id AS card_id, c.value FROM card_catalog c
WHERE c.id IN (9162524, 170335, 170330, 9162432, 266759, 9192783)
    AND (SELECT count(*) FROM swap_taken) = 6;

UPDATE card_players p
SET points = greatest(p.points
        - (SELECT coalesce(sum(c.value), 0) FROM card_catalog c WHERE c.id IN (SELECT card_id FROM swap_taken))
        + (SELECT coalesce(sum(value), 0) FROM swap_given), 0),
    cards = greatest(p.cards - (SELECT count(*) FROM swap_taken) + (SELECT count(*) FROM swap_given), 0)
WHERE p.user_id = 8378520213 AND (SELECT count(*) FROM swap_given) = 6;

DELETE FROM card_owned
WHERE user_id = 8378520213 AND card_id IN (SELECT card_id FROM swap_taken)
    AND (SELECT count(*) FROM swap_given) = 6;

INSERT INTO card_owned (user_id, card_id, count, melted, stars)
SELECT 8378520213, card_id, 1, 0, 1 FROM swap_given
ON CONFLICT (user_id, card_id) DO NOTHING;

UPDATE card_trades SET status = 'off', done_at = now()
WHERE status = 'open' AND (from_id = 8378520213 OR to_id = 8378520213)
    AND (give_card IN (SELECT card_id FROM swap_taken) OR take_card IN (SELECT card_id FROM swap_taken))
    AND (SELECT count(*) FROM swap_given) = 6;

DROP TABLE swap_taken;
DROP TABLE swap_given;
