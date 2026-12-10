-- An owner's form of address moves into users.call_name, as the owners asked
-- (2026-12-10): the name a person is called by is kept in one place, the
-- users row, for owners and everyone else. Where an owner already has a call
-- name there, it stays, as the owners chose ("otam qolsin").

INSERT INTO users (telegram_id, call_name)
SELECT user_id, text FROM group_rules WHERE kind = 'address' AND text <> ''
ON CONFLICT (telegram_id) DO UPDATE
SET call_name = EXCLUDED.call_name
WHERE users.call_name = '';

DELETE FROM group_rules WHERE kind = 'address';
