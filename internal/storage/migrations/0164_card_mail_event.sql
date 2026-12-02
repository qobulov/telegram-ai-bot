-- An event's gift is a letter each player gets once while the event runs,
-- the first time they open the cards app (GiveEventGift), so that those who
-- start playing during an event get it too, not only those the owners'
-- mass letter reached (2026-12-02). event names the event a gift letter is
-- of; one per player and event.
ALTER TABLE card_mail ADD COLUMN IF NOT EXISTS event text;
CREATE UNIQUE INDEX IF NOT EXISTS card_mail_user_event_idx ON card_mail (user_id, event) WHERE event IS NOT NULL;

-- The mass letters already sent count as those events' gifts: Black
-- Clover's of 2026-11-25, and Dragon Ball's of 2026-11-30 (or, for one who
-- got only the second, of 2026-12-01), so that no one gets one twice.
UPDATE card_mail SET event = 'black-clover'
WHERE event IS NULL AND note = '🎉 Event sovg''asi'
  AND created_at >= '2026-11-25' AND created_at < '2026-11-26';

UPDATE card_mail SET event = 'dragon-ball'
WHERE event IS NULL AND sent_by IS NULL AND note LIKE '🐉 Dragon Ball eventi chiqdi!%';

UPDATE card_mail m SET event = 'dragon-ball'
WHERE m.event IS NULL AND m.sent_by IS NULL AND m.note LIKE '🐉 Dragon Ball eventiga yangi mifiklar%'
  AND NOT EXISTS (SELECT 1 FROM card_mail d WHERE d.user_id = m.user_id AND d.event = 'dragon-ball');
