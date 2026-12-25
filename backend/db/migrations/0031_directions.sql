-- 0031_directions.sql — the moderator of an exchange lists the directions that the debate can take, so
-- that the two sides explore several at once. It now opens every exchange, for that.
ALTER TABLE llm_turn ADD COLUMN directions text[] NOT NULL DEFAULT '{}' CHECK (cardinality(directions) <= 6);
ALTER TABLE llm_exchange DROP COLUMN opening;
