-- Dragon Ball Z, Dragon Ball Super and Dragon Ball Super: Broly are one
-- anime's collection, Dragon Ball (cards.Franchise), as the owners asked on
-- 2026-11-30. The three players who took Dragon Ball Z's reward have it
-- counted as Dragon Ball's, so that it is not paid a second time.
-- A player with two of them keeps one, as the key is the player and anime.
DELETE FROM card_anime_rewards a USING card_anime_rewards b
WHERE a.user_id = b.user_id AND a.anime LIKE 'Dragon Ball%' AND b.anime LIKE 'Dragon Ball%' AND a.anime > b.anime;
UPDATE card_anime_rewards SET anime = 'Dragon Ball' WHERE anime LIKE 'Dragon Ball%' AND anime <> 'Dragon Ball';
