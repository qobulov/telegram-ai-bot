-- A person's name and username as Telegram last gave them to one of the
-- bot's Mini Apps (the signed init data), kept on their users row, as the
-- owners asked (2026-12-03): someone who never wrote in a group with the bot
-- nor played cards showed in the people list by their ID alone.

ALTER TABLE users
    ADD COLUMN IF NOT EXISTS first_name text NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS last_name  text NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS username   text NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS name_at    timestamptz;
