-- 0026_repeats.sql — two claims already published that somebody says are the same.

-- Relations between claims were only made with a post, whose claims announce the change.
CREATE FUNCTION statement_relation_changed() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  PERFORM announce_debate_change(d, TG_TABLE_NAME) FROM statement_debates(NEW.from_id) AS d;
  RETURN NULL;
END $$;
CREATE TRIGGER statement_relation_live AFTER INSERT OR UPDATE ON statement_relation FOR EACH ROW EXECUTE FUNCTION statement_relation_changed();

CREATE INDEX statement_relation_from_idx ON statement_relation (from_id);
CREATE INDEX statement_relation_to_idx ON statement_relation (to_id);
