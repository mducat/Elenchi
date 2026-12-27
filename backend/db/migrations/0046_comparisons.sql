-- 0046_comparisons.sql — two debates of models read side by side. An agent of who asks tells which of their points
-- say the same; it runs outside, like those of an exchange, and changes nothing in the debates.
CREATE TABLE debate_comparison (
  id           uuid PRIMARY KEY,
  first_id     uuid NOT NULL REFERENCES debate(id),  -- the older one
  second_id    uuid NOT NULL REFERENCES debate(id),
  key_id       uuid NOT NULL UNIQUE REFERENCES llm_key(id),  -- made for it, and good for nothing else
  created_at   timestamptz NOT NULL DEFAULT clock_timestamp(),
  ended_at     timestamptz,
  end_reason   text CHECK (end_reason IN ('DONE', 'STOPPED')),  -- STOPPED: another one took its place
  connector_id uuid REFERENCES llm_connector(id),  -- these four as in llm_exchange
  run_state    text CHECK (run_state IN ('ASKED', 'RUNNING', 'HALTED')),
  run_asked_at timestamptz,
  halted       text,
  CHECK (first_id <> second_id),
  CHECK ((ended_at IS NULL) = (end_reason IS NULL)),
  CHECK ((connector_id IS NULL) = (run_state IS NULL))
);
CREATE INDEX debate_comparison_idx ON debate_comparison (first_id, second_id, created_at);
CREATE INDEX debate_comparison_second_idx ON debate_comparison (second_id);
CREATE INDEX debate_comparison_connector_idx ON debate_comparison (connector_id) WHERE ended_at IS NULL;

-- What it found. Each side holds the first versions of claims, or points at stake (llm_issue).
CREATE TABLE comparison_match (
  comparison_id uuid NOT NULL REFERENCES debate_comparison(id),
  number        int NOT NULL,
  kind          text NOT NULL CHECK (kind IN ('POINT', 'CASE', 'MEASURE')),  -- POINT: an answer, something granted or a point at stake
  name          text,  -- of a case or a measure
  in_first      uuid[] NOT NULL,
  in_second     uuid[] NOT NULL,
  -- SAME and OPPOSITE were found by two readings that did not know of each other, CLOSE is unsure. None when only one debate has it.
  relation      text CHECK (relation IN ('SAME', 'OPPOSITE', 'CLOSE')),
  note          text,  -- what differs
  judged        boolean,  -- whether it is the same, once who asked said so
  PRIMARY KEY (comparison_id, number),
  CHECK ((kind = 'POINT') = (name IS NULL)),
  CHECK (cardinality(in_first) + cardinality(in_second) > 0),
  CHECK ((relation IS NULL) = (cardinality(in_first) = 0 OR cardinality(in_second) = 0)),
  CHECK (relation IS NOT NULL OR kind <> 'POINT')
);
