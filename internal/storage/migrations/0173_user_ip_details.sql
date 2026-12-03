-- Keep what the IP databases tell of an address beside its town, for the
-- owners' statistics (2026-12-03): the country's code and continent, the
-- coordinates, and the network (ASN) and provider. located_at is when it
-- was looked up, NULL for the addresses 0172 left without these, which are
-- looked up again.
ALTER TABLE user_ips
    ADD COLUMN IF NOT EXISTS country_code text NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS continent    text NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS latitude     double precision,
    ADD COLUMN IF NOT EXISTS longitude    double precision,
    ADD COLUMN IF NOT EXISTS asn          bigint,
    ADD COLUMN IF NOT EXISTS isp          text NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS located_at   timestamptz;
