-- What a person shows on their Telegram profile, for the groups' /burjlar
-- and /sovgalar, as the owners asked (2026-12-03): whether their birthday is
-- public now (a hidden one is kept for the owners but never shown in a
-- group), and the gifts on their profile page. showcase_at is when Telegram
-- was last asked; a day later it is asked again.

ALTER TABLE users
    ADD COLUMN IF NOT EXISTS birth_public         boolean NOT NULL DEFAULT false,
    ADD COLUMN IF NOT EXISTS gift_count           integer NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS gift_unique          integer NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS gift_stars           integer NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS gift_rarest          text    NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS gift_rarest_permille integer NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS showcase_at          timestamptz;
