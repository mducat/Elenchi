-- 0013_deduction.sql — what people decided about the statements deduced in a debate.
-- Deductions themselves are not stored: they are worked out from the current statements.
-- An accepted one becomes a statement with its argument, once per debate; a rejected one is
-- hidden from the person who rejected it only.

CREATE TABLE deduction_review (
  debate_id    uuid NOT NULL REFERENCES debate(id) ON DELETE CASCADE,
  key          text NOT NULL,
  user_id      uuid NOT NULL REFERENCES app_user(id),
  accepted     boolean NOT NULL,
  statement_id uuid REFERENCES statement(id),
  created_at   timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (debate_id, key, user_id)
);
CREATE UNIQUE INDEX deduction_accepted_once ON deduction_review (debate_id, key) WHERE accepted;
