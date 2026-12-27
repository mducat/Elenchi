-- 0065_assumptions.sql — what a reasoning of agents leaves unsaid.
-- A premise can be an assumption ('ASSUMPTION' as its role): what its author takes for granted, without which the
-- reason would not back the claim. It counts as any premise does. The proposal says which model wrote it.
ALTER TABLE llm_proposal DROP CONSTRAINT llm_proposal_gap_check;
ALTER TABLE llm_proposal ADD CONSTRAINT llm_proposal_gap_check
  CHECK (gap IN ('ANSWER', 'REASON', 'OBJECTION', 'QUESTION', 'REPLY', 'MEANING', 'IMPLICATION', 'ASSUMPTION'));

-- Whether two possible answers can both be right, in the words of the moderator of an exchange. It is what it says, for
-- the readers: no status is worked out from it. The latest word on a pair replaces the former one.
CREATE TABLE answer_relation (
  debate_id   uuid NOT NULL REFERENCES debate(id),
  first_id    uuid NOT NULL REFERENCES statement(id),  -- the first version of each answer, the lowest id first
  second_id   uuid NOT NULL REFERENCES statement(id),
  exclusive   boolean NOT NULL,
  reason      text NOT NULL,
  exchange_id uuid NOT NULL REFERENCES llm_exchange(id),
  created_at  timestamptz NOT NULL DEFAULT clock_timestamp(),
  PRIMARY KEY (debate_id, first_id, second_id),
  CHECK (first_id < second_id)
);
CREATE TRIGGER answer_relation_live AFTER INSERT OR UPDATE ON answer_relation FOR EACH ROW EXECUTE FUNCTION debate_row_changed();
