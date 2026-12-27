-- 0049_not_opened.sql — why a moderator that could open a sub-question in a turn did not. (0044 to 0048 are for work in progress.)
ALTER TABLE llm_turn ADD COLUMN not_opened text;
