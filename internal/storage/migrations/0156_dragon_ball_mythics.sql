-- Dragon Ball's Mythics, as the owners asked on 2026-11-30 with the pictures
-- they sent: Goku in Ultra Instinct gets a new picture (he was Mythic
-- already), Vegeta (Majin Super Saiyan) rises from Legendary and Broly
-- (Legendary Super Saiyan) from Epic, with cards.CardOf's Mythic attack and
-- life (Vegeta tier A, Broly tier S, a tank) and 4000 points. The pictures
-- are 600x900 under new names, as art is cached for a month; their cut-outs
-- are under art/cut and their plates under art/plate, and each has its own
-- ki aura drawn by the app (SPECIAL's fx: ultra, ssj, legend).
UPDATE card_catalog SET rarity = 4, attack = 4820, health = 16380, value = 4000, updated_at = now() WHERE id = 913;
UPDATE card_catalog SET rarity = 4, attack = 4350, health = 21770, value = 4000, updated_at = now() WHERE id = 4945;

INSERT INTO card_pictures (card_id, image_url) VALUES
    (246, '/kartalar/art/246m.jpg'),
    (913, '/kartalar/art/913m.jpg'),
    (4945, '/kartalar/art/4945m.jpg')
ON CONFLICT (card_id) DO UPDATE SET image_url = EXCLUDED.image_url;

UPDATE card_catalog c SET image_url = p.image_url, updated_at = now()
FROM card_pictures p WHERE p.card_id = c.id AND c.id IN (246, 913, 4945);
