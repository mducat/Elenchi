-- Information-value feed (§12.5) and participant profiles (§4.1, §10.4). Every query is
-- limited to the debates the viewer can see; hidden texts are left out.

-- name: FeedSources :many
-- Sources added since a date that open a new line of evidence for a claim: the first
-- source of the claim, or one outside every independence group already on file.
SELECT ss.statement_id, ss.role, ss.created_at, src.title AS source_title, src.hierarchy_level,
       d.id AS debate_id, d.title AS debate_title, s.text, COALESCE(u.handle, '')::text AS actor_handle,
       (NOT EXISTS (SELECT 1 FROM statement_source o WHERE o.statement_id = ss.statement_id
                      AND o.role <> 'CONTEXT' AND o.created_at < ss.created_at
                      AND source_shown_in(o.group_id, d.id)))::bool AS first_source
FROM statement_source ss
JOIN source src ON src.id = ss.source_id
JOIN statement s ON s.id = ss.statement_id
JOIN LATERAL (SELECT d.* FROM debate_statement ds JOIN debate d ON d.id = ds.debate_id
              WHERE ds.statement_id = s.id AND source_shown_in(ss.group_id, d.id)
                AND d.archived_at IS NULL AND (d.visibility = 'PUBLIC' OR EXISTS (SELECT 1 FROM group_member m WHERE m.group_id = d.group_id AND m.user_id = sqlc.narg('viewer')))
                AND (sqlc.narg('language')::text IS NULL OR split_part(lower(d.language), '-', 1) = sqlc.narg('language'))
              ORDER BY ds.added_at LIMIT 1) d ON true
LEFT JOIN app_user u ON u.id = ss.created_by
WHERE ss.created_at >= sqlc.arg('since') AND ss.role <> 'CONTEXT' AND src.correction_status <> 'RETRACTED'
  AND NOT EXISTS (SELECT 1 FROM moderation_hidden h WHERE h.target_type = 'statement' AND h.target_id = s.id)
  AND NOT claim_withdrawn(s.id)
  AND (ss.independence_group IS NULL OR NOT EXISTS (
        SELECT 1 FROM statement_source o WHERE o.statement_id = ss.statement_id AND o.created_at < ss.created_at
          AND o.independence_group = ss.independence_group AND source_shown_in(o.group_id, d.id)))
ORDER BY ss.created_at DESC
LIMIT sqlc.arg('max_results');

-- name: FeedAnswers :many
-- Critical questions answered since a date; main_claim: the argument concludes a possible
-- answer of the debate or, when it lists none, a claim that nothing else rests on.
SELECT q.id, q.catalog_id, q.prompt, q.updated_at, q.answer_statement_id, a.text AS answer_text,
       i.conclusion_id, c.text, d.id AS debate_id, d.title AS debate_title, COALESCE(u.handle, '')::text AS actor_handle,
       (CASE WHEN EXISTS (SELECT 1 FROM debate_answer x WHERE x.debate_id = d.id)
             THEN EXISTS (SELECT 1 FROM debate_answer x WHERE x.debate_id = d.id AND x.statement_id = c.canonical_id)
             ELSE NOT EXISTS (SELECT 1 FROM inference_premise p JOIN inference j ON j.id = p.inference_id
                               WHERE p.statement_id = i.conclusion_id AND j.review_status NOT IN ('REJECTED', 'RETRACTED'))
        END)::bool AS main_claim
FROM critical_question q
JOIN inference i ON i.id = q.inference_id
JOIN debate d ON d.id = i.debate_id
JOIN statement c ON c.id = i.conclusion_id
LEFT JOIN statement a ON a.id = q.answer_statement_id
LEFT JOIN app_user u ON u.id = q.answered_by
WHERE q.status = 'ANSWERED' AND q.updated_at >= sqlc.arg('since')
  AND NOT argument_withdrawn(i.id)
  AND d.archived_at IS NULL AND (d.visibility = 'PUBLIC' OR EXISTS (SELECT 1 FROM group_member m WHERE m.group_id = d.group_id AND m.user_id = sqlc.narg('viewer')))
  AND (sqlc.narg('language')::text IS NULL OR split_part(lower(d.language), '-', 1) = sqlc.narg('language'))
  AND NOT EXISTS (SELECT 1 FROM moderation_hidden h WHERE h.target_type = 'statement' AND h.target_id IN (c.id, q.answer_statement_id))
ORDER BY q.updated_at DESC
LIMIT sqlc.arg('max_results');

-- name: FeedObjections :many
-- Objections validated since a date that hit something others rest on: an inference
-- (a link), or a claim used as a premise or concluded by an argument.
SELECT k.id, k.kind::text AS kind, COALESCE(k.reviewed_at, k.created_at)::timestamptz AS at,
       (k.target_inference_id IS NOT NULL)::bool AS on_link,
       COALESCE(k.target_statement_id, ti.conclusion_id)::uuid AS target_id, t.text,
       COALESCE(k.source_statement_id, si.conclusion_id)::uuid AS source_id, src.text AS source_text,
       (SELECT count(*) FROM inference_premise p JOIN inference j ON j.id = p.inference_id
         WHERE p.statement_id = COALESCE(k.target_statement_id, ti.conclusion_id) AND j.review_status = 'VALIDATED')::int AS premise_of,
       d.id AS debate_id, d.title AS debate_title, COALESCE(u.handle, '')::text AS actor_handle
FROM conflict k
JOIN debate d ON d.id = k.debate_id
LEFT JOIN inference ti ON ti.id = k.target_inference_id
LEFT JOIN inference si ON si.id = k.source_inference_id
JOIN statement t ON t.id = COALESCE(k.target_statement_id, ti.conclusion_id)
JOIN statement src ON src.id = COALESCE(k.source_statement_id, si.conclusion_id)
LEFT JOIN app_user u ON u.id = k.created_by
WHERE k.review_status = 'VALIDATED' AND COALESCE(k.reviewed_at, k.created_at) >= sqlc.arg('since')
  AND NOT claim_withdrawn(t.id) AND NOT claim_withdrawn(src.id)
  AND NOT argument_withdrawn(k.source_inference_id) AND NOT argument_withdrawn(k.target_inference_id)
  AND d.archived_at IS NULL AND (d.visibility = 'PUBLIC' OR EXISTS (SELECT 1 FROM group_member m WHERE m.group_id = d.group_id AND m.user_id = sqlc.narg('viewer')))
  AND (sqlc.narg('language')::text IS NULL OR split_part(lower(d.language), '-', 1) = sqlc.narg('language'))
  AND NOT EXISTS (SELECT 1 FROM moderation_hidden h WHERE h.target_type = 'statement' AND h.target_id IN (t.id, src.id))
  AND (k.target_inference_id IS NOT NULL
       OR EXISTS (SELECT 1 FROM inference_premise p JOIN inference j ON j.id = p.inference_id
                   WHERE p.statement_id = k.target_statement_id AND j.review_status = 'VALIDATED')
       OR EXISTS (SELECT 1 FROM inference j WHERE j.conclusion_id = k.target_statement_id AND j.review_status = 'VALIDATED'))
ORDER BY at DESC
LIMIT sqlc.arg('max_results');

-- name: FeedClarifications :many
-- Claims revised since a date (scope or wording clarified), and new definitions. Withdrawing a
-- claim or putting it back clarifies nothing.
SELECT s.id, s.text, s.kind::text AS kind, s.created_at, COALESCE(s.revision_reason, '')::text AS reason,
       (s.supersedes IS NOT NULL)::bool AS revised,
       d.id AS debate_id, d.title AS debate_title, COALESCE(u.handle, '')::text AS actor_handle
FROM statement s
JOIN LATERAL (SELECT d.* FROM debate_statement ds JOIN debate d ON d.id = ds.debate_id
              WHERE ds.statement_id = s.id
                AND d.archived_at IS NULL AND (d.visibility = 'PUBLIC' OR EXISTS (SELECT 1 FROM group_member m WHERE m.group_id = d.group_id AND m.user_id = sqlc.narg('viewer')))
                AND (sqlc.narg('language')::text IS NULL OR split_part(lower(d.language), '-', 1) = sqlc.narg('language'))
              ORDER BY ds.added_at LIMIT 1) d ON true
LEFT JOIN app_user u ON u.id = s.created_by
WHERE s.created_at >= sqlc.arg('since') AND (s.supersedes IS NOT NULL OR s.kind = 'DEF')
  AND s.status <> 'RETRACTED' AND NOT EXISTS (SELECT 1 FROM statement o WHERE o.id = s.supersedes AND o.status = 'RETRACTED')
  AND NOT EXISTS (SELECT 1 FROM statement n WHERE n.supersedes = s.id)
  AND NOT EXISTS (SELECT 1 FROM moderation_hidden h WHERE h.target_type = 'statement' AND h.target_id = s.id)
ORDER BY s.created_at DESC
LIMIT sqlc.arg('max_results');

-- name: ProfileContributions :many
-- A participant's contributions in debates the viewer can see, newest first.
SELECT c.id, c.text, c.created_at, d.id AS debate_id, d.title AS debate_title
FROM contribution c
JOIN debate d ON d.id = c.debate_id
WHERE c.author_id = sqlc.arg('author') AND c.redacted_at IS NULL AND c.withdrawn_at IS NULL
  AND (d.visibility = 'PUBLIC' OR EXISTS (SELECT 1 FROM group_member m WHERE m.group_id = d.group_id AND m.user_id = sqlc.narg('viewer')))
  AND NOT EXISTS (SELECT 1 FROM moderation_hidden h WHERE h.target_type = 'contribution' AND h.target_id = c.id)
ORDER BY c.created_at DESC
LIMIT sqlc.arg('max_results');

-- name: ProfileCounts :one
SELECT count(*)::int AS contributions, count(DISTINCT c.debate_id)::int AS debates
FROM contribution c
JOIN debate d ON d.id = c.debate_id
WHERE c.author_id = sqlc.arg('author') AND c.redacted_at IS NULL AND c.withdrawn_at IS NULL
  AND (d.visibility = 'PUBLIC' OR EXISTS (SELECT 1 FROM group_member m WHERE m.group_id = d.group_id AND m.user_id = sqlc.narg('viewer')));

-- name: ProfileReputation :many
-- How a participant's work was received, per task and domain. Only judgements by
-- someone else count as accepted or rejected; self-review stays pending.
WITH vis AS (
  SELECT d.id FROM debate d
  WHERE d.visibility = 'PUBLIC' OR EXISTS (SELECT 1 FROM group_member m WHERE m.group_id = d.group_id AND m.user_id = sqlc.narg('viewer'))
), items AS (
  SELECT 'ARGUMENTS' AS task, c.kind::text AS skind,
         (i.review_status = 'VALIDATED' AND i.reviewed_by IS DISTINCT FROM i.created_by) AS ok,
         (i.review_status = 'REJECTED' AND i.reviewed_by IS DISTINCT FROM i.created_by
          AND NOT EXISTS (SELECT 1 FROM review r WHERE r.inference_id = i.id AND r.decision = 'VALIDATED')) AS ko
  FROM inference i JOIN statement c ON c.id = i.conclusion_id
  WHERE i.created_by = sqlc.arg('author') AND i.debate_id IN (SELECT id FROM vis) AND i.review_status <> 'RETRACTED'
  UNION ALL
  SELECT 'OBJECTIONS', t.kind::text,
         (k.review_status = 'VALIDATED' AND k.reviewed_by IS DISTINCT FROM k.created_by),
         (k.review_status = 'REJECTED' AND k.reviewed_by IS DISTINCT FROM k.created_by -- not one that led to a correction
          AND NOT EXISTS (SELECT 1 FROM review r WHERE r.conflict_id = k.id AND r.decision = 'VALIDATED'))
  FROM conflict k LEFT JOIN inference ti ON ti.id = k.target_inference_id
  JOIN statement t ON t.id = COALESCE(k.target_statement_id, ti.conclusion_id)
  WHERE k.created_by = sqlc.arg('author') AND k.debate_id IN (SELECT id FROM vis) AND k.review_status <> 'RETRACTED'
  UNION ALL
  SELECT 'ANSWERS', c.kind::text,
         q.answer_assessment IN ('SETTLED', 'PARTLY_SETTLED'),
         q.answer_assessment IN ('NOT_SETTLED')
  FROM critical_question q JOIN inference i ON i.id = q.inference_id JOIN statement c ON c.id = i.conclusion_id
  WHERE q.answered_by = sqlc.arg('author') AND i.debate_id IN (SELECT id FROM vis)
  UNION ALL
  SELECT 'SOURCES', s.kind::text, src.correction_status <> 'RETRACTED', src.correction_status = 'RETRACTED'
  FROM statement_source ss JOIN statement s ON s.id = ss.statement_id JOIN source src ON src.id = ss.source_id
  WHERE ss.created_by = sqlc.arg('author')
    AND EXISTS (SELECT 1 FROM debate_statement ds WHERE ds.statement_id = s.id AND ds.debate_id IN (SELECT id FROM vis) AND source_shown_in(ss.group_id, ds.debate_id))
  UNION ALL
  SELECT 'REVIEWS', t.kind::text, true, false
  FROM review r
  LEFT JOIN conflict k ON k.id = r.conflict_id
  LEFT JOIN inference i ON i.id = COALESCE(r.inference_id, k.target_inference_id)
  JOIN statement t ON t.id = COALESCE(k.target_statement_id, i.conclusion_id)
  WHERE r.reviewer_id = sqlc.arg('author') AND r.debate_id IN (SELECT id FROM vis)
)
SELECT task::text AS task,
       (CASE skind WHEN 'FACT' THEN 'EMPIRICAL' WHEN 'NORM' THEN 'NORMATIVE' WHEN 'DEF' THEN 'CONCEPTUAL' ELSE 'OTHER' END)::text AS domain,
       count(*)::int AS proposed, count(*) FILTER (WHERE ok)::int AS accepted,
       count(*) FILTER (WHERE ko)::int AS rejected, count(*) FILTER (WHERE NOT ok AND NOT ko)::int AS pending
FROM items GROUP BY 1, 2 ORDER BY 1, 2;
