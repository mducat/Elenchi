-- 0035_camps.sql — an exchange between several camps, each defending a possible answer, instead of one
-- agent for an answer and one against it. A camp can join later, when nobody holds a position that the
-- debate leaves open. The issues are what sets them apart, and where each stands on them over time.
ALTER TABLE llm_exchange ADD COLUMN camps boolean NOT NULL DEFAULT false,
  DROP CONSTRAINT llm_exchange_max_turns_check, ADD CONSTRAINT llm_exchange_max_turns_check CHECK (max_turns BETWEEN 4 AND 80);

CREATE TABLE llm_camp (
  exchange_id  uuid NOT NULL REFERENCES llm_exchange(id),
  debate_id    uuid NOT NULL REFERENCES debate(id),
  number       int NOT NULL,  -- they speak in this order
  name         text NOT NULL,
  statement_id uuid REFERENCES statement(id),  -- the first version of the answer it defends, once it takes part
  text         text NOT NULL,  -- how that answer was first worded
  why          text,           -- what the debate leaves open without it
  after_turn   int NOT NULL,   -- it was proposed, then joined, once that many turns were over
  joined_at    timestamptz,    -- none while it is only proposed
  PRIMARY KEY (exchange_id, number),
  CHECK ((joined_at IS NULL) = (statement_id IS NULL))
);
CREATE UNIQUE INDEX llm_camp_name_idx ON llm_camp (exchange_id, lower(name));
CREATE TRIGGER llm_camp_live AFTER INSERT OR UPDATE ON llm_camp FOR EACH ROW EXECUTE FUNCTION debate_row_changed();

CREATE TABLE llm_issue (
  id          uuid PRIMARY KEY,
  exchange_id uuid NOT NULL REFERENCES llm_exchange(id),
  debate_id   uuid NOT NULL REFERENCES debate(id),
  number      int NOT NULL,
  text        text NOT NULL,
  turn        int NOT NULL,  -- of the moderator who raised it
  UNIQUE (exchange_id, number)
);

-- Where a camp says it stands. Nothing is replaced: a later one tells that it changed its mind.
CREATE TABLE llm_stance (
  issue_id uuid NOT NULL REFERENCES llm_issue(id),
  camp     text NOT NULL,
  turn     int NOT NULL,
  holds    boolean NOT NULL,
  reason   text,
  PRIMARY KEY (issue_id, camp, turn)
);

-- The name of the camp whose turn it was, or that wrote a claim.
ALTER TABLE llm_turn ADD COLUMN camp text, DROP CONSTRAINT llm_turn_role_check,
  ADD CONSTRAINT llm_turn_role_check CHECK (role IN ('FOR', 'AGAINST', 'MODERATOR', 'CAMP') AND (role = 'CAMP') = (camp IS NOT NULL));
ALTER TABLE llm_proposal ADD COLUMN camp text, DROP CONSTRAINT llm_proposal_role_check,
  ADD CONSTRAINT llm_proposal_role_check CHECK (role IN ('FOR', 'AGAINST', 'MODERATOR', 'CAMP') AND (role = 'CAMP') = (camp IS NOT NULL));
