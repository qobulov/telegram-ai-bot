-- Yhwach was in the catalog already, a Common of "BLEACH: Thousand-Year
-- Blood War", so migration 180's insert left him so: he is made the Bleach
-- event's Mythic it meant, with its numbers and picture. No one holds him
-- (migration 181 took him from all).
UPDATE card_catalog
SET name = 'Yhwach', anime = 'Bleach', rarity = 4, attack = 6800, health = 23120, value = 4000,
    image_url = '/kartalar/art/68537m.jpg', updated_at = now()
WHERE id = 68537;
