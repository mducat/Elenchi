-- name: EnqueueJob :one
INSERT INTO job (id, kind, payload, max_attempts, created_by, trace_id)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: ClaimJob :one
-- Atomically lease the next ready job; SKIP LOCKED lets workers scale horizontally.
UPDATE job SET status = 'RUNNING', attempts = attempts + 1, locked_by = $1,
               locked_at = now(), updated_at = now()
WHERE id = (
  SELECT id FROM job
  WHERE status IN ('QUEUED','FAILED') AND run_after <= now()
    AND kind = ANY(sqlc.arg('kinds')::text[])
  ORDER BY run_after
  FOR UPDATE SKIP LOCKED
  LIMIT 1
)
RETURNING *;

-- name: CompleteJob :exec
UPDATE job SET status = 'SUCCEEDED', result = $2, last_error = NULL, updated_at = now()
WHERE id = $1;

-- name: FailJob :exec
-- Retries with backoff until max_attempts, then dead-letters the job (status DEAD).
UPDATE job SET
  status = CASE WHEN attempts >= max_attempts THEN 'DEAD'::job_status ELSE 'FAILED'::job_status END,
  run_after = now() + make_interval(secs => sqlc.arg('backoff_seconds')::float8),
  last_error = $2, locked_by = NULL, updated_at = now()
WHERE id = $1;

-- name: RequeueStaleJobs :execrows
UPDATE job SET status = 'FAILED', locked_by = NULL, updated_at = now(),
               last_error = 'lease expired'
WHERE status = 'RUNNING' AND locked_at < now() - make_interval(secs => sqlc.arg('lease_seconds')::float8);

-- name: GetJob :one
SELECT * FROM job WHERE id = $1;

-- name: DeadLetterJob :exec
-- Non-retryable failure: move straight to the dead-letter state for inspection.
UPDATE job SET status = 'DEAD', last_error = $2, locked_by = NULL, updated_at = now()
WHERE id = $1;
