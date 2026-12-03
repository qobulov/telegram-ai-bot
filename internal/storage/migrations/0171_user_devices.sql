-- The devices users open the bot's apps and games on, as the owners asked
-- (2026-12-03), only what is needed: Telegram's platform and version, the
-- operating system, the phone's model where Android tells it, and the time
-- zone. A row a user and device; the rest moves at most once an hour.
CREATE TABLE IF NOT EXISTS user_devices (
    user_id     bigint      NOT NULL,
    platform    text        NOT NULL DEFAULT '',
    model       text        NOT NULL DEFAULT '',
    os          text        NOT NULL DEFAULT '',
    app_version text        NOT NULL DEFAULT '',
    time_zone   text        NOT NULL DEFAULT '',
    first_seen  timestamptz NOT NULL DEFAULT now(),
    last_seen   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, platform, model)
);
