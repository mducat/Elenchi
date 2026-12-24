-- 0014_debate_answers.sql — the possible answers to the question of a debate.
-- An answer is one of the debate's statements. The reasons for it and the objections to it
-- are ordinary inferences and conflicts, so what a claim is there for is read in the graph
-- and never stored twice.

CREATE TABLE debate_answer (
  debate_id    uuid NOT NULL REFERENCES debate(id),
  statement_id uuid NOT NULL REFERENCES statement(id),  -- root of the version chain: a rewording stays an answer
  position     integer NOT NULL,
  created_by   uuid REFERENCES app_user(id),
  created_at   timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (debate_id, statement_id)
);
CREATE TRIGGER debate_answer_live AFTER INSERT OR DELETE ON debate_answer FOR EACH ROW EXECUTE FUNCTION debate_row_changed();
