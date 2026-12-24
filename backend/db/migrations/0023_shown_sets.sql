-- 0023_shown_sets.sql — a named group that its author chose to show to whoever can read the debate.
ALTER TABLE claim_set ADD COLUMN shown_at timestamptz;
CREATE INDEX claim_set_shown_idx ON claim_set (debate_id, shown_at DESC) WHERE shown_at IS NOT NULL;
