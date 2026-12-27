-- 0067_calculation_steps.sql — what the agents of an exchange between camps did about its calculation: one that takes no side
-- writes it, or says why the question has none; each camp gives its version, criticises the others, then replies.
CREATE TABLE calculation_step (
  exchange_id uuid NOT NULL REFERENCES llm_exchange(id),
  debate_id   uuid NOT NULL REFERENCES debate(id),
  step        text NOT NULL CHECK (step IN ('SHARED', 'VERSION', 'CRITIQUE', 'REPLY')),
  camp        text NOT NULL DEFAULT '',  -- empty for the agent that takes no side
  note        text,  -- why there is nothing to show, if there is not
  created_at  timestamptz NOT NULL DEFAULT clock_timestamp(),
  PRIMARY KEY (exchange_id, step, camp)
);
CREATE TRIGGER calculation_step_live AFTER INSERT ON calculation_step FOR EACH ROW EXECUTE FUNCTION debate_row_changed();
