-- AI in a group bought for Telegram Stars, a week at a time, as the owners
-- asked on 2026-12-15. Each payment is a span: it starts when the group's
-- last span ends, or when paid, and a refunded one no longer counts.
CREATE TABLE IF NOT EXISTS group_ai_purchases (
    charge_id   text PRIMARY KEY,
    chat_id     bigint NOT NULL,
    user_id     bigint NOT NULL,
    name        text NOT NULL DEFAULT '',
    stars       integer NOT NULL,
    days        integer NOT NULL,
    paid_at     timestamptz NOT NULL DEFAULT now(),
    starts_at   timestamptz NOT NULL,
    ends_at     timestamptz NOT NULL,
    refunded_at timestamptz
);

CREATE INDEX IF NOT EXISTS group_ai_purchases_chat ON group_ai_purchases (chat_id, ends_at);
