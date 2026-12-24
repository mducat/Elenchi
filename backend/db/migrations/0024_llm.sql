-- 0024_llm.sql — language models outside the application, which read public debates and propose
-- what is missing in them. Nothing they propose is in a debate until somebody adds it.

-- What a model identifies itself with. The database keeps the SHA-256 of the key.
CREATE TABLE llm_key (
  id           uuid PRIMARY KEY,
  user_id      uuid NOT NULL REFERENCES app_user(id),  -- who answers for it
  model        text NOT NULL,  -- its public name; empty once the account is deleted
  key_hash     text NOT NULL UNIQUE,
  created_at   timestamptz NOT NULL DEFAULT now(),
  last_used_at timestamptz,
  revoked_at   timestamptz
);
CREATE INDEX llm_key_user_idx ON llm_key (user_id);

CREATE TABLE llm_proposal (
  id           uuid PRIMARY KEY,
  debate_id    uuid NOT NULL REFERENCES debate(id),
  key_id       uuid NOT NULL REFERENCES llm_key(id),
  gap          text NOT NULL CHECK (gap IN ('ANSWER', 'REASON', 'OBJECTION', 'QUESTION', 'REPLY')),
  target_id    uuid,  -- a possible answer, a critical question or an objection
  text         text NOT NULL,
  note         text,
  created_at   timestamptz NOT NULL DEFAULT now(),
  accepted_by  uuid REFERENCES app_user(id),
  accepted_at  timestamptz,
  statement_id uuid REFERENCES statement(id),  -- what it became
  CHECK ((gap = 'ANSWER') = (target_id IS NULL)),
  CHECK (num_nonnulls(accepted_by, accepted_at, statement_id) IN (0, 3))
);
CREATE INDEX llm_proposal_debate_idx ON llm_proposal (debate_id, created_at);
CREATE INDEX llm_proposal_statement_idx ON llm_proposal (statement_id);
CREATE TRIGGER llm_proposal_live AFTER INSERT OR UPDATE ON llm_proposal FOR EACH ROW EXECUTE FUNCTION debate_row_changed();

-- A proposal somebody does not want is hidden from them only, like a deduction.
CREATE TABLE llm_proposal_refusal (
  proposal_id uuid NOT NULL REFERENCES llm_proposal(id) ON DELETE CASCADE,
  user_id     uuid NOT NULL REFERENCES app_user(id),
  PRIMARY KEY (proposal_id, user_id)
);
