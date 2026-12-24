-- 0015_point_scheme.sql — the type of one premise.
-- An argument has one scheme, but its premises need not all be of that kind: practical
-- reasoning may rest on a consequence. A premise can say so. This is how it is read, not what
-- is computed: the critical questions stay those of the argument.

ALTER TABLE inference_premise ADD COLUMN scheme text;  -- null: the scheme of the argument

-- Announces the debate of NEW.inference_id, whichever table the row is in.
CREATE TRIGGER inference_premise_live AFTER UPDATE ON inference_premise FOR EACH ROW EXECUTE FUNCTION critical_question_changed();
