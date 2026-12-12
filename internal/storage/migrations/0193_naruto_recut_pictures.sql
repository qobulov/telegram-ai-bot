-- Obito (Ten-Tails) and Madara (Rikudō) cut again, Obito with his legs
-- between his coat's tails and Madara with the hair that streams to his
-- left, their plates left with no part of them, as the owners asked on
-- 2026-12-12. Art is cached for a month, and the cut-outs, plates and glows
-- are named for the picture, so the pictures get new names for the new ones
-- to be fetched (as migration 184 did for Bleach's).
INSERT INTO card_pictures (card_id, image_url) VALUES
    (9003149, '/kartalar/art/9003149m2.jpg'),
    (9053901, '/kartalar/art/9053901m2.jpg')
ON CONFLICT (card_id) DO UPDATE SET image_url = EXCLUDED.image_url;

UPDATE card_catalog c SET image_url = p.image_url, updated_at = now()
FROM card_pictures p WHERE p.card_id = c.id AND c.id IN (9003149, 9053901);
