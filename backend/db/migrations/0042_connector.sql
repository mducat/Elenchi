-- 0042_connector.sql — a program that stays open on somebody's computer (scripts/connector.py), so that they
-- run the exchanges of their agents from the site. The connector makes its own key: the database only ever
-- sees its SHA-256.
CREATE TABLE llm_connector (
  id           uuid PRIMARY KEY,
  user_id      uuid NOT NULL REFERENCES app_user(id),  -- the only one who can run something on it
  name         text NOT NULL,  -- of the computer; empty once the account is deleted
  key_hash     text NOT NULL UNIQUE CHECK (key_hash ~ '^[0-9a-f]{64}$'),
  created_at   timestamptz NOT NULL DEFAULT now(),
  last_seen_at timestamptz,
  revoked_at   timestamptz
);
CREATE INDEX llm_connector_user_idx ON llm_connector (user_id);

-- Where an exchange was asked to run, if it was from the site, and how that goes. ASKED: the connector did not
-- take it yet. HALTED: it stopped before the end, and only goes on if somebody asks again.
ALTER TABLE llm_exchange ADD COLUMN connector_id uuid REFERENCES llm_connector(id),
  ADD COLUMN run_state text CHECK (run_state IN ('ASKED', 'RUNNING', 'HALTED')),
  ADD COLUMN run_asked_at timestamptz,
  ADD COLUMN halted text,  -- why, if the connector said it
  ADD CHECK ((connector_id IS NULL) = (run_state IS NULL));
CREATE INDEX llm_exchange_connector_idx ON llm_exchange (connector_id) WHERE ended_at IS NULL;
