-- A birthday Telegram showed the bot is public: the profile page and the
-- owners' person view kept such birthdays without saying so, and the
-- Burjlar rating, which shows public birthdays alone, missed them until the
-- profile reader came to the person (2026-12-03). Those it has not read yet
-- are marked public now; it marks them again as it reads them.

UPDATE users SET birth_public = true
WHERE birth_day IS NOT NULL AND birth_month IS NOT NULL AND showcase_at IS NULL AND NOT birth_public;
