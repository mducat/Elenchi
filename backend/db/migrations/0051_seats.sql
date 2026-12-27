-- 0051_seats.sql — a person can hold a side of an exchange between agents: when its turn comes, no agent runs until
-- they have written, passed their turn or given the side back.
CREATE TABLE llm_seat (
  exchange_id uuid NOT NULL REFERENCES llm_exchange(id),
  debate_id   uuid NOT NULL REFERENCES debate(id),
  user_id     uuid NOT NULL REFERENCES app_user(id),
  side        text,  -- FOR, AGAINST or the name of a camp; none until they choose one of those that the moderator names
  created_at  timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (exchange_id, user_id),
  UNIQUE (exchange_id, side)
);
CREATE INDEX llm_seat_debate_idx ON llm_seat (debate_id);
CREATE TRIGGER llm_seat_live AFTER INSERT OR UPDATE OR DELETE ON llm_seat FOR EACH ROW EXECUTE FUNCTION debate_row_changed();

-- The person who wrote, or whose turn it was, instead of a model.
ALTER TABLE llm_turn ADD COLUMN author_id uuid REFERENCES app_user(id);
ALTER TABLE llm_proposal ADD COLUMN author_id uuid REFERENCES app_user(id);

-- WAITING: a person has to speak. Its agents left the connector, which can run something else meanwhile.
ALTER TABLE llm_exchange DROP CONSTRAINT llm_exchange_run_state_check,
  ADD CONSTRAINT llm_exchange_run_state_check CHECK (run_state IN ('ASKED', 'RUNNING', 'WAITING', 'HALTED'));

-- All that a person says in a turn is published at once: what follows keeps its order.
ALTER TABLE thesis_step ALTER COLUMN created_at SET DEFAULT clock_timestamp();
ALTER TABLE llm_turn ALTER COLUMN created_at SET DEFAULT clock_timestamp();

-- The person who answered a check for the side that they held.
ALTER TABLE fact_check_answer ADD COLUMN author_id uuid REFERENCES app_user(id);
