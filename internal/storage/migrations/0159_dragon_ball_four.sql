-- Four more Mythics for the Dragon Ball event, as the owners asked on
-- 2026-12-01 with the pictures they sent: Grand Zeno (AniList's 146259, not
-- in the catalog before), and Vegeta Destroyer (Ultra Ego), Gohan Supreme
-- Kai and Orange Piccolo, forms of Vegeta, Gohan and Piccolo with cards of
-- their own (9 000 000 and the character's ID), so that the Epic Gohan and
-- Piccolo stay with their 136 holders. Only the event gives them
-- (storage.DragonBallCards); attack and life are cards.CardOf's Mythic
-- numbers, with 4000 points. Pictures are 600x900, with cut-outs, plates and
-- baked ki glows under art/cut and art/plate.
INSERT INTO card_catalog (id, name, anime, image_url, favourites, rarity, attack, health, value) VALUES
    (146259, 'Grand Zeno', 'Dragon Ball Super', '/kartalar/art/146259m.jpg', 101, 4, 7530, 21080, 4000),
    (9000913, 'Vegeta Destroyer', 'Dragon Ball Super', '/kartalar/art/9000913m.jpg', 0, 4, 6860, 23340, 4000),
    (9002093, 'Gohan Supreme Kai', 'Dragon Ball Z', '/kartalar/art/9002093m.jpg', 0, 4, 6840, 23250, 4000),
    (9000914, 'Orange Piccolo', 'Dragon Ball Super', '/kartalar/art/9000914m.jpg', 0, 4, 5640, 28220, 4000)
ON CONFLICT (id) DO NOTHING;

INSERT INTO card_pictures (card_id, image_url) VALUES
    (146259, '/kartalar/art/146259m.jpg'),
    (9000913, '/kartalar/art/9000913m.jpg'),
    (9002093, '/kartalar/art/9002093m.jpg'),
    (9000914, '/kartalar/art/9000914m.jpg')
ON CONFLICT (card_id) DO UPDATE SET image_url = EXCLUDED.image_url;
