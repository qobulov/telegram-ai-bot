-- Yhwach and Yamamoto (Bankai) cut again with their arms (Yhwach's sleeves
-- and cape, Yamamoto's fist in its flame), their plates left with no part
-- of them, as the owners asked on 2026-12-07. Art is cached for a month,
-- and the cut-outs, plates and glows are named for the picture, so the
-- pictures get new names for the new ones to be fetched.
INSERT INTO card_pictures (card_id, image_url) VALUES
    (68537, '/kartalar/art/68537m2.jpg'),
    (9005726, '/kartalar/art/9005726m2.jpg')
ON CONFLICT (card_id) DO UPDATE SET image_url = EXCLUDED.image_url;

UPDATE card_catalog c SET image_url = p.image_url, updated_at = now()
FROM card_pictures p WHERE p.card_id = c.id AND c.id IN (68537, 9005726);
