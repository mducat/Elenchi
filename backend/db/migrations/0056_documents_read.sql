-- 0056_documents_read.sql — agents can debate in a private debate, for a member of its group, and read the documents that
-- a person lets them read, one by one. What they were given is kept, as references only, so that the group can tell.
ALTER TABLE document ADD COLUMN for_agents boolean NOT NULL DEFAULT false;
CREATE TRIGGER document_read_live AFTER UPDATE OF for_agents ON document FOR EACH ROW EXECUTE FUNCTION debate_row_changed();

CREATE TABLE document_sent (
  id            uuid PRIMARY KEY,
  debate_id     uuid NOT NULL REFERENCES debate(id),
  exchange_id   uuid NOT NULL REFERENCES llm_exchange(id),
  document_id   uuid REFERENCES document(id),  -- none once it is deleted
  turn          int NOT NULL,
  kind          text NOT NULL CHECK (kind IN ('OUTLINE', 'PASSAGES', 'RESULT')),
  position      int,                           -- of PASSAGES: the first one, and the last
  last_position int,
  excerpts      int NOT NULL DEFAULT 1,        -- how many it counts for, when it is long
  sheet         int,                           -- of a RESULT
  cells         text,
  formula       text,
  result        text,
  created_at    timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX document_sent_debate_idx ON document_sent (debate_id, created_at);
CREATE INDEX document_sent_exchange_idx ON document_sent (exchange_id, turn);
CREATE UNIQUE INDEX document_sent_outline_idx ON document_sent (exchange_id, document_id) WHERE kind = 'OUTLINE';
CREATE TRIGGER document_sent_live AFTER INSERT ON document_sent FOR EACH ROW EXECUTE FUNCTION debate_row_changed();

-- What was calculated from the cells that a claim quotes.
ALTER TABLE document_citation ADD COLUMN formula text, ADD COLUMN result text,
  ADD CONSTRAINT document_citation_result_check CHECK (num_nonnulls(formula, result) IN (0, 2) AND (formula IS NULL OR cells IS NOT NULL));
DROP INDEX document_citation_once_idx;
CREATE UNIQUE INDEX document_citation_once_idx ON document_citation (document_id, statement_id, COALESCE(position, 0), md5(COALESCE(quote, '')), COALESCE(sheet, 0), COALESCE(cells, ''), md5(COALESCE(formula, '')));

CREATE OR REPLACE FUNCTION forget_document() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  UPDATE document_citation SET document_id = NULL, position = NULL, quote = NULL, sheet = NULL, cells = NULL, formula = NULL, result = NULL WHERE document_id = OLD.id;
  UPDATE document_sent SET document_id = NULL, position = NULL, last_position = NULL, sheet = NULL, cells = NULL, formula = NULL, result = NULL WHERE document_id = OLD.id;
  RETURN OLD;
END $$;
