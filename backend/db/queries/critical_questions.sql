-- name: CreateCriticalQuestion :one
INSERT INTO critical_question (id, inference_id, scheme, catalog_id, prompt)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: GetCriticalQuestion :one
SELECT * FROM critical_question WHERE id = $1;

-- name: AnswerCriticalQuestion :one
UPDATE critical_question
SET status = $2, answer_statement_id = $3, answered_by = $4,
    answer_assessment = 'UNASSESSED', updated_at = now()
WHERE id = $1
RETURNING *;

-- name: ReopenQuestionsAnsweredBy :exec
-- The claim that answered these questions was withdrawn. Who gave it stays known.
UPDATE critical_question
SET status = 'OPEN', withdrawn_answer_id = answer_statement_id, answer_statement_id = NULL, answer_assessment = 'UNASSESSED'
WHERE answer_statement_id IN (SELECT s.id FROM statement s WHERE s.canonical_id = $1);

-- name: ListQuestionsAnsweredBefore :many
-- The questions that a claim answered before it was withdrawn, and that nothing answers since.
SELECT * FROM critical_question
WHERE status = 'OPEN' AND answer_statement_id IS NULL
  AND withdrawn_answer_id IN (SELECT s.id FROM statement s WHERE s.canonical_id = $1);

-- name: AnswerQuestionAgain :exec
UPDATE critical_question SET answer_statement_id = withdrawn_answer_id, withdrawn_answer_id = NULL, answer_assessment = $2, status = $3
WHERE id = $1;

-- name: LinkCriticalQuestionTask :execrows
-- A question has one research, which is taken up again rather than made twice.
UPDATE critical_question SET task_id = $2, updated_at = now() WHERE id = $1 AND task_id IS NULL;

-- name: ListDebateCriticalQuestions :many
-- An argument that was withdrawn raises no question. Those of an argument have the same date.
SELECT cq.* FROM critical_question cq
JOIN inference i ON i.id = cq.inference_id
WHERE i.debate_id = $1 AND NOT argument_withdrawn(i.id)
ORDER BY cq.created_at, cq.id;

-- name: ListCriticalQuestions :many
-- These, whatever became of their arguments since.
SELECT * FROM critical_question WHERE id = ANY(sqlc.arg('ids')::uuid[]);

-- name: UpsertAssessment :one
INSERT INTO cq_assessment (id, critical_question_id, answer_statement_id, assessor_id, verdict, note)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (critical_question_id, answer_statement_id, assessor_id)
DO UPDATE SET verdict = EXCLUDED.verdict, note = EXCLUDED.note, updated_at = now()
RETURNING *;

-- name: ListAnswerVerdicts :many
SELECT verdict FROM cq_assessment
WHERE critical_question_id = $1 AND answer_statement_id = $2;

-- name: SetCriticalQuestionAssessment :one
UPDATE critical_question SET answer_assessment = $2, status = $3, updated_at = now()
WHERE id = $1
RETURNING *;

-- name: ListDebateAssessmentCounts :many
-- Verdict counts for the *current* answer of each question in the debate.
SELECT a.critical_question_id, a.verdict, count(*)::int AS n
FROM cq_assessment a
JOIN critical_question cq ON cq.id = a.critical_question_id AND cq.answer_statement_id = a.answer_statement_id
JOIN inference i ON i.id = cq.inference_id
WHERE i.debate_id = $1
GROUP BY a.critical_question_id, a.verdict;

-- name: ListMyDebateVerdicts :many
SELECT a.critical_question_id, a.verdict
FROM cq_assessment a
JOIN critical_question cq ON cq.id = a.critical_question_id AND cq.answer_statement_id = a.answer_statement_id
JOIN inference i ON i.id = cq.inference_id
WHERE i.debate_id = $1 AND a.assessor_id = $2;
