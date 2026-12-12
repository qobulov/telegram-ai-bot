-- The Naruto event's Mythics' numbers follow the anime, as the owners asked
-- on 2026-12-12 when Itachi's Attack was the highest of them: Madara and
-- Kaguya raised beside Naruto, Itachi's strength moved from his numbers into
-- Tsukuyomi (cards.mythicBoost, cards.kits). Each still wins 63-66% of
-- random Mythic teams' battles at ★5.
UPDATE card_catalog c SET attack = v.attack, health = v.health, updated_at = now()
FROM (VALUES
    (9053901, 7240, 24600),
    (9000014, 5920, 16580),
    (126069, 7450, 20850)
) AS v (id, attack, health)
WHERE c.id = v.id;
