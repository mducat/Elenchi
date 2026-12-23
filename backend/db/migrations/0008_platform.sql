-- 0008 — groups and private debates (open question 8), live debate updates, and the
-- projection bookkeeping for the graph store.

-- ---------------------------------------------------------------------------
-- Groups: a classroom, a team, an association. A group owns debates, which are either
-- PUBLIC (anyone reads and takes part; the group moderates them) or PRIVATE (only
-- members see that the debate exists). Members join with the group's invite code.
-- ---------------------------------------------------------------------------
CREATE TYPE group_role AS ENUM ('OWNER', 'MODERATOR', 'MEMBER');

CREATE TABLE debate_group (
  id          uuid PRIMARY KEY,
  name        text NOT NULL CHECK (length(btrim(name)) BETWEEN 2 AND 120),
  description text NOT NULL DEFAULT '',
  invite_code text NOT NULL UNIQUE,   -- rotated by owners; knowing it is enough to join
  created_by  uuid NOT NULL REFERENCES app_user(id),
  created_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE group_member (
  group_id  uuid NOT NULL REFERENCES debate_group(id) ON DELETE CASCADE,
  user_id   uuid NOT NULL REFERENCES app_user(id),
  role      group_role NOT NULL DEFAULT 'MEMBER',
  joined_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (group_id, user_id)
);
CREATE INDEX group_member_user_idx ON group_member (user_id);

ALTER TABLE debate ADD COLUMN group_id uuid REFERENCES debate_group(id);
CREATE INDEX debate_group_idx ON debate (group_id) WHERE group_id IS NOT NULL;
-- A private debate always belongs to a group: someone has to be able to see it.
ALTER TABLE debate ADD CONSTRAINT debate_visibility_check
  CHECK (visibility IN ('PUBLIC', 'PRIVATE') AND (visibility = 'PUBLIC' OR group_id IS NOT NULL));

-- ---------------------------------------------------------------------------
-- Live updates. Every committed change that affects a debate is announced on the
-- `debate_changed` channel as {"debate": <id>, "what": <table>}; the API fans it out
-- to the browsers following that debate, the worker uses it to refresh the graph
-- projection. NOTIFY is transactional: nothing is announced for a rolled-back change.
-- ---------------------------------------------------------------------------
CREATE FUNCTION announce_debate_change(debate uuid, what text) RETURNS void LANGUAGE sql AS $$
  SELECT pg_notify('debate_changed', json_build_object('debate', debate, 'what', what)::text)
  WHERE debate IS NOT NULL;
$$;

-- Tables that carry debate_id directly.
CREATE FUNCTION debate_row_changed() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  PERFORM announce_debate_change(CASE WHEN TG_OP = 'DELETE' THEN OLD.debate_id ELSE NEW.debate_id END, TG_TABLE_NAME);
  RETURN NULL;
END $$;

CREATE TRIGGER contribution_live AFTER INSERT OR UPDATE ON contribution FOR EACH ROW EXECUTE FUNCTION debate_row_changed();
CREATE TRIGGER debate_statement_live AFTER INSERT OR DELETE ON debate_statement FOR EACH ROW EXECUTE FUNCTION debate_row_changed();
CREATE TRIGGER inference_live AFTER INSERT OR UPDATE ON inference FOR EACH ROW EXECUTE FUNCTION debate_row_changed();
CREATE TRIGGER conflict_live AFTER INSERT OR UPDATE ON conflict FOR EACH ROW EXECUTE FUNCTION debate_row_changed();
CREATE TRIGGER research_task_live AFTER INSERT OR UPDATE ON research_task FOR EACH ROW EXECUTE FUNCTION debate_row_changed();
CREATE TRIGGER evaluation_live AFTER INSERT OR UPDATE ON evaluation FOR EACH ROW EXECUTE FUNCTION debate_row_changed();

-- Statements belong to debates through debate_statement (and may be shared by several).
CREATE FUNCTION statement_debates(stmt uuid) RETURNS SETOF uuid LANGUAGE sql STABLE AS $$
  SELECT DISTINCT ds.debate_id
  FROM debate_statement ds
  JOIN statement s ON s.id = ds.statement_id
  WHERE COALESCE(s.canonical_id, s.id) = (SELECT COALESCE(x.canonical_id, x.id) FROM statement x WHERE x.id = stmt);
$$;

CREATE FUNCTION statement_row_changed() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  PERFORM announce_debate_change(d, TG_TABLE_NAME) FROM statement_debates(NEW.id) AS d;
  RETURN NULL;
END $$;
CREATE TRIGGER statement_live AFTER UPDATE ON statement FOR EACH ROW EXECUTE FUNCTION statement_row_changed();

CREATE FUNCTION statement_link_changed() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  PERFORM announce_debate_change(d, TG_TABLE_NAME) FROM statement_debates(NEW.statement_id) AS d;
  RETURN NULL;
END $$;
CREATE TRIGGER statement_source_live AFTER INSERT OR UPDATE ON statement_source FOR EACH ROW EXECUTE FUNCTION statement_link_changed();

CREATE FUNCTION critical_question_changed() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  PERFORM announce_debate_change((SELECT debate_id FROM inference WHERE id = NEW.inference_id), TG_TABLE_NAME);
  RETURN NULL;
END $$;
CREATE TRIGGER critical_question_live AFTER INSERT OR UPDATE ON critical_question FOR EACH ROW EXECUTE FUNCTION critical_question_changed();

CREATE FUNCTION moderation_hidden_changed() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE r moderation_hidden;
BEGIN
  IF TG_OP = 'DELETE' THEN r := OLD; ELSE r := NEW; END IF;
  IF r.target_type = 'contribution' THEN
    PERFORM announce_debate_change((SELECT debate_id FROM contribution WHERE id = r.target_id), TG_TABLE_NAME);
  ELSIF r.target_type = 'statement' THEN
    PERFORM announce_debate_change(d, TG_TABLE_NAME) FROM statement_debates(r.target_id) AS d;
  END IF;
  RETURN NULL;
END $$;
CREATE TRIGGER moderation_hidden_live AFTER INSERT OR DELETE ON moderation_hidden FOR EACH ROW EXECUTE FUNCTION moderation_hidden_changed();

-- ---------------------------------------------------------------------------
-- Graph projection bookkeeping: when each debate was last projected, and from which
-- snapshot, so the worker can tell a stale projection from a fresh one.
-- ---------------------------------------------------------------------------
CREATE TABLE graph_projection (
  debate_id     uuid PRIMARY KEY REFERENCES debate(id),
  content_hash  text NOT NULL,
  nodes         integer NOT NULL,
  edges         integer NOT NULL,
  duration_ms   integer NOT NULL,
  projected_at  timestamptz NOT NULL DEFAULT now()
);

-- ---------------------------------------------------------------------------
-- Tracing: the W3C trace id of the request that queued a job, so the worker's logs and
-- events can be joined with the API's (§12.9).
-- ---------------------------------------------------------------------------
ALTER TABLE job ADD COLUMN trace_id text;
CREATE INDEX job_finished_idx ON job (kind, updated_at) WHERE status IN ('SUCCEEDED', 'DEAD');
