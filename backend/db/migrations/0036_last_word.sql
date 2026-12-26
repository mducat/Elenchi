-- 0036_last_word.sql — when the moderator closes an exchange, each side still has a last word, then the
-- moderator sums up. A side can also grant several theses at once: those that were worded again to its satisfaction.
ALTER TABLE llm_exchange ADD COLUMN closed_by int;  -- number of the turn in which the moderator closed it
ALTER TABLE llm_turn DROP CONSTRAINT llm_turn_granted_check, ADD CONSTRAINT llm_turn_granted_check CHECK (cardinality(granted) <= 6);
