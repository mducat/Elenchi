-- 0079_points.sql — a debate point by point: a reader takes one of the views that a point opposes, or adds one, then writes.

-- A message that its author placed themselves, by the view they had taken: what it does is known without reading it. It can be
-- placed again. The point is the debate itself for its question, an issue between camps, or the first version of a disputed claim.
CREATE TABLE point_post (
  contribution_id uuid PRIMARY KEY REFERENCES contribution(id),
  debate_id       uuid NOT NULL REFERENCES debate(id),
  point_id        uuid NOT NULL,
  statement_id    uuid REFERENCES statement(id),        -- the first version of what it says; none for a remark
  adds            boolean NOT NULL DEFAULT false,       -- that claim is a new view on the point
  view            text,                                 -- it gives a reason for this one
  answers         uuid REFERENCES statement(id),        -- or objects to this claim
  limits          boolean NOT NULL DEFAULT false,       -- and only limits it
  CHECK (NOT (adds AND answers IS NOT NULL)),
  CHECK (view IS NULL OR answers IS NULL),
  CHECK (NOT limits OR answers IS NOT NULL),
  CHECK (statement_id IS NOT NULL OR NOT adds)
);
CREATE INDEX point_post_debate_idx ON point_post (debate_id);
CREATE TRIGGER point_post_live AFTER INSERT OR UPDATE ON point_post FOR EACH ROW EXECUTE FUNCTION debate_row_changed();

-- The view somebody takes on a point, and when they last came. Both are theirs alone: no trigger announces them, and no event
-- records them.
CREATE TABLE point_choice (
  user_id   uuid NOT NULL REFERENCES app_user(id),
  debate_id uuid NOT NULL REFERENCES debate(id),
  point_id  uuid NOT NULL,
  view      text NOT NULL,
  chosen_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (user_id, point_id)
);
CREATE TABLE debate_visit (
  user_id   uuid NOT NULL REFERENCES app_user(id),
  debate_id uuid NOT NULL REFERENCES debate(id),
  since     timestamptz,           -- when the visit before this one ended: what is newer is news
  seen_at   timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (user_id, debate_id)
);
