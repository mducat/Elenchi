-- 0018_edited_posts.sql — editing or withdrawing one's post.

ALTER TABLE contribution
  ADD COLUMN edited_at    timestamptz,  -- since when it says what it says
  ADD COLUMN withdrawn_at timestamptz;  -- by its author, who can put it back

-- What a post said before its author edited it, and since when.
CREATE TABLE contribution_version (
  contribution_id uuid NOT NULL REFERENCES contribution(id),
  since           timestamptz NOT NULL,
  text            text NOT NULL,
  language        text NOT NULL,
  PRIMARY KEY (contribution_id, since)
);

-- The post that makes an argument or an objection, which leaves with it. Those made so far were
-- in the transaction that decided on what was read in their post: they have the same date.
ALTER TABLE inference ADD COLUMN contribution_id uuid REFERENCES contribution(id);
ALTER TABLE conflict ADD COLUMN contribution_id uuid REFERENCES contribution(id);
UPDATE inference i SET contribution_id = g.contribution_id FROM suggestion g
WHERE g.reviewed_at = i.created_at AND g.reviewed_by = i.created_by;
UPDATE conflict k SET contribution_id = g.contribution_id FROM suggestion g
WHERE g.reviewed_at = k.created_at AND g.reviewed_by = k.created_by;
CREATE INDEX inference_contribution_idx ON inference (contribution_id) WHERE contribution_id IS NOT NULL;
CREATE INDEX conflict_contribution_idx ON conflict (contribution_id) WHERE contribution_id IS NOT NULL;
CREATE INDEX occurrence_contribution_idx ON occurrence (contribution_id);

-- Whether a claim is made elsewhere too or something rests on it: a post, an argument, an
-- objection, an answer, or a claim that is the same. An objection to the claim does not hold it.
-- Without a post, what its author did does not count; given one of theirs, only what it says.
CREATE FUNCTION claim_held(claim uuid, author uuid, post uuid) RETURNS boolean LANGUAGE sql STABLE AS $$
  WITH said AS (SELECT id FROM statement WHERE canonical_id = claim)
  SELECT EXISTS (SELECT 1 FROM occurrence o JOIN contribution c ON c.id = o.contribution_id
                 WHERE o.statement_id IN (SELECT id FROM said) AND c.redacted_at IS NULL AND c.withdrawn_at IS NULL
                   AND CASE WHEN post IS NULL THEN c.author_id <> author ELSE c.id <> post END)
      OR EXISTS (SELECT 1 FROM inference i
                 WHERE CASE WHEN post IS NULL THEN i.created_by IS DISTINCT FROM author ELSE i.contribution_id IS DISTINCT FROM post END
                   AND i.review_status NOT IN ('REJECTED', 'RETRACTED')
                   AND (i.conclusion_id IN (SELECT id FROM said)
                        OR EXISTS (SELECT 1 FROM inference_premise p WHERE p.inference_id = i.id AND p.statement_id IN (SELECT id FROM said))))
      OR EXISTS (SELECT 1 FROM conflict k
                 WHERE CASE WHEN post IS NULL THEN k.created_by IS DISTINCT FROM author ELSE k.contribution_id IS DISTINCT FROM post END
                   AND k.review_status NOT IN ('REJECTED', 'RETRACTED') AND k.source_statement_id IN (SELECT id FROM said))
      OR EXISTS (SELECT 1 FROM critical_question q
                 WHERE q.answered_by IS DISTINCT FROM author AND q.answer_statement_id IN (SELECT id FROM said))
      OR EXISTS (SELECT 1 FROM debate_answer a
                 WHERE a.statement_id = claim AND (post IS NOT NULL OR a.created_by IS DISTINCT FROM author))
      OR EXISTS (SELECT 1 FROM statement_relation r JOIN statement s ON s.id IN (r.from_id, r.to_id)
                 JOIN statement root ON root.id = s.canonical_id
                 WHERE r.kind = 'DUPLICATE_OF' AND r.review_status = 'VALIDATED'
                   AND (r.from_id IN (SELECT id FROM said) OR r.to_id IN (SELECT id FROM said))
                   AND root.created_by IS DISTINCT FROM author AND NOT claim_withdrawn(s.id))
$$;
