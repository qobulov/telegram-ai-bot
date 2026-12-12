-- The old Naruto Uzumaki is put away too (storage.ArchivedCards), as the
-- owners asked on 2026-12-12 once the Naruto event began: his Six Paths form
-- takes his place. Each holder gets a letter in the bag with 75 tokens, once
-- however many copies, the Mythic's share of the tiers migration 191 paid
-- (Legendary 50, Epic 25, Rare 10, Common 5). The holders lose his points
-- and the card from their count, arena and mode teams with him are dropped
-- (a team of cards not held cannot fight) and open trades for him are
-- called off.
INSERT INTO card_mail (user_id, note, tokens)
SELECT o.user_id, '🍥 Eski Naruto Uzumaki o''rniga Naruto eventida Naruto (Six Paths) chiqdi. Sizdagi karta uchun tokenlar (Mythic 75)', 75
FROM card_owned o
WHERE o.card_id = 17 AND o.count > 0;

UPDATE card_players p SET points = greatest(p.points - c.value, 0), cards = greatest(p.cards - 1, 0)
FROM card_owned o, card_catalog c
WHERE o.card_id = 17 AND o.count > 0 AND c.id = 17 AND p.user_id = o.user_id;

DELETE FROM card_owned WHERE card_id = 17;

DELETE FROM arena_teams WHERE 17 = ANY(front) OR 17 = ANY(back);
DELETE FROM mode_teams WHERE 17 = ANY(front) OR 17 = ANY(back);

UPDATE card_trades SET status = 'off', done_at = now()
WHERE status = 'open' AND (give_card = 17 OR take_card = 17);
