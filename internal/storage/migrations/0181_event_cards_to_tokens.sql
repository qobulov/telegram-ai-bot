-- Every card only an event gives is taken from all who hold it, as the
-- owners asked on 2026-12-07 before the Bleach event: Demon Slayer's,
-- Black Clover's (its Mythics and its thirteen closed cards) and Dragon
-- Ball's. Each holder gets a letter in the bag with tokens for each such
-- card held, once a card however many copies (as migration 156 paid), by
-- its rarity: 150 for a Mythic, 100 Legendary, 50 Epic, 25 Rare, 10 Common.
-- The holders lose the card's points and the card from their count, arena
-- and mode teams with any are dropped (a team of cards not held cannot
-- fight) and open trades for any are called off. Bleach's cards are left
-- alone: its event may have begun by the time this runs.
CREATE TEMP TABLE event_only (id bigint PRIMARY KEY);
INSERT INTO event_only (id) VALUES
    (130050), (129131), (141918), (149220), (129132), (141694),
    (123285), (123284), (124435), (124522), (124440), (123283),
    (124449), (126948), (124459), (124436), (124447), (124438), (124433), (124434), (187268), (124439),
    (192196), (124521), (124442),
    (246), (4945), (146259), (9000913), (9002093), (9000914), (913);

INSERT INTO card_mail (user_id, note, tokens)
SELECT o.user_id,
       '🎴 Event kartalari hammadan olindi, o''rniga tokenlar (Mythic 150, Legendary 100, Epic 50, Rare 25, Common 10): '
           || string_agg(c.name, ', ' ORDER BY c.rarity DESC, c.name),
       sum(CASE c.rarity WHEN 4 THEN 150 WHEN 3 THEN 100 WHEN 2 THEN 50 WHEN 1 THEN 25 ELSE 10 END)
FROM card_owned o JOIN card_catalog c ON c.id = o.card_id
WHERE o.card_id IN (SELECT id FROM event_only) AND o.count > 0
GROUP BY o.user_id;

UPDATE card_players p SET points = greatest(p.points - s.value, 0), cards = greatest(p.cards - s.held, 0)
FROM (
    SELECT o.user_id, sum(c.value) AS value, count(*) AS held
    FROM card_owned o JOIN card_catalog c ON c.id = o.card_id
    WHERE o.card_id IN (SELECT id FROM event_only) AND o.count > 0
    GROUP BY o.user_id
) s
WHERE p.user_id = s.user_id;

DELETE FROM card_owned WHERE card_id IN (SELECT id FROM event_only);

DELETE FROM arena_teams WHERE front && ARRAY(SELECT id FROM event_only) OR back && ARRAY(SELECT id FROM event_only);
DELETE FROM mode_teams WHERE front && ARRAY(SELECT id FROM event_only) OR back && ARRAY(SELECT id FROM event_only);

UPDATE card_trades SET status = 'off', done_at = now()
WHERE status = 'open' AND (give_card IN (SELECT id FROM event_only) OR take_card IN (SELECT id FROM event_only));

DROP TABLE event_only;
