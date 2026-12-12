-- Open trades for a card put away (storage.ArchivedCards) are called off,
-- as the owners asked on 2026-12-12 that the app show such cards nowhere:
-- three still asked for Vegeta (913), whom no one has held since migration
-- 161, so none could ever be taken.
UPDATE card_trades SET status = 'off', done_at = now()
WHERE status = 'open' AND (give_card IN (913, 13, 14, 53901, 3149) OR take_card IN (913, 13, 14, 53901, 3149));
