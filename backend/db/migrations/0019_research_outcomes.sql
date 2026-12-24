-- 0019_research_outcomes.sql — ending a research.

-- What it came to: what was found, or why it was given up. Somebody can take it up again: it is then
-- open, and what was said here stays.
CREATE TABLE research_outcome (
  id         uuid PRIMARY KEY,
  task_id    uuid NOT NULL REFERENCES research_task(id),
  status     task_status NOT NULL CHECK (status IN ('DONE', 'ABANDONED')),
  note       text NOT NULL,
  created_by uuid NOT NULL REFERENCES app_user(id),
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX research_outcome_task_idx ON research_outcome (task_id, created_at);
