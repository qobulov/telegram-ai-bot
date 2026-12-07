-- Four Mythics for the Bleach event, as the owners asked on 2026-12-05 with
-- the pictures they sent: Yhwach (AniList's 68537, not in the catalog
-- before), and Vasto Lorde Ichigo, Aizen fused with the Hogyoku and
-- Yamamoto in his Bankai, forms of Ichigo, Aizen and Yamamoto with cards of
-- their own (9 000 000 and the character's ID), so that their cards stay
-- with their holders. Only the event gives them (storage.BleachCards);
-- attack and life are cards.CardOf's Mythic numbers, with 4000 points.
-- Pictures are 600x900, with cut-outs, plates and baked glows under
-- art/cut and art/plate.
INSERT INTO card_catalog (id, name, anime, image_url, favourites, rarity, attack, health, value) VALUES
    (68537, 'Yhwach', 'Bleach', '/kartalar/art/68537m.jpg', 748, 4, 6800, 23120, 4000),
    (9000005, 'Vasto Lorde Ichigo', 'Bleach', '/kartalar/art/9000005m.jpg', 0, 4, 6850, 23310, 4000),
    (9001086, 'Aizen (Hogyoku)', 'Bleach', '/kartalar/art/9001086m.jpg', 0, 4, 7480, 20950, 4000),
    (9005726, 'Yamamoto (Bankai)', 'Bleach', '/kartalar/art/9005726m.jpg', 0, 4, 5650, 28270, 4000)
ON CONFLICT (id) DO NOTHING;

INSERT INTO card_pictures (card_id, image_url) VALUES
    (68537, '/kartalar/art/68537m.jpg'),
    (9000005, '/kartalar/art/9000005m.jpg'),
    (9001086, '/kartalar/art/9001086m.jpg'),
    (9005726, '/kartalar/art/9005726m.jpg')
ON CONFLICT (card_id) DO UPDATE SET image_url = EXCLUDED.image_url;
