-- A user's profile shows where they last opened the cards app from: the
-- address and where it is, copied from card_player_ips at each visit, as the
-- owners asked (2026-12-03). The address's history stays in card_player_ips.
ALTER TABLE user_profiles
    ADD COLUMN IF NOT EXISTS last_ip      text             NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS city         text             NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS region       text             NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS country      text             NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS country_code text             NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS continent    text             NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS latitude     double precision,
    ADD COLUMN IF NOT EXISTS longitude    double precision,
    ADD COLUMN IF NOT EXISTS asn          bigint,
    ADD COLUMN IF NOT EXISTS isp          text             NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS ip_seen_at   timestamptz;
