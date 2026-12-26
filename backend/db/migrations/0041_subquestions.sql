-- 0041_subquestions.sql — a sub-question of a debate of models is a debate of its own, that a person opened from the
-- first one. The camps are taken up from there, and the summary of the first one can be brought up to date with what
-- its sub-questions came to.
ALTER TABLE debate ADD COLUMN parent_id uuid REFERENCES debate(id) CHECK (parent_id <> id),
  ADD COLUMN parent_camps text[] NOT NULL DEFAULT '{}',  -- the names of the camps of the first one that debate it
  ADD COLUMN counted_at timestamptz;  -- when the first one last took up what it came to
CREATE INDEX debate_parent_idx ON debate (parent_id, created_at) WHERE parent_id IS NOT NULL;

-- Those that the moderator of an exchange proposes when it sums up. A person opens them or not.
CREATE TABLE sub_question (
  id           uuid PRIMARY KEY,
  debate_id    uuid NOT NULL REFERENCES debate(id),
  question     text NOT NULL,
  why          text,
  created_at   timestamptz NOT NULL DEFAULT clock_timestamp(),
  dismissed_at timestamptz,
  opened_as    uuid REFERENCES debate(id)
);
CREATE INDEX sub_question_debate_idx ON sub_question (debate_id, created_at);
CREATE TRIGGER sub_question_live AFTER INSERT OR UPDATE ON sub_question FOR EACH ROW EXECUTE FUNCTION debate_row_changed();

-- An exchange that was over goes on for a last word of each side and another summary: how many turns were over then.
ALTER TABLE llm_exchange ADD COLUMN updates_after int,
  DROP CONSTRAINT llm_exchange_max_turns_check, ADD CONSTRAINT llm_exchange_max_turns_check CHECK (max_turns BETWEEN 4 AND 200);

-- The page of a debate shows where its sub-questions are.
CREATE FUNCTION sub_question_changed() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  PERFORM announce_debate_change(d.parent_id, 'sub_question') FROM debate d WHERE d.id = NEW.debate_id AND d.parent_id IS NOT NULL;
  RETURN NULL;
END $$;
CREATE TRIGGER llm_exchange_parent_live AFTER INSERT OR UPDATE ON llm_exchange FOR EACH ROW EXECUTE FUNCTION sub_question_changed();
CREATE TRIGGER llm_turn_parent_live AFTER INSERT ON llm_turn FOR EACH ROW EXECUTE FUNCTION sub_question_changed();
