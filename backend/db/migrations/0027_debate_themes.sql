-- 0027_debate_themes.sql — what a debate is about, to find it among the others.

-- Codes of a list that the API keeps (`Theme` in openapi.yaml), at most three.
ALTER TABLE debate ADD COLUMN themes text[] NOT NULL DEFAULT '{}' CHECK (cardinality(themes) <= 3);
