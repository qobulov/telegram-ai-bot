-- Six Mythics for the High School DxD event, as the owners asked on
-- 2026-12-22, of girls only: Rias Gremory, Akeno Himejima, Rossweisse,
-- Xenovia Quarta, Serafall Leviathan and Irina Shidou, event cards of their own
-- (9 000 000 and the character's ID; Serafall, who had no card before, her
-- own ID). Only the event gives them
-- (storage.HighSchoolDxDCards); attack and life are cards.CardOf's Mythic
-- numbers, with 4000 points. Pictures are 600x900, cut from the
-- anime's Blu-ray covers, prints and game art, with cut-outs, plates and baked
-- glows under art/cut and art/plate; the large view has its own at 900x1350
-- (LARGE_ART in the page).
INSERT INTO card_catalog (id, name, anime, image_url, favourites, rarity, attack, health, value) VALUES
    (9050389, 'Rias Gremory', 'High School DxD', '/kartalar/art/9050389m.jpg', 0, 4, 7250, 24650, 4000),
    (9051347, 'Akeno Himejima', 'High School DxD', '/kartalar/art/9051347m.jpg', 0, 4, 6670, 18670, 4000),
    (9051341, 'Rossweisse', 'High School DxD', '/kartalar/art/9051341m.jpg', 0, 4, 7490, 20970, 4000),
    (9051337, 'Xenovia Quarta', 'High School DxD', '/kartalar/art/9051337m.jpg', 0, 4, 7690, 26150, 4000),
    (183509, 'Serafall Leviathan', 'High School DxD', '/kartalar/art/183509m.jpg', 0, 4, 7000, 19600, 4000),
    (9051339, 'Irina Shidou', 'High School DxD', '/kartalar/art/9051339m.jpg', 0, 4, 7190, 24440, 4000)
ON CONFLICT (id) DO UPDATE SET name = EXCLUDED.name, anime = EXCLUDED.anime, image_url = EXCLUDED.image_url,
    rarity = EXCLUDED.rarity, attack = EXCLUDED.attack, health = EXCLUDED.health, value = EXCLUDED.value, updated_at = now();

INSERT INTO card_pictures (card_id, image_url) VALUES
    (9050389, '/kartalar/art/9050389m.jpg'),
    (9051347, '/kartalar/art/9051347m.jpg'),
    (9051341, '/kartalar/art/9051341m.jpg'),
    (9051337, '/kartalar/art/9051337m.jpg'),
    (183509, '/kartalar/art/183509m.jpg'),
    (9051339, '/kartalar/art/9051339m.jpg')
ON CONFLICT (card_id) DO UPDATE SET image_url = EXCLUDED.image_url;
