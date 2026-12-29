-- 0066_calculations.sql — a debate can argue about a calculation: values, formulas and stocks, year by year, that all share.
-- An answer is a version of it, the list of what it changes there. A critique aims at a value, at something left out or at
-- how it is worked out, and says what it would put instead. It changes nothing until whoever wrote what it aims at accepts it.
-- Formulas are read by internal/calc and never run as code. No status of a claim is worked out from a calculation.
CREATE TABLE calculation (
  debate_id  uuid PRIMARY KEY REFERENCES debate(id),
  content    jsonb NOT NULL,  -- calc.Model
  first      jsonb NOT NULL,  -- as it was written, before any critique
  author_id  uuid NOT NULL REFERENCES app_user(id),
  model      text,  -- the language model that wrote it for them, if one did; likewise below
  created_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE TRIGGER calculation_live AFTER INSERT OR UPDATE OR DELETE ON calculation FOR EACH ROW EXECUTE FUNCTION debate_row_changed();

CREATE TABLE calculation_version (
  id            uuid PRIMARY KEY,
  debate_id     uuid NOT NULL REFERENCES calculation(debate_id) ON DELETE CASCADE,
  name          text NOT NULL,  -- of a camp, or of what it proposes
  answer        text NOT NULL,
  reading       text,  -- what its author concludes from it
  left_out      jsonb NOT NULL,
  changes       jsonb NOT NULL,  -- calc.Change, in order; those that a critique brought come last
  first_changes jsonb NOT NULL,
  author_id     uuid NOT NULL REFERENCES app_user(id),
  model         text,
  created_at    timestamptz NOT NULL DEFAULT clock_timestamp(),
  UNIQUE (debate_id, name)
);
CREATE TRIGGER calculation_version_live AFTER INSERT OR UPDATE OR DELETE ON calculation_version FOR EACH ROW EXECUTE FUNCTION debate_row_changed();

CREATE TABLE calculation_critique (
  id            uuid PRIMARY KEY,
  debate_id     uuid NOT NULL REFERENCES calculation(debate_id) ON DELETE CASCADE,
  version_id    uuid REFERENCES calculation_version(id) ON DELETE CASCADE,  -- none for the calculation that all share
  kind          text NOT NULL CHECK (kind IN ('VALUE', 'OMISSION', 'CALCULATION')),
  target        text,  -- the id of a value, a line or a stock; none for something left out
  text          text NOT NULL,
  changes       jsonb NOT NULL,  -- what it would put instead; none when it gives no figure
  was           float8,  -- the outcome when it was written, without its changes and with them
  would         float8,
  url           text,
  quote         text,
  speaker       text,  -- the camp that speaks, if one does
  author_id     uuid NOT NULL REFERENCES app_user(id),
  model         text,
  created_at    timestamptz NOT NULL DEFAULT clock_timestamp(),
  verdict       text CHECK (verdict IN ('ACCEPT', 'PARTLY', 'REFUSE')),
  reply         text,  -- none once its author erased it
  reply_changes jsonb,
  replied_by    uuid REFERENCES app_user(id),
  reply_model   text,
  replied_at    timestamptz,
  CHECK ((was IS NULL) = (would IS NULL)),
  CHECK ((verdict IS NULL) = (replied_at IS NULL))
);
CREATE INDEX calculation_critique_idx ON calculation_critique (debate_id, created_at);
CREATE TRIGGER calculation_critique_live AFTER INSERT OR UPDATE OR DELETE ON calculation_critique FOR EACH ROW EXECUTE FUNCTION debate_row_changed();
