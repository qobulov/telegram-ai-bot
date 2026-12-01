-- Vegeta's hair purple, as the owners asked on 2026-12-01: his picture,
-- cut-outs and plate are recoloured, the picture under a new name, as art
-- is cached for a month and the cut-outs are named for it.
INSERT INTO card_pictures (card_id, image_url) VALUES (913, '/kartalar/art/913r.jpg')
ON CONFLICT (card_id) DO UPDATE SET image_url = EXCLUDED.image_url;
UPDATE card_catalog SET image_url = '/kartalar/art/913r.jpg', updated_at = now() WHERE id = 913;
