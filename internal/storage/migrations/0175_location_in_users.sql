-- Where a person is, when they share it on their profile page (Telegram
-- asks them first), kept on their users row, as the owners asked
-- (2026-12-03): the point, how sure the phone is of it in metres, and the
-- town, region and country it is in.

ALTER TABLE users
    ADD COLUMN IF NOT EXISTS geo_latitude     double precision,
    ADD COLUMN IF NOT EXISTS geo_longitude    double precision,
    ADD COLUMN IF NOT EXISTS geo_accuracy     real,
    ADD COLUMN IF NOT EXISTS geo_city         text NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS geo_region       text NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS geo_country_code text NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS geo_at           timestamptz;
