-- 0037_granted_words.sql — a claim can be worded again after a side granted it. What was granted is what it
-- said then: a turn keeps that version of each claim, in the order of `granted`, which has the first ones.
ALTER TABLE llm_turn ADD COLUMN granted_as uuid[] NOT NULL DEFAULT '{}';
UPDATE llm_turn t SET granted_as = ARRAY(
  SELECT COALESCE((SELECT v.id FROM statement v WHERE v.canonical_id = g.id AND v.created_at <= t.created_at ORDER BY v.version DESC LIMIT 1), g.id)
  FROM unnest(t.granted) WITH ORDINALITY AS g(id, n) ORDER BY g.n)
WHERE cardinality(granted) > 0;
ALTER TABLE llm_turn ADD CONSTRAINT llm_turn_granted_as_check CHECK (cardinality(granted_as) = cardinality(granted));
