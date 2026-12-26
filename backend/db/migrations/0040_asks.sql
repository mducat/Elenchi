-- 0040_asks.sql — what the moderator of an exchange asks of one side in particular, so that it is not lost in its
-- note: a list of {"to": a camp, FOR or AGAINST, "claim": the first version of the claim that it is about, or none, "text"}.
ALTER TABLE llm_turn ADD COLUMN asks jsonb NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(asks) = 'array');
