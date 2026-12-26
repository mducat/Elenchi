-- 0043_opened_questions.sql — while models debate, their moderator can open one sub-question by itself, when its answer
-- would change much. The exchange waits for that one, which runs with it, then goes on with what it came to.
ALTER TABLE llm_exchange ADD COLUMN opens_questions boolean NOT NULL DEFAULT false;  -- chosen by who started it
ALTER TABLE sub_question ADD COLUMN exchange_id uuid UNIQUE REFERENCES llm_exchange(id);  -- the one made for it, if the moderator opened it
