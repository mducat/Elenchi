-- What an objection does to what it aims at: it contradicts it, doubts that it is shown, or only limits it. Said by whoever
-- objects, then disputed by whoever wrote the target and decided by a third party. Nothing is known of an objection
-- without a row, which counts as one that contradicts.
CREATE TABLE objection_type (
  id          uuid PRIMARY KEY,
  conflict_id uuid NOT NULL REFERENCES conflict(id) ON DELETE CASCADE,
  said_by     text NOT NULL CHECK (said_by IN ('AUTHOR', 'TARGET', 'ARBITER')),
  type        text NOT NULL CHECK (type IN ('CONTRADICTION', 'DOUBT', 'LIMIT')),
  reason      text, -- the limit that the author of the target recognises, or why it was decided so
  side        text, -- in an exchange between agents: a role, or the name of a camp
  created_by  uuid REFERENCES app_user(id),
  created_at  timestamptz NOT NULL DEFAULT now(),
  CHECK (said_by <> 'TARGET' OR type = 'LIMIT'),
  CHECK (said_by = 'AUTHOR' OR reason IS NOT NULL)
);
CREATE INDEX objection_type_conflict_idx ON objection_type (conflict_id, created_at);
