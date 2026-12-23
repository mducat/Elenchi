-- Anomaly signals (§10.5) for platform moderators. Each query groups a pattern and gives
-- it a stable key; patterns a moderator dismissed are left out. Signals are prompts for
-- review, not findings.

-- name: SignalRepeatedText :many
-- The same text (case, spacing and punctuation ignored) posted by several accounts.
WITH posts AS (
  SELECT 'contribution'::text AS type, c.id, c.text, c.author_id AS user_id, c.debate_id, c.created_at
  FROM contribution c WHERE c.created_at >= sqlc.arg('since') AND c.redacted_at IS NULL AND length(c.text) >= 12
  UNION ALL
  SELECT 'statement', s.id, s.text, s.created_by, ds.debate_id, s.created_at
  FROM statement s JOIN debate_statement ds ON ds.statement_id = s.id
  WHERE s.created_at >= sqlc.arg('since') AND length(s.text) >= 12
), norm AS (
  SELECT p.*, trim(regexp_replace(regexp_replace(lower(p.text), '[^[:alnum:][:space:]]+', '', 'g'), '\s+', ' ', 'g')) AS n FROM posts p
)
SELECT ('REPEATED_TEXT:' || md5(n))::text AS key,
       array_agg(DISTINCT u.handle ORDER BY u.handle)::text[] AS accounts,
       array_agg(norm.type ORDER BY norm.created_at)::text[] AS types,
       array_agg(norm.id ORDER BY norm.created_at)::uuid[] AS ids,
       array_agg(norm.debate_id ORDER BY norm.created_at)::uuid[] AS debate_ids,
       min(norm.text)::text AS sample,
       count(*)::int AS n_items, min(norm.created_at)::timestamptz AS first_at, max(norm.created_at)::timestamptz AS last_at
FROM norm JOIN app_user u ON u.id = norm.user_id
GROUP BY n
HAVING count(DISTINCT norm.user_id) >= 2
   AND NOT EXISTS (SELECT 1 FROM integrity_signal_dismissal x WHERE x.key = 'REPEATED_TEXT:' || md5(n))
ORDER BY count(DISTINCT norm.user_id) DESC, max(norm.created_at) DESC
LIMIT 50;

-- name: SignalIdenticalAttacks :many
-- Three or more accounts objecting to the same target, the same way, within an hour.
WITH k AS (
  SELECT c.id, c.debate_id, c.created_by, c.created_at, c.kind::text AS kind,
         COALESCE(c.target_statement_id, ti.conclusion_id) AS target_id,
         'IDENTICAL_ATTACKS:' || md5(COALESCE(c.target_statement_id, c.target_inference_id)::text || c.kind::text
                                     || date_trunc('hour', c.created_at)::text) AS key
  FROM conflict c LEFT JOIN inference ti ON ti.id = c.target_inference_id
  WHERE c.created_at >= sqlc.arg('since')
)
SELECT k.key::text AS key,
       array_agg(DISTINCT u.handle ORDER BY u.handle)::text[] AS accounts,
       array_agg(k.id ORDER BY k.created_at)::uuid[] AS ids,
       min(k.debate_id::text)::uuid AS debate_id,
       min(k.target_id::text)::uuid AS target_id,
       min(t.text)::text AS target_text,
       count(*)::int AS n_items, min(k.created_at)::timestamptz AS first_at, max(k.created_at)::timestamptz AS last_at
FROM k JOIN statement t ON t.id = k.target_id JOIN app_user u ON u.id = k.created_by
WHERE NOT EXISTS (SELECT 1 FROM integrity_signal_dismissal x WHERE x.key = k.key)
GROUP BY k.key
HAVING count(DISTINCT k.created_by) >= 3
ORDER BY count(*) DESC
LIMIT 50;

-- name: SignalAccountsCreatedTogether :many
-- Three or more accounts created within the same ten minutes that then took part in
-- the same debate.
WITH acts AS (
  SELECT c.author_id AS user_id, c.debate_id FROM contribution c WHERE c.created_at >= sqlc.arg('since')
  UNION SELECT k.created_by, k.debate_id FROM conflict k WHERE k.created_at >= sqlc.arg('since')
  UNION SELECT i.created_by, i.debate_id FROM inference i WHERE i.created_at >= sqlc.arg('since')
), fresh AS (
  SELECT u.id, u.handle, u.created_at, to_timestamp(floor(extract(epoch FROM u.created_at) / 600) * 600) AS bucket
  FROM app_user u WHERE u.created_at >= sqlc.arg('since') AND u.deleted_at IS NULL
)
SELECT ('ACCOUNTS_CREATED_TOGETHER:' || md5(f.bucket::text || a.debate_id::text))::text AS key,
       array_agg(DISTINCT f.handle ORDER BY f.handle)::text[] AS accounts,
       array_agg(DISTINCT f.id)::uuid[] AS ids,
       a.debate_id::uuid AS debate_id,
       count(DISTINCT f.id)::int AS n_items, min(f.created_at)::timestamptz AS first_at, max(f.created_at)::timestamptz AS last_at
FROM fresh f JOIN acts a ON a.user_id = f.id
GROUP BY f.bucket, a.debate_id
HAVING count(DISTINCT f.id) >= 3
   AND NOT EXISTS (SELECT 1 FROM integrity_signal_dismissal x WHERE x.key = 'ACCOUNTS_CREATED_TOGETHER:' || md5(f.bucket::text || a.debate_id::text))
ORDER BY count(DISTINCT f.id) DESC
LIMIT 50;

-- name: SignalOneSourceManyCitations :many
-- One document (same address, or same title and publisher) cited on a claim through
-- several source records that are not marked as dependent: it would count as several
-- independent lines of evidence.
WITH cited AS (
  SELECT ss.statement_id, ss.source_id, ss.independence_group, ss.created_by, ss.created_at,
         COALESCE(NULLIF(regexp_replace(lower(src.uri), '^https?://(www\.)?|/+$|[?#].*$', '', 'g'), ''),
                  lower(src.title) || '|' || lower(COALESCE(src.publisher, ''))) AS doc
  FROM statement_source ss JOIN source src ON src.id = ss.source_id
  WHERE ss.created_at >= sqlc.arg('since') AND ss.role <> 'CONTEXT'
)
SELECT ('ONE_SOURCE_MANY_CITATIONS:' || md5(c.statement_id::text || c.doc))::text AS key,
       array_agg(DISTINCT u.handle ORDER BY u.handle)::text[] AS accounts,
       array_agg(DISTINCT c.source_id)::uuid[] AS ids,
       c.statement_id::uuid AS statement_id, min(s.text)::text AS statement_text, min(c.doc)::text AS doc,
       count(DISTINCT c.source_id)::int AS n_items, min(c.created_at)::timestamptz AS first_at, max(c.created_at)::timestamptz AS last_at
FROM cited c JOIN statement s ON s.id = c.statement_id LEFT JOIN app_user u ON u.id = c.created_by
GROUP BY c.statement_id, c.doc
HAVING count(DISTINCT c.source_id) >= 2
   AND (count(DISTINCT c.independence_group) >= 2 OR bool_or(c.independence_group IS NULL))
   AND NOT EXISTS (SELECT 1 FROM integrity_signal_dismissal x WHERE x.key = 'ONE_SOURCE_MANY_CITATIONS:' || md5(c.statement_id::text || c.doc))
ORDER BY count(DISTINCT c.source_id) DESC
LIMIT 50;

-- name: SignalReciprocalValidation :many
-- Two accounts who each validated at least two of the other's proposals.
WITH v AS (
  SELECT i.reviewed_by AS reviewer, i.created_by AS author, i.id, i.review_status::text AS st, i.created_at FROM inference i
  WHERE i.created_at >= sqlc.arg('since') AND i.reviewed_by IS NOT NULL AND i.reviewed_by <> i.created_by
  UNION ALL
  SELECT k.reviewed_by, k.created_by, k.id, k.review_status::text, k.created_at FROM conflict k
  WHERE k.created_at >= sqlc.arg('since') AND k.reviewed_by IS NOT NULL AND k.reviewed_by <> k.created_by
), pairs AS (
  SELECT LEAST(reviewer, author) AS a, GREATEST(reviewer, author) AS b,
         count(*) FILTER (WHERE reviewer < author) AS a_for_b, count(*) FILTER (WHERE reviewer > author) AS b_for_a,
         array_agg(id ORDER BY created_at) AS ids, min(created_at) AS first_at, max(created_at) AS last_at
  FROM v WHERE st = 'VALIDATED' GROUP BY 1, 2
)
SELECT ('RECIPROCAL_VALIDATION:' || md5(p.a::text || p.b::text))::text AS key,
       ARRAY[ua.handle, ub.handle]::text[] AS accounts, p.ids::uuid[] AS ids,
       (p.a_for_b + p.b_for_a)::int AS n_items, p.first_at::timestamptz AS first_at, p.last_at::timestamptz AS last_at
FROM pairs p JOIN app_user ua ON ua.id = p.a JOIN app_user ub ON ub.id = p.b
WHERE p.a_for_b >= 2 AND p.b_for_a >= 2
  AND NOT EXISTS (SELECT 1 FROM integrity_signal_dismissal x WHERE x.key = 'RECIPROCAL_VALIDATION:' || md5(p.a::text || p.b::text))
ORDER BY p.a_for_b + p.b_for_a DESC
LIMIT 50;

-- name: DismissSignal :exec
INSERT INTO integrity_signal_dismissal (key, kind, dismissed_by, reason) VALUES ($1, $2, $3, $4)
ON CONFLICT (key) DO NOTHING;
