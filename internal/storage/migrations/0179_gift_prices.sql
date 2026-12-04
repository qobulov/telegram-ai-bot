-- What each regular gift costs and what making it unique costs, in Stars,
-- as Telegram tells them in the gifts it lists and the regular gifts people
-- show, so that a unique gift is valued at what it took to make: the
-- Sovg'alar rating ranks people by what their gifts are worth, as the owners
-- asked (2026-12-03). Telegram gives no market price for a unique gift.
-- users.gift_stars now holds that whole worth, so everyone's profile is read
-- again within the next rounds.

CREATE TABLE IF NOT EXISTS gift_prices (
    gift_id            text        PRIMARY KEY,
    star_count         integer     NOT NULL DEFAULT 0,
    upgrade_star_count integer     NOT NULL DEFAULT 0,
    seen_at            timestamptz NOT NULL DEFAULT now()
);

UPDATE users SET showcase_at = NULL WHERE showcase_at IS NOT NULL;
