-- 0034_steps.sql — a thesis that goes on by steps, instead of objections to objections. Each step answers
-- one objection to the thesis: what it says aims at the thesis that the objection comes from, and the
-- thesis itself can be worded again. Nothing here says who is for or against: any two theses can face each other.
CREATE TABLE thesis_step (
  id           uuid PRIMARY KEY,
  debate_id    uuid NOT NULL REFERENCES debate(id),
  statement_id uuid NOT NULL REFERENCES statement(id),  -- the first version of the thesis
  conflict_id  uuid NOT NULL UNIQUE REFERENCES conflict(id),  -- the objection answered
  words_id     uuid NOT NULL REFERENCES statement(id),  -- the first version of the claim that answers it
  version_id   uuid NOT NULL REFERENCES statement(id),  -- the thesis from there on, reworded or not
  granted      text,  -- what the objection is right about
  created_by   uuid NOT NULL REFERENCES app_user(id),
  created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX thesis_step_debate_idx ON thesis_step (debate_id, created_at);
CREATE TRIGGER thesis_step_live AFTER INSERT ON thesis_step FOR EACH ROW EXECUTE FUNCTION debate_row_changed();
