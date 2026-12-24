-- 0017_corrections.sql — taking back what one said, and looking again at what was refused.

-- Every decision on an argument or an objection, in order. The last one is what its
-- review_status says, unless its author answered it: the proposal then awaits another one.
CREATE TABLE review (
  id           uuid PRIMARY KEY,
  debate_id    uuid NOT NULL REFERENCES debate(id),
  inference_id uuid REFERENCES inference(id),
  conflict_id  uuid REFERENCES conflict(id),
  reviewer_id  uuid NOT NULL REFERENCES app_user(id),
  decision     review_status NOT NULL CHECK (decision IN ('VALIDATED', 'REJECTED')),
  reason       text,        -- of a refusal; those made before this migration gave none
  created_at   timestamptz NOT NULL DEFAULT now(),
  reply        text,        -- what the author says against a refusal, asking for another opinion
  outdated_at  timestamptz, -- a claim it is about was reworded since: it still counts, but is to be checked
  CHECK ((inference_id IS NULL) <> (conflict_id IS NULL))
);
CREATE INDEX review_debate_idx ON review (debate_id);
CREATE INDEX review_inference_idx ON review (inference_id) WHERE inference_id IS NOT NULL;
CREATE INDEX review_conflict_idx ON review (conflict_id) WHERE conflict_id IS NOT NULL;
CREATE INDEX review_reviewer_idx ON review (reviewer_id);

INSERT INTO review (id, debate_id, inference_id, reviewer_id, decision, created_at)
SELECT gen_random_uuid(), debate_id, id, reviewed_by, review_status, created_at FROM inference
WHERE review_status IN ('VALIDATED', 'REJECTED') AND reviewed_by IS NOT NULL;
INSERT INTO review (id, debate_id, conflict_id, reviewer_id, decision, created_at)
SELECT gen_random_uuid(), debate_id, id, reviewed_by, review_status, COALESCE(reviewed_at, created_at) FROM conflict
WHERE review_status IN ('VALIDATED', 'REJECTED') AND reviewed_by IS NOT NULL;

-- Withdrawn by their author, who can put them back. An objection that moderation retracted has
-- the same review_status and no date here.
ALTER TABLE inference ADD COLUMN withdrawn_at timestamptz;
ALTER TABLE conflict ADD COLUMN withdrawn_at timestamptz;

-- A claim is withdrawn by a version of it whose status is RETRACTED. The arguments and the
-- objections it has a part in keep their review, and say nothing as long as it is.
CREATE FUNCTION claim_withdrawn(stmt uuid) RETURNS boolean LANGUAGE sql STABLE AS $$
  SELECT EXISTS (
    SELECT 1 FROM statement s JOIN statement h ON h.canonical_id = s.canonical_id
    WHERE s.id = stmt AND h.status = 'RETRACTED' AND NOT EXISTS (SELECT 1 FROM statement n WHERE n.supersedes = h.id))
$$;
CREATE FUNCTION argument_withdrawn(inf uuid) RETURNS boolean LANGUAGE sql STABLE AS $$
  SELECT EXISTS (
    SELECT 1 FROM inference i
    WHERE i.id = inf AND (i.review_status = 'RETRACTED' OR claim_withdrawn(i.conclusion_id)
      OR EXISTS (SELECT 1 FROM inference_premise p WHERE p.inference_id = i.id AND claim_withdrawn(p.statement_id))))
$$;

-- The question that a withdrawn claim answered is open again. The claim, once back, answers it if
-- nothing else did meanwhile.
ALTER TABLE critical_question ADD COLUMN withdrawn_answer_id uuid REFERENCES statement(id);

-- The reason of an objection is what a person wrote. For those read in a post, the analysis put
-- the word that told it, which its suggestion keeps.
UPDATE conflict k SET rationale = NULL
WHERE rationale LIKE '« % »'
  AND EXISTS (SELECT 1 FROM suggestion g WHERE g.kind = 'RELATION' AND g.result_id = k.id AND g.payload->>'rationale' = k.rationale);
