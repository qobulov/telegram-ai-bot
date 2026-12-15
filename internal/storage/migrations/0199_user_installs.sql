-- Each Mini App keeps a random mark in its page's storage and sends it with
-- its requests, as the owners asked on 2026-12-15, so that accounts opened
-- in the very same Telegram install can be told from strangers on the same
-- phone model: a row a user and mark, first and last seen. Nothing reads
-- it yet; the people page will once it shows the mark tells them apart.
CREATE TABLE IF NOT EXISTS user_installs (
    user_id    BIGINT      NOT NULL,
    install    TEXT        NOT NULL,
    first_seen TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_seen  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, install)
);

CREATE INDEX IF NOT EXISTS user_installs_install ON user_installs (install);
