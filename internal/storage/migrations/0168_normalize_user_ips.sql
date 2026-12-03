-- Where users open the cards app from, normalized, as the owners asked
-- (2026-12-03): 0166 and 0167 kept each address's place on every user's row
-- of it and again in user_profiles, the country's name beside its code and
-- the provider's name beside its number. Now a country, a network and an
-- address's place are each kept once, user_ips keeps only who came from
-- which address and when, and user_locations shows each user's latest. The
-- tables were still empty when this replaced them.

ALTER TABLE user_profiles
    DROP COLUMN IF EXISTS last_ip,
    DROP COLUMN IF EXISTS city,
    DROP COLUMN IF EXISTS region,
    DROP COLUMN IF EXISTS country,
    DROP COLUMN IF EXISTS country_code,
    DROP COLUMN IF EXISTS continent,
    DROP COLUMN IF EXISTS latitude,
    DROP COLUMN IF EXISTS longitude,
    DROP COLUMN IF EXISTS asn,
    DROP COLUMN IF EXISTS isp,
    DROP COLUMN IF EXISTS ip_seen_at;

DROP TABLE IF EXISTS card_player_ips;

CREATE TABLE IF NOT EXISTS countries (
    code      text PRIMARY KEY CHECK (code ~ '^[A-Z]{2}$'),
    name      text NOT NULL,
    continent text NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS ip_networks (
    asn  bigint PRIMARY KEY CHECK (asn > 0),
    name text   NOT NULL
);

-- An address's place, looked up again when it is a month old.
CREATE TABLE IF NOT EXISTS ip_locations (
    ip           inet PRIMARY KEY,
    city         text NOT NULL DEFAULT '',
    region       text NOT NULL DEFAULT '',
    country_code text REFERENCES countries (code),
    latitude     double precision,
    longitude    double precision,
    asn          bigint REFERENCES ip_networks (asn),
    located_at   timestamptz NOT NULL DEFAULT now()
);

-- last_seen moves at most once an hour, so that opening the app does not
-- write a row each time.
CREATE TABLE IF NOT EXISTS user_ips (
    user_id    bigint      NOT NULL,
    ip         inet        NOT NULL,
    first_seen timestamptz NOT NULL DEFAULT now(),
    last_seen  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, ip)
);
CREATE INDEX IF NOT EXISTS user_ips_latest_idx ON user_ips (user_id, last_seen DESC);

CREATE OR REPLACE VIEW user_locations AS
SELECT DISTINCT ON (u.user_id)
    u.user_id, u.ip, u.first_seen, u.last_seen,
    l.city, l.region, c.code AS country_code, c.name AS country, c.continent,
    l.latitude, l.longitude, n.asn, n.name AS isp, l.located_at
FROM user_ips u
LEFT JOIN ip_locations l ON l.ip = u.ip
LEFT JOIN countries c ON c.code = l.country_code
LEFT JOIN ip_networks n ON n.asn = l.asn
ORDER BY u.user_id, u.last_seen DESC;
