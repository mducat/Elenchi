-- 0082_connector_models.sql: the models that a connector can speak with, as it says when it opens: their names, whether
-- they are paid by use, whether they look things up online and the limit that its owner set. Never a key. NULL for a
-- connector that is older than this: it has those of Claude Code.
ALTER TABLE llm_connector ADD COLUMN models jsonb;
