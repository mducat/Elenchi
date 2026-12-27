-- 0061_issue_claims.sql — what the camps said about each point that sets them apart, so that a reader can open it. Whoever writes
-- a claim says which points it bears on. Nothing is told of those written before: no point is guessed from their words.
CREATE TABLE llm_issue_claim (
  issue_id     uuid NOT NULL REFERENCES llm_issue(id),
  statement_id uuid NOT NULL REFERENCES statement(id),  -- the first version of the claim
  PRIMARY KEY (issue_id, statement_id)
);
