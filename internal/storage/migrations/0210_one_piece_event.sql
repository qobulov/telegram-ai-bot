-- Six Mythics for the One Piece event, as the owners asked on 2027-01-01:
-- Luffy in Gear 5, Roronoa Zoro, Shanks, Boa Hancock and Yamato, event cards
-- of their own (9 000 000 and the character's ID), and Kaido, who had no card
-- before, by his own ID. Only the event gives them (storage.OnePieceCards);
-- attack and life are cards.CardOf's Mythic numbers, with 4000 points.
-- Pictures are 600x900, with cut-outs, plates and baked glows under art/cut
-- and art/plate.
INSERT INTO card_catalog (id, name, anime, image_url, favourites, rarity, attack, health, value) VALUES
    (9000040, 'Luffy (Gear 5)', 'ONE PIECE', '/kartalar/art/9000040m.jpg', 0, 4, 7480, 25420, 4000),
    (9000062, 'Roronoa Zoro', 'ONE PIECE', '/kartalar/art/9000062m.jpg', 0, 4, 7440, 25310, 4000),
    (9000727, 'Shanks', 'ONE PIECE', '/kartalar/art/9000727m.jpg', 0, 4, 6580, 22360, 4000),
    (9016342, 'Boa Hancock', 'ONE PIECE', '/kartalar/art/9016342m.jpg', 0, 4, 7130, 19970, 4000),
    (9176840, 'Yamato', 'ONE PIECE', '/kartalar/art/9176840m.jpg', 0, 4, 7820, 21880, 4000),
    (46109, 'Kaido', 'ONE PIECE', '/kartalar/art/46109m.jpg', 0, 4, 4570, 22840, 4000)
ON CONFLICT (id) DO UPDATE SET name = EXCLUDED.name, anime = EXCLUDED.anime, image_url = EXCLUDED.image_url,
    rarity = EXCLUDED.rarity, attack = EXCLUDED.attack, health = EXCLUDED.health, value = EXCLUDED.value, updated_at = now();

INSERT INTO card_pictures (card_id, image_url) VALUES
    (9000040, '/kartalar/art/9000040m.jpg'),
    (9000062, '/kartalar/art/9000062m.jpg'),
    (9000727, '/kartalar/art/9000727m.jpg'),
    (9016342, '/kartalar/art/9016342m.jpg'),
    (9176840, '/kartalar/art/9176840m.jpg'),
    (46109, '/kartalar/art/46109m.jpg')
ON CONFLICT (card_id) DO UPDATE SET image_url = EXCLUDED.image_url;
