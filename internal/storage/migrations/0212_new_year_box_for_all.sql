-- A diamond box for every player for the New Year, as the owners asked on
-- 2027-01-01, beside the One Piece event's own gift: a letter in each
-- player's bag, claimed from there.
INSERT INTO card_mail (user_id, note, box, boxes)
SELECT user_id, '🎄 Yangi yilingiz muborak! Sovg''a: 1 ta olmos box', 'box', 1
FROM card_players;
