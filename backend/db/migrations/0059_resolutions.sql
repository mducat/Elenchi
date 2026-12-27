-- 0059_resolutions.sql — once agents have debated, they can look for a way out: what would change the mind of each side,
-- proposals that the others could accept, how each side judges them, and what a neutral agent recommends. It runs outside,
-- like an exchange, and changes nothing in the debate: concluding it stays the choice of a person.
CREATE TABLE debate_resolution (
  id           uuid PRIMARY KEY,
  debate_id    uuid NOT NULL REFERENCES debate(id),
  exchange_id  uuid NOT NULL REFERENCES llm_exchange(id),  -- the one that it starts from
  key_id       uuid NOT NULL UNIQUE REFERENCES llm_key(id),  -- made for it, and good for nothing else
  sides        text[] NOT NULL CHECK (cardinality(sides) >= 2),  -- FOR and AGAINST, or the camps, in the order in which they speak
  looks_up     boolean NOT NULL,  -- facts that would change the mind of a side are looked up online
  held_side    text,  -- the side that a person speaks for, if one does
  holder_id    uuid REFERENCES app_user(id),
  created_at   timestamptz NOT NULL DEFAULT clock_timestamp(),
  ended_at     timestamptz,
  end_reason   text CHECK (end_reason IN ('DONE', 'STOPPED')),
  connector_id uuid REFERENCES llm_connector(id),  -- these four as in llm_exchange
  run_state    text CHECK (run_state IN ('ASKED', 'RUNNING', 'WAITING', 'HALTED')),
  run_asked_at timestamptz,
  halted       text,
  CHECK ((ended_at IS NULL) = (end_reason IS NULL)),
  CHECK ((connector_id IS NULL) = (run_state IS NULL)),
  CHECK ((held_side IS NULL) = (holder_id IS NULL)),
  CHECK (held_side IS NULL OR held_side = ANY (sides))
);
CREATE INDEX debate_resolution_idx ON debate_resolution (debate_id, created_at);
CREATE UNIQUE INDEX debate_resolution_running_idx ON debate_resolution (debate_id) WHERE ended_at IS NULL;
CREATE INDEX debate_resolution_connector_idx ON debate_resolution (connector_id) WHERE ended_at IS NULL;
CREATE TRIGGER debate_resolution_live AFTER INSERT OR UPDATE ON debate_resolution FOR EACH ROW EXECUTE FUNCTION debate_row_changed();

CREATE TABLE resolution_step (
  resolution_id uuid NOT NULL REFERENCES debate_resolution(id),
  debate_id     uuid NOT NULL REFERENCES debate(id),
  number        int NOT NULL,
  kind          text NOT NULL CHECK (kind IN ('PIVOT', 'FACTS', 'PROPOSAL', 'TRIAL', 'CONCLUSION')),
  side          text,  -- who spoke; none for the agents that take no side
  content       jsonb, -- ResolutionContent in the contract; none once its author erased what they wrote
  author_id     uuid REFERENCES app_user(id),  -- the person who wrote, or whose turn it was, instead of a model
  created_at    timestamptz NOT NULL DEFAULT clock_timestamp(),
  PRIMARY KEY (resolution_id, number),
  CHECK ((side IS NULL) = (kind IN ('FACTS', 'CONCLUSION')))
);
CREATE INDEX resolution_step_debate_idx ON resolution_step (debate_id);
CREATE TRIGGER resolution_step_live AFTER INSERT ON resolution_step FOR EACH ROW EXECUTE FUNCTION debate_row_changed();
