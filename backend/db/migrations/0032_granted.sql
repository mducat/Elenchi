-- 0032_granted.sql — a side of an exchange can grant what the other wrote, which answers it as much as
-- an objection does, and tells what the two of them end up holding.
ALTER TABLE llm_turn ADD COLUMN granted uuid[] NOT NULL DEFAULT '{}' CHECK (cardinality(granted) <= 2);
