-- name: ListDeducibleStatements :many
-- What deductions may rest on: current claims that nobody withdrew and moderation did not hide.
SELECT s.* FROM statement s
JOIN debate_statement ds ON ds.statement_id = s.id
WHERE ds.debate_id = $1
  AND s.kind IN ('FACT', 'NORM')
  AND s.status NOT IN ('RETRACTED', 'OUTDATED')
  AND NOT EXISTS (SELECT 1 FROM statement n WHERE n.supersedes = s.id)
  AND NOT EXISTS (SELECT 1 FROM moderation_hidden h WHERE h.target_type = 'statement' AND h.target_id = s.id)
ORDER BY s.created_at
LIMIT $2;

-- name: ListDecidedDeductions :many
-- Those accepted by anyone, and those this person rejected.
SELECT key FROM deduction_review
WHERE debate_id = sqlc.arg('debate_id') AND (accepted OR user_id = sqlc.narg('user_id'));

-- name: SaveDeductionReview :execrows
INSERT INTO deduction_review (debate_id, key, user_id, accepted, statement_id)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT DO NOTHING;
