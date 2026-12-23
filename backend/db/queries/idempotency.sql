-- name: ReserveIdempotencyKey :execrows
INSERT INTO idempotency_key (user_id, key, method, path, request_hash)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT DO NOTHING;

-- name: GetIdempotencyKey :one
SELECT * FROM idempotency_key WHERE user_id = $1 AND key = $2;

-- name: SaveIdempotencyResponse :exec
UPDATE idempotency_key SET status_code = $3, response_body = $4
WHERE user_id = $1 AND key = $2;

-- name: ReleaseIdempotencyKey :exec
DELETE FROM idempotency_key WHERE user_id = $1 AND key = $2 AND status_code IS NULL;
