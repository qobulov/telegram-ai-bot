-- A diamond box for every player, as the owners asked on 2026-12-07 as the
-- Bleach event began: a letter in each player's bag, claimed from there.
INSERT INTO card_mail (user_id, note, box, boxes)
SELECT user_id, '🎁 Hammaga sovg''a: 1 ta olmos box', 'box', 1
FROM card_players;
