-- The Naruto event's gift is one box, as the owners asked on 2026-12-12
-- (cards.Events): the letters it sent with two in its first minutes and
-- not yet opened hold one, as every later one does.
UPDATE card_mail SET boxes = 1
WHERE event = 'naruto' AND boxes = 2 AND claimed_at IS NULL;
