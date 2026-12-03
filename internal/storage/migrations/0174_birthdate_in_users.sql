-- A person's birthday, as Telegram gives it to the bot (getChat's
-- birthdate) when their privacy settings let it, kept on their users row,
-- as the owners asked (2026-12-03). The year is optional in Telegram.

ALTER TABLE users
    ADD COLUMN IF NOT EXISTS birth_day    smallint,
    ADD COLUMN IF NOT EXISTS birth_month  smallint,
    ADD COLUMN IF NOT EXISTS birth_year   smallint,
    ADD COLUMN IF NOT EXISTS birthdate_at timestamptz;
