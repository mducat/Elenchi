-- 0077_dug_points.sql — each camp says at its first turn what would change its mind. Right after, the moderator chooses the few
-- issues that the exchange goes into, and says of each what kind of disagreement it is, since they are not settled the same way.
ALTER TABLE llm_exchange ADD COLUMN digs boolean NOT NULL DEFAULT false;  -- the older ones went on without

ALTER TABLE llm_issue
  ADD COLUMN kind text CHECK (kind IN ('FACT', 'WORD', 'FUTURE', 'VALUE')),  -- none unless the exchange goes into it
  ADD COLUMN question text,  -- the same point, as a short question for readers
  ADD COLUMN word text,      -- of a WORD: the one that the camps take in different senses
  ADD COLUMN left_out text,  -- why the exchange does not go into it
  -- Of a FACT: what an agent that takes no side found online about it.
  ADD COLUMN verdict text CHECK (verdict IN ('CONFIRMED', 'PARTLY', 'CONTRADICTED', 'NOT_FOUND')),
  ADD COLUMN finding text,
  ADD COLUMN source_url text,
  ADD COLUMN source_title text,
  -- What it came to, as the moderator says when it sums up.
  ADD COLUMN outcome text CHECK (outcome IN ('SETTLED', 'NARROWED', 'OPEN', 'CHOICE')),
  ADD COLUMN outcome_text text,
  ADD COLUMN missing text,  -- what one would have to know to go further
  ADD CHECK ((kind IS NULL) = (question IS NULL)),
  ADD CHECK (kind IS NULL OR left_out IS NULL),
  ADD CHECK ((verdict IS NULL) = (finding IS NULL)),
  ADD CHECK (verdict IS NULL OR verdict = 'NOT_FOUND' OR source_url IS NOT NULL),
  ADD CHECK ((outcome IS NULL) = (outcome_text IS NULL));

-- What a camp would do or say on an issue, as one sentence: that it contests it does not tell.
ALTER TABLE llm_stance ADD COLUMN proposes text;

-- What would change the mind of a camp, said once, before the others answered it.
CREATE TABLE llm_crux (
  exchange_id uuid NOT NULL REFERENCES llm_exchange(id),
  debate_id   uuid NOT NULL REFERENCES debate(id),
  camp        text NOT NULL,
  turn        int NOT NULL,
  shown       text NOT NULL,  -- if this was shown
  then_says   text NOT NULL,  -- it would say this instead
  issue_id    uuid REFERENCES llm_issue(id),  -- the one on which it turns, as the moderator says
  PRIMARY KEY (exchange_id, camp)
);
