-- 0033_wordings.sql — making the question of a debate, or a possible answer, clearer as it goes.

-- Every wording of a question, the current one included. A debate whose question never changed has none.
CREATE TABLE question_wording (
  debate_id uuid NOT NULL REFERENCES debate(id),
  number    int NOT NULL,  -- from 1, how it was first asked
  text      text NOT NULL,
  reason    text,          -- what the former wording left unclear
  model     text,          -- that suggested it
  set_by    uuid NOT NULL REFERENCES app_user(id),
  since     timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (debate_id, number)
);
CREATE TRIGGER question_wording_live AFTER INSERT ON question_wording FOR EACH ROW EXECUTE FUNCTION debate_row_changed();

-- What waits for somebody who may change these words. The wordings of an answer are the versions of its claim.
CREATE TABLE wording_proposal (
  id           uuid PRIMARY KEY,
  debate_id    uuid NOT NULL REFERENCES debate(id),
  statement_id uuid REFERENCES statement(id),  -- the first version of the answer; none for the question
  text         text NOT NULL,
  reason       text,
  created_by   uuid NOT NULL REFERENCES app_user(id),
  exchange_id  uuid REFERENCES llm_exchange(id),  -- whose moderator suggests it
  created_at   timestamptz NOT NULL DEFAULT now()
);
-- One at a time from each person and each exchange.
CREATE UNIQUE INDEX wording_proposal_once_idx ON wording_proposal (debate_id, statement_id, created_by, exchange_id) NULLS NOT DISTINCT;
CREATE TRIGGER wording_proposal_live AFTER INSERT OR UPDATE OR DELETE ON wording_proposal FOR EACH ROW EXECUTE FUNCTION debate_row_changed();
