-- Dragon Ball's Mythics, as the owners asked on 2026-11-30 with the pictures
-- they sent: Goku in Ultra Instinct gets a new picture (he was Mythic
-- already), Vegeta (Majin Super Saiyan) rises from Legendary and Broly
-- (Legendary Super Saiyan) from Epic, with cards.CardOf's Mythic attack and
-- life (Vegeta tier A, Broly tier S, a tank) and 4000 points. The pictures
-- are 600x900 under new names, as art is cached for a month; their cut-outs
-- are under art/cut and their plates under art/plate, and each has its own
-- ki aura drawn by the app (SPECIAL's fx: ultra, ssj, legend).
--
-- From now on only the Dragon Ball event gives them (cards.Events, from
-- Wednesday 2026-12-02 13:00 in Tashkent), as the owners asked the same
-- day. So, as with Demon Slayer's (migration 132), all three are first
-- taken from everyone who holds them, while the cards keep their old value,
-- and each holder is sent a letter in the bag with tokens for each card
-- held, once a card however many copies, by the rarity it had: 200 for
-- Goku (Mythic), 100 for Vegeta (Legendary) and 50 for Broly (Epic).
-- The holders lose the points and the card from their count, the arena
-- teams with any are dropped (a team of cards not held cannot fight) and
-- open trades for any are called off.
INSERT INTO card_mail (user_id, note, tokens)
SELECT o.user_id,
       '🐉 Dragon Ball kartalari endi faqat Dragon Ball eventida tushadi (chorshanba, 2-dekabr, 13:00). Sizdagi '
           || string_agg(CASE o.card_id WHEN 246 THEN 'Goku' WHEN 913 THEN 'Vegeta' ELSE 'Broly' END, ', ' ORDER BY o.card_id)
           || ' uchun tokenlar:',
       sum(CASE o.card_id WHEN 246 THEN 200 WHEN 913 THEN 100 ELSE 50 END)
FROM card_owned o
WHERE o.card_id IN (246, 913, 4945) AND o.count > 0
GROUP BY o.user_id;

UPDATE card_players p SET points = greatest(p.points - s.value, 0), cards = greatest(p.cards - s.held, 0)
FROM (
    SELECT o.user_id, sum(c.value) AS value, count(*) AS held
    FROM card_owned o JOIN card_catalog c ON c.id = o.card_id
    WHERE o.card_id IN (246, 913, 4945) AND o.count > 0
    GROUP BY o.user_id
) s
WHERE p.user_id = s.user_id;

DELETE FROM card_owned WHERE card_id IN (246, 913, 4945);

DELETE FROM arena_teams WHERE front && ARRAY[246, 913, 4945]::bigint[] OR back && ARRAY[246, 913, 4945]::bigint[];

UPDATE card_trades SET status = 'off', done_at = now()
WHERE status = 'open' AND (give_card IN (246, 913, 4945) OR take_card IN (246, 913, 4945));

-- All three are made the strongest Mythics there are (cards.mythicBoost),
-- as the owners asked the same day.
UPDATE card_catalog SET rarity = 4, attack = 6860, health = 23320, value = 4000, updated_at = now() WHERE id = 246;
UPDATE card_catalog SET rarity = 4, attack = 6840, health = 23260, value = 4000, updated_at = now() WHERE id = 913;
UPDATE card_catalog SET rarity = 4, attack = 5660, health = 28310, value = 4000, updated_at = now() WHERE id = 4945;

INSERT INTO card_pictures (card_id, image_url) VALUES
    (246, '/kartalar/art/246m.jpg'),
    (913, '/kartalar/art/913m.jpg'),
    (4945, '/kartalar/art/4945m.jpg')
ON CONFLICT (card_id) DO UPDATE SET image_url = EXCLUDED.image_url;

UPDATE card_catalog c SET image_url = p.image_url, updated_at = now()
FROM card_pictures p WHERE p.card_id = c.id AND c.id IN (246, 913, 4945);
