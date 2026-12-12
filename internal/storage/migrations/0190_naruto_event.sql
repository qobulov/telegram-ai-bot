-- Six Mythics for the Naruto event, as the owners asked on 2026-12-12 with
-- the pictures they sent: Naruto in Six Paths Sage Mode, Sasuke with the
-- Rinnegan, Madara as the Ten-Tails' jinchuriki (Rikudo), Itachi with the
-- Mangekyo and Obito as the Ten-Tails' jinchuriki, forms with cards of their
-- own (9 000 000 and the character's ID; Obito's is Tobi's), and Kaguya
-- Otsutsuki (AniList's 126069, not in the catalog before). Only the event
-- gives them (storage.NarutoCards); attack and life are cards.CardOf's
-- Mythic numbers, with 4000 points. Pictures are 600x900, with cut-outs,
-- plates and baked glows under art/cut and art/plate.
INSERT INTO card_catalog (id, name, anime, image_url, favourites, rarity, attack, health, value) VALUES
    (9000017, 'Naruto (Six Paths)', 'Naruto', '/kartalar/art/9000017m.jpg', 0, 4, 7390, 25110, 4000),
    (9000013, 'Sasuke (Rinnegan)', 'Naruto', '/kartalar/art/9000013m.jpg', 0, 4, 6390, 21740, 4000),
    (9053901, 'Madara (Rikudō)', 'Naruto', '/kartalar/art/9053901m.jpg', 0, 4, 6580, 22360, 4000),
    (9000014, 'Itachi (Mangekyō)', 'Naruto', '/kartalar/art/9000014m.jpg', 0, 4, 7590, 21260, 4000),
    (9003149, 'Obito (Ten-Tails)', 'Naruto', '/kartalar/art/9003149m.jpg', 0, 4, 4060, 20290, 4000),
    (126069, 'Kaguya Ōtsutsuki', 'Naruto', '/kartalar/art/126069m.jpg', 158, 4, 6650, 18620, 4000)
ON CONFLICT (id) DO UPDATE SET name = EXCLUDED.name, anime = EXCLUDED.anime, image_url = EXCLUDED.image_url,
    rarity = EXCLUDED.rarity, attack = EXCLUDED.attack, health = EXCLUDED.health, value = EXCLUDED.value, updated_at = now();

INSERT INTO card_pictures (card_id, image_url) VALUES
    (9000017, '/kartalar/art/9000017m.jpg'),
    (9000013, '/kartalar/art/9000013m.jpg'),
    (9053901, '/kartalar/art/9053901m.jpg'),
    (9000014, '/kartalar/art/9000014m.jpg'),
    (9003149, '/kartalar/art/9003149m.jpg'),
    (126069, '/kartalar/art/126069m.jpg')
ON CONFLICT (card_id) DO UPDATE SET image_url = EXCLUDED.image_url;
