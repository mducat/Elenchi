-- 0020_conclusions.sql — concluding a debate, and opening it again.

-- Since when nothing changes in the debate, until somebody opens it again.
ALTER TABLE debate ADD COLUMN concluded_at timestamptz;

-- What the debate said each time it was concluded.
CREATE TABLE conclusion (
  debate_id    uuid NOT NULL REFERENCES debate(id),
  number       int NOT NULL,  -- from 1
  snapshot_id  uuid NOT NULL REFERENCES snapshot(id),  -- the words
  content      jsonb NOT NULL,  -- what was made of them: package synthesis
  concluded_by uuid NOT NULL REFERENCES app_user(id),
  concluded_at timestamptz NOT NULL DEFAULT now(),
  reopened_by  uuid REFERENCES app_user(id),
  reopened_at  timestamptz,
  reopened_for text,  -- what is new
  PRIMARY KEY (debate_id, number),
  CHECK (num_nonnulls(reopened_by, reopened_at, reopened_for) IN (0, 3))
);
CREATE TRIGGER conclusion_live AFTER INSERT OR UPDATE ON conclusion FOR EACH ROW EXECUTE FUNCTION debate_row_changed();
