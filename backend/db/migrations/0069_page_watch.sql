-- 0069_page_watch.sql — the pages of the web that something rests on, read again later to see whether they still say it.
-- Reading a page takes no language model: the worker opens it and looks for the figures. What a page said first is what
-- it is compared with afterwards. A reading changes nothing in a debate, even when it is not concluded.
CREATE TABLE page_watch (
  id         uuid PRIMARY KEY,  -- of the starting fact, the fact check or the prediction that it is about
  debate_id  uuid NOT NULL REFERENCES debate(id),
  kind       text NOT NULL CHECK (kind IN ('STARTING_FACT', 'CHECK', 'PREDICTION')),
  measure    text NOT NULL,     -- what is looked for, in words
  url        text NOT NULL,
  spare_url  text,              -- tried when the first one is gone: a yearly report often moves
  not_before date,              -- nothing is read until then
  asked_at   timestamptz,       -- a reading was asked for and is not done yet
  created_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX page_watch_debate_idx ON page_watch (debate_id);
CREATE TRIGGER page_watch_live AFTER INSERT OR UPDATE ON page_watch FOR EACH ROW EXECUTE FUNCTION debate_row_changed();

-- One look at a page, by the worker, or what a person found by themselves.
CREATE TABLE page_reading (
  id           uuid PRIMARY KEY,
  watch_id     uuid NOT NULL REFERENCES page_watch(id),
  outcome      text NOT NULL CHECK (outcome IN (
    'SAME',          -- the figures are still there
    'THERE',         -- the page is, and there was no figure to look for
    'MISSING',       -- the page is there but gives some of them no more: it may have been updated
    'UNVERIFIABLE',  -- nothing can be said, which never means that it is wrong
    'UPDATED', 'CONTRADICTED',  -- these two are for a person to say
    'RETRACTED')),
  trouble      text CHECK (trouble IN ('GONE', 'SILENT', 'UNREADABLE', 'NOT_FOUND')),  -- NOT_FOUND: the figures never were
  figures      text[] NOT NULL DEFAULT '{}',  -- those found, as internal/recheck writes them
  missing      text[] NOT NULL DEFAULT '{}',  -- those found before and not this time
  value        text,  -- what was read, with its unit
  passage      text,  -- the words around it
  finding      text,  -- what a person says of it, until they delete their account
  url          text NOT NULL,
  source_title text,
  by_id        uuid REFERENCES app_user(id),
  by_person    boolean NOT NULL DEFAULT false,  -- by the worker otherwise
  read_at      timestamptz NOT NULL DEFAULT clock_timestamp(),
  CHECK ((outcome = 'UNVERIFIABLE') = (trouble IS NOT NULL)),
  CHECK (by_person OR outcome NOT IN ('UPDATED', 'CONTRADICTED')),
  CHECK (by_person = (by_id IS NOT NULL))
);
CREATE INDEX page_reading_watch_idx ON page_reading (watch_id, read_at DESC);
