-- 0022_positions.sql — what somebody makes of the claims they accept, for themselves alone.

-- An objection of the debate between two things they accept, which they hold together all the same.
CREATE TABLE reconciliation (
  user_id     uuid NOT NULL REFERENCES app_user(id),
  conflict_id uuid NOT NULL REFERENCES conflict(id),
  created_at  timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (user_id, conflict_id)
);

-- A name given to starting points that go together.
CREATE TABLE claim_set (
  id         uuid PRIMARY KEY,
  user_id    uuid NOT NULL REFERENCES app_user(id),
  debate_id  uuid NOT NULL REFERENCES debate(id),
  name       text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX claim_set_user_idx ON claim_set (user_id, debate_id);
CREATE TABLE claim_set_member (
  set_id       uuid NOT NULL REFERENCES claim_set(id) ON DELETE CASCADE,
  statement_id uuid NOT NULL REFERENCES statement(id),  -- root of the version chain
  PRIMARY KEY (set_id, statement_id)
);
