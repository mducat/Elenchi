-- 0044_fact_checks.sql — the real cases that agents cite in a debate of models, checked online by one more agent
-- that takes no side. A check says what a page shows, and settles nothing by itself: it changes no computation, the
-- side that wrote the claim answers it, and it can be contested. How many a debate can have is in its settings.
CREATE TABLE fact_check (
  id           uuid PRIMARY KEY,
  debate_id    uuid NOT NULL REFERENCES debate(id),
  exchange_id  uuid NOT NULL REFERENCES llm_exchange(id),
  statement_id uuid NOT NULL REFERENCES statement(id),  -- the first version of the claim
  checked_as   uuid NOT NULL REFERENCES statement(id),  -- the one that was read
  turn         int NOT NULL,  -- the one in progress, whose agent is the first to know
  fact         text NOT NULL, -- what the claim says happened, that a page can show
  verdict      text NOT NULL CHECK (verdict IN ('CONFIRMED', 'CONTRADICTED', 'NOT_FOUND')),
  finding      text NOT NULL,
  source_url   text,
  source_title text,
  created_at   timestamptz NOT NULL DEFAULT clock_timestamp(),
  UNIQUE (exchange_id, statement_id),
  CHECK (verdict = 'NOT_FOUND' OR source_url IS NOT NULL)
);
CREATE INDEX fact_check_debate_idx ON fact_check (debate_id, created_at);
CREATE TRIGGER fact_check_live AFTER INSERT ON fact_check FOR EACH ROW EXECUTE FUNCTION debate_row_changed();

-- What a side makes of a check, or the person who runs the debate, who only contests it.
CREATE TABLE fact_check_answer (
  id         uuid PRIMARY KEY,
  check_id   uuid NOT NULL REFERENCES fact_check(id),
  debate_id  uuid NOT NULL REFERENCES debate(id),
  side       text,  -- FOR, AGAINST or the name of a camp
  user_id    uuid REFERENCES app_user(id),
  accepts    boolean NOT NULL,
  text       text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
  CHECK ((side IS NULL) <> (user_id IS NULL))
);
CREATE UNIQUE INDEX fact_check_answer_side_idx ON fact_check_answer (check_id, side) WHERE side IS NOT NULL;
CREATE UNIQUE INDEX fact_check_answer_user_idx ON fact_check_answer (check_id, user_id) WHERE user_id IS NOT NULL;
CREATE TRIGGER fact_check_answer_live AFTER INSERT OR UPDATE OR DELETE ON fact_check_answer FOR EACH ROW EXECUTE FUNCTION debate_row_changed();

-- The turn before which the claims were last read, so that none is looked at twice.
ALTER TABLE llm_exchange ADD COLUMN checked_before int NOT NULL DEFAULT 0;
