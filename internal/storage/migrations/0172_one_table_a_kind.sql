-- Keep a user's data in as few tables as it needs, as the owners asked
-- (2026-12-03): where an address is (town, region, country) moves onto
-- user_ips, so ip_locations, ip_networks, countries and the user_locations
-- view go, with the coordinates, provider and continent nothing read; when
-- premium ends moves onto users, so premium_users goes; and the columns
-- nothing read (users.call_name_at, user_devices.app_version and time_zone)
-- go.
ALTER TABLE user_ips
    ADD COLUMN IF NOT EXISTS city    text NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS region  text NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS country text NOT NULL DEFAULT '';

DO $$
BEGIN
    IF to_regclass('ip_locations') IS NOT NULL THEN
        UPDATE user_ips u
        SET city = coalesce(l.city, ''), region = coalesce(l.region, ''), country = coalesce(c.name, '')
        FROM ip_locations l
        LEFT JOIN countries c ON c.code = l.country_code
        WHERE l.ip = u.ip;
    END IF;
END $$;

DROP VIEW IF EXISTS user_locations;
DROP TABLE IF EXISTS ip_locations, ip_networks, countries;

ALTER TABLE users
    DROP COLUMN IF EXISTS call_name_at,
    ADD COLUMN IF NOT EXISTS premium_until timestamptz;

DO $$
BEGIN
    IF to_regclass('premium_users') IS NOT NULL THEN
        INSERT INTO users (telegram_id, premium_until)
        SELECT user_id, until FROM premium_users
        ON CONFLICT (telegram_id) DO UPDATE SET premium_until = EXCLUDED.premium_until;
    END IF;
END $$;

DROP TABLE IF EXISTS premium_users;

ALTER TABLE user_devices
    DROP COLUMN IF EXISTS app_version,
    DROP COLUMN IF EXISTS time_zone;
