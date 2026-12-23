-- name: SuggestionStatusCounts :many
-- Extraction quality: how proposals fare in review (§6.1 step 13, §12.9).
SELECT kind::text AS kind, status::text AS status, count(*)::bigint AS n
FROM suggestion GROUP BY kind, status;

-- name: QueueStatusCounts :many
SELECT kind, status::text AS status, count(*)::bigint AS n,
       COALESCE(EXTRACT(EPOCH FROM now() - min(run_after) FILTER (WHERE status = 'QUEUED')), 0)::float8 AS oldest_queued_seconds
FROM job GROUP BY kind, status;

-- name: JobRunTimes24h :many
-- Run time of jobs finished in the last 24 hours (lease to completion).
SELECT kind, count(*)::bigint AS n,
       COALESCE(percentile_cont(0.5) WITHIN GROUP (ORDER BY EXTRACT(EPOCH FROM updated_at - locked_at)), 0)::float8 AS p50,
       COALESCE(percentile_cont(0.95) WITHIN GROUP (ORDER BY EXTRACT(EPOCH FROM updated_at - locked_at)), 0)::float8 AS p95
FROM job
WHERE status = 'SUCCEEDED' AND updated_at > now() - interval '24 hours' AND locked_at IS NOT NULL
GROUP BY kind;

-- name: ModelUsage :many
-- Tokens per model, from the usage the worker records in each extraction result.
SELECT COALESCE(result->>'model_id', '?')::text AS model_id, count(*)::bigint AS jobs,
       COALESCE(sum((result->>'input_tokens')::bigint), 0)::bigint AS input_tokens,
       COALESCE(sum((result->>'output_tokens')::bigint), 0)::bigint AS output_tokens
FROM job WHERE kind = 'extraction' AND status = 'SUCCEEDED' AND result IS NOT NULL
GROUP BY 1 ORDER BY 2 DESC;
