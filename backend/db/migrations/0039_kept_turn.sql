-- 0039_kept_turn.sql — a camp can join while an agent writes its turn. That turn stays the one of who writes it,
-- even if the order of the camps, now that there is one more, would give it to another.
ALTER TABLE llm_exchange ADD COLUMN kept_turn int,  -- its number
  ADD COLUMN kept_by text;  -- a camp, or none for the moderator
