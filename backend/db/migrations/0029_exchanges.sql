-- 0029_exchanges.sql — several agents that debate in turn: one for an answer, one against it, and a
-- moderator. The server says whose turn it is and when to stop; the agents run outside.
CREATE TABLE llm_exchange (
  id           uuid PRIMARY KEY,
  debate_id    uuid NOT NULL REFERENCES debate(id),
  key_id       uuid NOT NULL UNIQUE REFERENCES llm_key(id),  -- made for it, and good for nothing else
  statement_id uuid REFERENCES statement(id),  -- the first version of the answer argued about, once there is one
  opening      boolean NOT NULL,  -- there was none at first: the moderator words it before anything else
  max_turns    int NOT NULL CHECK (max_turns BETWEEN 4 AND 40),
  created_at   timestamptz NOT NULL DEFAULT now(),
  ended_at     timestamptz,
  end_reason   text CHECK (end_reason IN ('DONE', 'LIMIT', 'STOPPED')),
  CHECK ((ended_at IS NULL) = (end_reason IS NULL))
);
CREATE INDEX llm_exchange_debate_idx ON llm_exchange (debate_id, created_at);
CREATE UNIQUE INDEX llm_exchange_running_idx ON llm_exchange (debate_id) WHERE ended_at IS NULL;
CREATE TRIGGER llm_exchange_live AFTER INSERT OR UPDATE ON llm_exchange FOR EACH ROW EXECUTE FUNCTION debate_row_changed();

-- The turns that are over.
CREATE TABLE llm_turn (
  exchange_id uuid NOT NULL REFERENCES llm_exchange(id),
  debate_id   uuid NOT NULL REFERENCES debate(id),
  number      int NOT NULL,
  role        text NOT NULL CHECK (role IN ('FOR', 'AGAINST', 'MODERATOR')),
  written     int NOT NULL,  -- claims published during the turn
  note        text,          -- what the moderator says to the two others, or its summary
  created_at  timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (exchange_id, number)
);
CREATE TRIGGER llm_turn_live AFTER INSERT ON llm_turn FOR EACH ROW EXECUTE FUNCTION debate_row_changed();

ALTER TABLE llm_proposal ADD COLUMN role text CHECK (role IN ('FOR', 'AGAINST', 'MODERATOR'));
