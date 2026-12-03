-- The name a person asked to be called moves into users, as the owners asked
-- (2026-12-03): user_profiles held only that, one row a person, beside users'
-- own row of them. A person with a name but no users row yet gets one.

ALTER TABLE users
    ADD COLUMN IF NOT EXISTS call_name    text NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS call_name_at timestamptz;

DO $$
BEGIN
    IF to_regclass('user_profiles') IS NOT NULL THEN
        INSERT INTO users (telegram_id, call_name, call_name_at)
        SELECT user_id, call_name, updated_at FROM user_profiles WHERE call_name <> ''
        ON CONFLICT (telegram_id) DO UPDATE
        SET call_name = EXCLUDED.call_name, call_name_at = EXCLUDED.call_name_at;
    END IF;
END $$;

DROP TABLE IF EXISTS user_profiles;
