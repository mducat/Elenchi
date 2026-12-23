-- 0009_integrity.sql — anomaly signals (§10.5): review signals are computed on demand
-- from the existing tables; only a moderator's decision that a pattern is benign is
-- stored, so that it is not shown again. Signals never sanction anyone by themselves.

CREATE TABLE integrity_signal_dismissal (
  key          text PRIMARY KEY,
  kind         text NOT NULL,
  dismissed_by uuid NOT NULL REFERENCES app_user(id),
  reason       text NOT NULL,
  dismissed_at timestamptz NOT NULL DEFAULT now()
);

-- Speeds up the "accounts created together" signal.
CREATE INDEX IF NOT EXISTS app_user_created_idx ON app_user (created_at);
