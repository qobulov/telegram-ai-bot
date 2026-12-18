-- Six Mythics for the Chained Soldier event, as the owners asked on
-- 2026-12-18 for an event of girls: Kyouka Uzen, Tenka Izumo and Ren
-- Yamashiro as forms with cards of their own (9 000 000 and the character's
-- ID), and Himari Azuma, Shushu Suruga and Yachiho Azuma (AniList's 170335,
-- 170330 and 170337, not in the catalog before). Only the event gives them
-- (storage.ChainedSoldierCards); attack and life are cards.CardOf's Mythic
-- numbers, with 4000 points. Pictures are 600x900, from the official site's
-- standing pictures, with cut-outs, plates and baked glows under art/cut and
-- art/plate.
INSERT INTO card_catalog (id, name, anime, image_url, favourites, rarity, attack, health, value) VALUES
    (9162524, 'Kyouka Uzen', 'Chained Soldier', '/kartalar/art/9162524m.jpg', 0, 4, 6930, 23560, 4000),
    (170335, 'Himari Azuma', 'Chained Soldier', '/kartalar/art/170335m.jpg', 538, 4, 6880, 23400, 4000),
    (170330, 'Shushu Suruga', 'Chained Soldier', '/kartalar/art/170330m.jpg', 413, 4, 5300, 26490, 4000),
    (9162432, 'Tenka Izumo', 'Chained Soldier', '/kartalar/art/9162432m.jpg', 0, 4, 7100, 19890, 4000),
    (170337, 'Yachiho Azuma', 'Chained Soldier', '/kartalar/art/170337m.jpg', 218, 4, 6490, 18170, 4000),
    (9192783, 'Ren Yamashiro', 'Chained Soldier', '/kartalar/art/9192783m.jpg', 0, 4, 5750, 19540, 4000)
ON CONFLICT (id) DO UPDATE SET name = EXCLUDED.name, anime = EXCLUDED.anime, image_url = EXCLUDED.image_url,
    rarity = EXCLUDED.rarity, attack = EXCLUDED.attack, health = EXCLUDED.health, value = EXCLUDED.value, updated_at = now();

INSERT INTO card_pictures (card_id, image_url) VALUES
    (9162524, '/kartalar/art/9162524m.jpg'),
    (170335, '/kartalar/art/170335m.jpg'),
    (170330, '/kartalar/art/170330m.jpg'),
    (9162432, '/kartalar/art/9162432m.jpg'),
    (170337, '/kartalar/art/170337m.jpg'),
    (9192783, '/kartalar/art/9192783m.jpg')
ON CONFLICT (card_id) DO UPDATE SET image_url = EXCLUDED.image_url;
