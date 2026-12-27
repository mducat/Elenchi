-- 0071_fact_followup.sql — what becomes of a fact that a debate rests on: the claims that use it, the day when it can
-- change, what somebody makes of a change, and the debates whose pages are read again every month.
ALTER TABLE page_watch ADD COLUMN due_on date;          -- the first day to come that its words name
ALTER TABLE page_watch ADD COLUMN due_told timestamptz; -- the person who follows the debate was told

-- Claims are found to use a fact by the figures that they share, without being kept. This corrects or completes it.
CREATE TABLE fact_use (
  watch_id     uuid NOT NULL REFERENCES page_watch(id),
  debate_id    uuid NOT NULL REFERENCES debate(id),
  statement_id uuid NOT NULL,  -- the claim, whatever its version
  used         boolean NOT NULL,
  by_id        uuid REFERENCES app_user(id),  -- none for the agent that wrote the claim
  created_at   timestamptz NOT NULL DEFAULT clock_timestamp(),
  PRIMARY KEY (watch_id, debate_id, statement_id)
);
CREATE INDEX fact_use_debate_idx ON fact_use (debate_id);

-- What somebody decides after a change. It is kept beside the conclusion, which stays as it was written.
CREATE TABLE fact_ruling (
  id         uuid PRIMARY KEY,
  watch_id   uuid NOT NULL REFERENCES page_watch(id),
  debate_id  uuid NOT NULL REFERENCES debate(id),
  holds      boolean NOT NULL,
  note       text,  -- none once its author deleted their account
  by_id      uuid NOT NULL REFERENCES app_user(id),
  created_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX fact_ruling_debate_idx ON fact_ruling (debate_id, created_at);
CREATE TRIGGER fact_ruling_live AFTER INSERT ON fact_ruling FOR EACH ROW EXECUTE FUNCTION debate_row_changed();

-- Somebody follows a debate: its pages are read again every month, and they are told of what changed and of the days that come.
CREATE TABLE page_plan (
  debate_id  uuid PRIMARY KEY REFERENCES debate(id),
  by_id      uuid NOT NULL REFERENCES app_user(id),
  next_at    timestamptz NOT NULL,
  created_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
