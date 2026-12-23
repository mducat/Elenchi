-- 0007 — moderation actions and appeals, hidden content, notifications.

-- Every moderation decision is recorded (F-11): the audit log is this table.
CREATE TYPE moderation_action_kind AS ENUM (
  'HIDE', 'RESTORE',         -- contribution or statement text masked / shown again
  'RETRACT',                 -- an objection taken out of the computation
  'WARN', 'SUSPEND', 'REINSTATE', -- users
  'DISMISS'                  -- the report needs no action
);
CREATE TYPE appeal_status AS ENUM ('NONE', 'PENDING', 'UPHELD', 'REVERSED');

CREATE TABLE moderation_action (
  id            uuid PRIMARY KEY,
  report_id     uuid REFERENCES moderation_report(id),
  moderator_id  uuid NOT NULL REFERENCES app_user(id),
  action        moderation_action_kind NOT NULL,
  target_type   text NOT NULL,      -- contribution | statement | conflict | user
  target_id     uuid NOT NULL,
  affected_user uuid REFERENCES app_user(id), -- author of the target, who may appeal
  reason        text NOT NULL CHECK (length(btrim(reason)) >= 3),
  appeal_status appeal_status NOT NULL DEFAULT 'NONE',
  appeal_text   text,
  appealed_at   timestamptz,
  appeal_decided_by uuid REFERENCES app_user(id),
  appeal_reason text,
  appeal_decided_at timestamptz,
  created_at    timestamptz NOT NULL DEFAULT now(),
  -- An appeal is decided by someone other than the moderator who acted.
  CHECK (appeal_decided_by IS NULL OR appeal_decided_by <> moderator_id)
);
CREATE INDEX moderation_action_target_idx ON moderation_action (target_type, target_id, created_at DESC);
CREATE INDEX moderation_action_appeal_idx ON moderation_action (appeal_status) WHERE appeal_status = 'PENDING';

-- Content currently hidden. Hiding masks the text but keeps the structure, so
-- arguments that rely on a hidden statement stay traceable (P7).
CREATE TABLE moderation_hidden (
  target_type text NOT NULL,        -- contribution | statement
  target_id   uuid NOT NULL,
  action_id   uuid NOT NULL REFERENCES moderation_action(id),
  hidden_at   timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (target_type, target_id)
);

-- Notifications store identifiers only; text is resolved when they are read, so a
-- hidden or erased statement never leaks through an old notification.
CREATE TABLE notification (
  id           uuid PRIMARY KEY,
  user_id      uuid NOT NULL REFERENCES app_user(id),
  type         text NOT NULL,
  debate_id    uuid REFERENCES debate(id),
  subject_type text NOT NULL,       -- statement | inference | conflict | critical_question | contribution | moderation_action
  subject_id   uuid NOT NULL,
  actor_id     uuid REFERENCES app_user(id),
  created_at   timestamptz NOT NULL DEFAULT now(),
  read_at      timestamptz
);
CREATE INDEX notification_user_idx ON notification (user_id, created_at DESC);
CREATE INDEX notification_unread_idx ON notification (user_id) WHERE read_at IS NULL;
