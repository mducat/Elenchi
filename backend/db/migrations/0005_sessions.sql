-- 0005_sessions.sql — server-side login sessions (OIDC mode, §12.1).
-- The browser only holds a random token in an HttpOnly cookie; the database keeps
-- its SHA-256, so a database leak does not leak usable session tokens.
CREATE TABLE user_session (
  id_hash      text PRIMARY KEY,
  user_id      uuid NOT NULL REFERENCES app_user(id),
  created_at   timestamptz NOT NULL DEFAULT now(),
  expires_at   timestamptz NOT NULL,
  last_seen_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX user_session_user_idx ON user_session (user_id);
CREATE INDEX user_session_expiry_idx ON user_session (expires_at);
