-- name: CreateReview :exec
INSERT INTO review (id, debate_id, inference_id, conflict_id, reviewer_id, decision, reason)
VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: ListReviews :many
-- The decisions on an argument or an objection, oldest first.
SELECT * FROM review WHERE inference_id = sqlc.arg('id')::uuid OR conflict_id = sqlc.arg('id')::uuid ORDER BY created_at;

-- name: ListDebateReviews :many
SELECT r.*, u.handle AS reviewer_handle FROM review r JOIN app_user u ON u.id = r.reviewer_id
WHERE r.debate_id = $1
ORDER BY r.created_at;

-- name: ContestReview :exec
-- The author of a refused proposal asks for another opinion.
UPDATE review SET reply = $2 WHERE id = $1;

-- name: OutdateReviewsOfClaim :exec
-- A claim says something else: the decisions on what it has a part in are to be checked. Those are
-- its arguments and its objections, and the objections to or from these arguments. Nobody checks
-- anything where only models write.
WITH said AS (
  SELECT id FROM statement WHERE canonical_id = sqlc.arg('canonical_id')
), arguments AS (
  SELECT i.id FROM inference i
  WHERE i.conclusion_id IN (SELECT id FROM said)
     OR EXISTS (SELECT 1 FROM inference_premise p WHERE p.inference_id = i.id AND p.statement_id IN (SELECT id FROM said))
), objections AS (
  SELECT k.id FROM conflict k
  WHERE k.source_statement_id IN (SELECT id FROM said) OR k.target_statement_id IN (SELECT id FROM said)
     OR k.source_inference_id IN (SELECT id FROM arguments) OR k.target_inference_id IN (SELECT id FROM arguments)
)
UPDATE review SET outdated_at = now()
WHERE outdated_at IS NULL AND (inference_id IN (SELECT id FROM arguments) OR conflict_id IN (SELECT id FROM objections))
  AND NOT EXISTS (SELECT 1 FROM debate d WHERE d.id = review.debate_id AND d.settings->>'participants' = 'MODELS');
