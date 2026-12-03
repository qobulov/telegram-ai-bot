-- Each address a player opened the cards app from, with where it is (DB-IP's
-- lite databases: city, region, country, coordinates and the network's
-- provider), and when it was first and last seen, as the owners asked
-- (2026-12-03) for the players' profiles.
CREATE TABLE IF NOT EXISTS card_player_ips (
    user_id      bigint           NOT NULL,
    ip           text             NOT NULL,
    city         text             NOT NULL DEFAULT '',
    region       text             NOT NULL DEFAULT '',
    country      text             NOT NULL DEFAULT '',
    country_code text             NOT NULL DEFAULT '',
    continent    text             NOT NULL DEFAULT '',
    latitude     double precision,
    longitude    double precision,
    asn          bigint,
    isp          text             NOT NULL DEFAULT '',
    first_seen   timestamptz      NOT NULL DEFAULT now(),
    last_seen    timestamptz      NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, ip)
);
CREATE INDEX IF NOT EXISTS card_player_ips_last_seen_idx ON card_player_ips (user_id, last_seen DESC);
