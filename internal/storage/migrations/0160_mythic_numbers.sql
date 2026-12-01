-- Mythics' attack and life as cards.CardOf gives them, as the owners asked
-- on 2026-12-01 to fix the Mythics' power. Goku's Passive is now Ultra
-- Instinct's Dodge, with less power so that his teams win as before. And
-- fourteen Mythics kept the numbers they had before Dragon Ball's were
-- tiered on 2026-11-30, which moved their place among those of their tier
-- and class: they were 0.1% to 4.7% weaker than meant, Eren the most.
UPDATE card_catalog c SET attack = v.attack, health = v.health, updated_at = now()
FROM (VALUES
    (246, 6650, 22600),
    (40882, 4880, 24420), (45627, 5450, 18530), (40881, 5490, 18660), (4003, 5410, 18390),
    (123284, 5280, 17940), (124440, 5340, 18140), (124522, 5320, 18100), (126071, 5300, 18020),
    (129131, 5190, 17630), (129132, 5240, 17820), (130050, 5160, 17530), (141694, 5320, 18090),
    (141918, 5410, 18400), (176754, 5760, 19600)
) AS v(id, attack, health)
WHERE c.id = v.id;
