-- Farosat's awards, as the owners asked on 2026-12-12: a certificate when a
-- member's farosat in a group reaches 100 grams, then 1 000, then each ten
-- times more, each given once. award is the grams of the highest given; a
-- member already past some gets the highest of them at their next take.
ALTER TABLE farosat ADD COLUMN IF NOT EXISTS award integer NOT NULL DEFAULT 0;
