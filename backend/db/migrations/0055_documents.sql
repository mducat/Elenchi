-- 0055_documents.sql — the documents that a group links to a private debate: their files, what is read in them, and
-- what claims quote from them. Only the members of the group read any of it, and no model does.
CREATE TABLE document (
  id         uuid PRIMARY KEY,
  debate_id  uuid NOT NULL REFERENCES debate(id),
  name       text NOT NULL,
  kind       text NOT NULL CHECK (kind IN ('PDF', 'DOCX', 'XLSX', 'CSV', 'TEXT')),
  data       bytea NOT NULL,
  size       int NOT NULL,
  pages      int NOT NULL,       -- 0 for a file that has none
  passages   int NOT NULL,
  sheets     jsonb NOT NULL,     -- [{name, columns, rows}]
  added_by   uuid NOT NULL REFERENCES app_user(id),
  created_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX document_debate_idx ON document (debate_id, created_at);

CREATE TABLE document_passage (
  document_id uuid NOT NULL REFERENCES document(id) ON DELETE CASCADE,
  position    int NOT NULL,      -- in the document, from 1
  page        int NOT NULL,
  number      int NOT NULL,      -- in the page, or in the document when it has no pages
  heading     text NOT NULL,     -- what it is under
  title       boolean NOT NULL,  -- it is a heading itself
  text        text NOT NULL,
  PRIMARY KEY (document_id, position)
);

CREATE TABLE document_row (
  document_id uuid NOT NULL REFERENCES document(id) ON DELETE CASCADE,
  sheet       int NOT NULL,      -- from 1
  row         int NOT NULL,
  cells       jsonb NOT NULL,    -- [{s: what is shown, v: the value behind it when it differs}]
  PRIMARY KEY (document_id, sheet, row)
);

-- A quote of a passage, or the cells of a sheet, for a claim. Its words go with the document, not the claim.
CREATE TABLE document_citation (
  id           uuid PRIMARY KEY,
  debate_id    uuid NOT NULL REFERENCES debate(id),
  statement_id uuid NOT NULL REFERENCES statement(id),  -- the first version of the claim
  document_id  uuid REFERENCES document(id),            -- none once it is deleted
  position     int,
  quote        text,
  sheet        int,
  cells        text,             -- like B2:C7
  created_by   uuid NOT NULL REFERENCES app_user(id),
  created_at   timestamptz NOT NULL DEFAULT clock_timestamp(),
  CHECK (CASE WHEN document_id IS NULL THEN num_nonnulls(position, quote, sheet, cells) = 0
              ELSE num_nonnulls(position, quote) = 2 AND num_nonnulls(sheet, cells) = 0
                OR num_nonnulls(sheet, cells) = 2 AND num_nonnulls(position, quote) = 0 END)
);
CREATE INDEX document_citation_statement_idx ON document_citation (statement_id);
CREATE UNIQUE INDEX document_citation_once_idx ON document_citation (document_id, statement_id, COALESCE(position, 0), md5(COALESCE(quote, '')), COALESCE(sheet, 0), COALESCE(cells, ''));

CREATE FUNCTION forget_document() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  UPDATE document_citation SET document_id = NULL, position = NULL, quote = NULL, sheet = NULL, cells = NULL WHERE document_id = OLD.id;
  RETURN OLD;
END $$;
CREATE TRIGGER document_forgotten BEFORE DELETE ON document FOR EACH ROW EXECUTE FUNCTION forget_document();

CREATE TRIGGER document_live AFTER INSERT OR DELETE ON document FOR EACH ROW EXECUTE FUNCTION debate_row_changed();
CREATE TRIGGER document_citation_live AFTER INSERT OR DELETE ON document_citation FOR EACH ROW EXECUTE FUNCTION debate_row_changed();
