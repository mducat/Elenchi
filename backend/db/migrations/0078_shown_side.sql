-- 0078_shown_side.sql — the side that somebody chose to show in a debate, next to their name on their posts.
-- Only they set it, never what they accept or answer for themselves. Each change adds a row, for a post to say the side that
-- its author showed when they wrote it. Taking it back deletes them all: an opinion that somebody no longer shows leaves no
-- trace, in events either. It weighs nothing in the debate.

CREATE TABLE shown_side (
  id        bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  debate_id uuid NOT NULL REFERENCES debate(id),
  user_id   uuid NOT NULL REFERENCES app_user(id),
  stance    text NOT NULL CHECK (stance IN ('FOR', 'AGAINST', 'UNDECIDED')),
  answer_id uuid REFERENCES statement(id),  -- in the words that they chose
  since     timestamptz NOT NULL DEFAULT clock_timestamp(),
  CHECK ((stance = 'UNDECIDED') = (answer_id IS NULL))
);
CREATE INDEX shown_side_idx ON shown_side (debate_id, user_id, id);
CREATE INDEX shown_side_user_idx ON shown_side (user_id);
CREATE TRIGGER shown_side_live AFTER INSERT OR DELETE ON shown_side FOR EACH ROW EXECUTE FUNCTION debate_row_changed();
