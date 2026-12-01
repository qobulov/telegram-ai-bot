-- Vegeta (Majin Super Saiyan) is put away and his holders' copies become
-- Vegeta Destroyer's, as the owners asked on 2026-12-01: each keeps his
-- copies, stars, melted copies and the time he first got him, so his serial
-- stays; arena and mode teams with Vegeta have Vegeta Destroyer in his
-- place, and open trades for him are for Vegeta Destroyer. Both are worth
-- 4000 points, so no one's points or count of cards change. Nothing gives
-- Vegeta any more (storage.ArchivedCards); he keeps his catalog row, held
-- by no one. Each holder is told in a letter in the bag.
INSERT INTO card_mail (user_id, note)
SELECT user_id, '🐉 Sizdagi Vegeta kartasi Vegeta Destroyer (Ultra Ego) bilan almashtirildi: nusxalar va yulduzlar saqlandi.'
FROM card_owned WHERE card_id = 913 AND count > 0;

UPDATE card_owned SET card_id = 9000913
WHERE card_id = 913
  AND NOT EXISTS (SELECT 1 FROM card_owned d WHERE d.user_id = card_owned.user_id AND d.card_id = 9000913);

DELETE FROM card_owned WHERE card_id = 913;

UPDATE arena_teams SET front = array_replace(front, 913::bigint, 9000913::bigint), back = array_replace(back, 913::bigint, 9000913::bigint)
WHERE 913 = ANY(front) OR 913 = ANY(back);

UPDATE mode_teams SET front = array_replace(front, 913::bigint, 9000913::bigint), back = array_replace(back, 913::bigint, 9000913::bigint)
WHERE 913 = ANY(front) OR 913 = ANY(back);

UPDATE card_trades SET give_card = 9000913 WHERE status = 'open' AND give_card = 913;
UPDATE card_trades SET take_card = 9000913 WHERE status = 'open' AND take_card = 913;

UPDATE card_catalog SET drawn = drawn + coalesce((SELECT drawn FROM card_catalog WHERE id = 913), 0), updated_at = now() WHERE id = 9000913;
