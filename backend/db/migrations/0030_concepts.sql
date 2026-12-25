-- 0030_concepts.sql — the notions a debate rests on, and what people take them to mean.
-- A meaning is one of the debate's statements, so it is objected to, accepted and argued from like
-- any other. What it implies is an ordinary inference that starts from it, never stored twice.

CREATE TABLE debate_concept (
  id         uuid PRIMARY KEY,
  debate_id  uuid NOT NULL REFERENCES debate(id),
  name       text NOT NULL,
  created_by uuid REFERENCES app_user(id),
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX debate_concept_name_idx ON debate_concept (debate_id, lower(name));
CREATE TRIGGER debate_concept_live AFTER INSERT OR DELETE ON debate_concept FOR EACH ROW EXECUTE FUNCTION debate_row_changed();

CREATE TABLE concept_meaning (
  concept_id   uuid NOT NULL REFERENCES debate_concept(id) ON DELETE CASCADE,
  statement_id uuid NOT NULL REFERENCES statement(id),  -- root of the version chain
  debate_id    uuid NOT NULL REFERENCES debate(id),
  created_by   uuid REFERENCES app_user(id),
  created_at   timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (concept_id, statement_id)
);
CREATE INDEX concept_meaning_debate_idx ON concept_meaning (debate_id);
CREATE TRIGGER concept_meaning_live AFTER INSERT OR DELETE ON concept_meaning FOR EACH ROW EXECUTE FUNCTION debate_row_changed();

-- In which sense a claim takes a word, when somebody said it.
CREATE TABLE concept_use (
  concept_id   uuid NOT NULL,
  statement_id uuid NOT NULL REFERENCES statement(id),  -- root of the version chain
  meaning_id   uuid NOT NULL,
  debate_id    uuid NOT NULL REFERENCES debate(id),
  created_by   uuid REFERENCES app_user(id),
  created_at   timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (concept_id, statement_id),
  FOREIGN KEY (concept_id, meaning_id) REFERENCES concept_meaning(concept_id, statement_id) ON DELETE CASCADE
);
CREATE INDEX concept_use_debate_idx ON concept_use (debate_id);
CREATE TRIGGER concept_use_live AFTER INSERT OR UPDATE OR DELETE ON concept_use FOR EACH ROW EXECUTE FUNCTION debate_row_changed();

-- Models propose a meaning, of a concept of the debate (`target_id`) or of one to add (`concept`),
-- and what a meaning implies.
ALTER TABLE llm_proposal ADD COLUMN concept text;
ALTER TABLE llm_proposal DROP CONSTRAINT llm_proposal_gap_check, DROP CONSTRAINT llm_proposal_check;
ALTER TABLE llm_proposal
  ADD CONSTRAINT llm_proposal_gap_check CHECK (gap IN ('ANSWER', 'REASON', 'OBJECTION', 'QUESTION', 'REPLY', 'MEANING', 'IMPLICATION')),
  ADD CONSTRAINT llm_proposal_target_check CHECK (CASE gap WHEN 'ANSWER' THEN target_id IS NULL
    WHEN 'MEANING' THEN (target_id IS NULL) = (concept IS NOT NULL) ELSE target_id IS NOT NULL END);

-- The debates that left everything to models still do.
UPDATE debate SET settings = jsonb_set(settings, '{llm_gaps}', settings->'llm_gaps' || '["MEANING", "IMPLICATION"]')
WHERE settings->'llm_gaps' @> '["ANSWER", "REASON", "OBJECTION", "QUESTION", "REPLY"]';

-- The turns in which agents defined the concepts, before they argued.
ALTER TABLE llm_turn ADD COLUMN defining boolean NOT NULL DEFAULT false;
