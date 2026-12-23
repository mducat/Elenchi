-- 0010_vocabulary.sql — the dictionary of meanings used by the text analysis module, as a
-- graph: concepts and actions, their labels, and "is a kind of" / "is part of" links.
-- Rows without a debate are shared by all debates and written by cmd/migrate from the
-- dictionary shipped with the module. A debate adds its own rows over them; a row with the
-- key of a shared term extends that term, for this debate only.

CREATE TABLE vocabulary_term (
  id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  debate_id  uuid REFERENCES debate(id) ON DELETE CASCADE,
  key        text NOT NULL CHECK (length(key) BETWEEN 1 AND 100),
  kind       text NOT NULL CHECK (kind IN ('CONCEPT', 'ACTION')),
  definition text NOT NULL DEFAULT '',
  attributes jsonb NOT NULL DEFAULT '{}',  -- place, measured process, effect of an action
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE NULLS NOT DISTINCT (debate_id, key)
);

CREATE TABLE vocabulary_label (
  id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  term_id    uuid NOT NULL REFERENCES vocabulary_term(id) ON DELETE CASCADE,
  label      text NOT NULL CHECK (length(btrim(label)) BETWEEN 1 AND 80),
  position   integer NOT NULL DEFAULT 0,
  created_by uuid REFERENCES app_user(id),
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (term_id, label)
);

-- The target is a key, not a row: a debate's term may point to a shared one.
CREATE TABLE vocabulary_link (
  term_id    uuid NOT NULL REFERENCES vocabulary_term(id) ON DELETE CASCADE,
  kind       text NOT NULL CHECK (kind IN ('BROADER', 'PART_OF')),
  target_key text NOT NULL,
  PRIMARY KEY (term_id, kind, target_key)
);
