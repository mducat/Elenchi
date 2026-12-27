-- 0064_situation.sql — where things stand on the question of a debate of models, looked up online before its first turn
-- and given to every side: how big it is, what is done already, what was tried, what it costs. Once for a debate, whose
-- sub-questions and later exchanges read it too. Facts with their page, no opinion, and they can be contested.
CREATE TABLE situation (
  debate_id   uuid PRIMARY KEY REFERENCES debate(id),
  exchange_id uuid NOT NULL REFERENCES llm_exchange(id),  -- the one that looked it up
  missing     text[] NOT NULL DEFAULT '{}',  -- what was looked for and not found
  created_at  timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE TABLE starting_fact (
  id           uuid PRIMARY KEY,
  debate_id    uuid NOT NULL REFERENCES situation(debate_id),
  position     int NOT NULL,
  kind         text NOT NULL CHECK (kind IN ('SCALE', 'POLICY', 'TRIED', 'COST', 'DISPUTED', 'POSITION')),
  text         text NOT NULL,
  caveat       text,  -- what limits it
  source_url   text NOT NULL,
  source_title text NOT NULL,
  UNIQUE (debate_id, position)
);

-- Why one of them is wrong, by a side of the debate or of a sub-question, or by the person who runs the debate.
CREATE TABLE starting_fact_dispute (
  id         uuid PRIMARY KEY,
  fact_id    uuid NOT NULL REFERENCES starting_fact(id),
  debate_id  uuid NOT NULL REFERENCES debate(id),
  side       text,  -- FOR, AGAINST or the name of a camp
  user_id    uuid REFERENCES app_user(id),
  author_id  uuid REFERENCES app_user(id),  -- the person who held that side
  text       text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
  CHECK ((side IS NULL) <> (user_id IS NULL))
);
CREATE UNIQUE INDEX starting_fact_dispute_side_idx ON starting_fact_dispute (fact_id, side) WHERE side IS NOT NULL;
CREATE UNIQUE INDEX starting_fact_dispute_user_idx ON starting_fact_dispute (fact_id, user_id) WHERE user_id IS NOT NULL;
CREATE TRIGGER situation_live AFTER INSERT ON situation FOR EACH ROW EXECUTE FUNCTION debate_row_changed();
CREATE TRIGGER starting_fact_dispute_live AFTER INSERT OR UPDATE OR DELETE ON starting_fact_dispute FOR EACH ROW EXECUTE FUNCTION debate_row_changed();
