-- Dragon Ball's six event Mythics brought down, as the owners asked on
-- 2026-12-07 that they were far too strong, and Bleach's four with them,
-- set to be as strong: each now wins about 52% of random Mythic teams'
-- battles at ★5 (63-73% before), cards.mythicBoost.
UPDATE card_catalog c SET attack = v.attack, health = v.health, updated_at = now()
FROM (VALUES
    (246, 5380, 18290),
    (4945, 4950, 24730),
    (146259, 6350, 17790),
    (9000913, 5570, 18950),
    (9002093, 5450, 18520),
    (9000914, 4810, 24030),
    (68537, 5480, 18650),
    (9000005, 5590, 18990),
    (9001086, 6060, 16970),
    (9005726, 4310, 21550)
) AS v (id, attack, health)
WHERE c.id = v.id;
