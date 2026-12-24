-- 0016_replies.sql — what a post answers.
-- A reply names the post it answers and, when its author picked one, the claim. The analysis
-- then knows what "yes" or "too expensive" is about.

ALTER TABLE contribution
  ADD COLUMN reply_to_id           uuid REFERENCES contribution(id),
  ADD COLUMN reply_to_statement_id uuid REFERENCES statement(id);
CREATE INDEX contribution_reply_idx ON contribution (reply_to_id) WHERE reply_to_id IS NOT NULL;
