-- name: WatchPage :exec
-- Keeps what is to be read again, under the id of what it is about. What is known of it already stays.
INSERT INTO page_watch (id, debate_id, kind, measure, url, spare_url, not_before, due_on) VALUES ($1, $2, $3, $4, $5, $6, $7, $8) ON CONFLICT (id) DO NOTHING;

-- name: AskReading :execrows
-- None when one is on its way already, unless it was lost, when the page was read within the hour, or when its day has not come.
UPDATE page_watch w SET asked_at = clock_timestamp()
WHERE w.id = $1 AND (w.asked_at IS NULL OR w.asked_at < now() - interval '15 minutes') AND (w.not_before IS NULL OR w.not_before <= current_date)
  AND NOT EXISTS (SELECT 1 FROM page_reading r WHERE r.watch_id = w.id AND NOT r.by_person AND r.read_at > now() - interval '1 hour');

-- name: GetPageWatch :one
SELECT * FROM page_watch WHERE id = $1;

-- name: ListPageWatches :many
SELECT w.*, COALESCE(w.asked_at > now() - interval '15 minutes', false)::bool AS reading FROM page_watch w WHERE w.id = ANY(sqlc.arg('ids')::uuid[]);

-- name: SetSparePage :exec
UPDATE page_watch SET spare_url = $2 WHERE id = $1 AND url <> $2;

-- name: ReadingDone :exec
UPDATE page_watch SET asked_at = NULL WHERE id = $1;

-- name: AddPageReading :exec
INSERT INTO page_reading (id, watch_id, outcome, trouble, figures, missing, value, passage, finding, url, source_title, by_id, by_person)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13);

-- name: ListPageReadings :many
SELECT sqlc.embed(r), u.handle, u.deleted_at AS author_deleted_at
FROM page_reading r LEFT JOIN app_user u ON u.id = r.by_id
WHERE r.watch_id = ANY(sqlc.arg('ids')::uuid[]) ORDER BY r.read_at DESC, r.id;

-- name: FirstFigures :one
-- What a page gave the first time that it was read, at one address.
SELECT figures FROM page_reading WHERE watch_id = $1 AND NOT by_person AND outcome = 'SAME' ORDER BY read_at, id LIMIT 1;

-- name: ErasePageFindingsByUser :exec
UPDATE page_reading SET finding = NULL WHERE by_id = sqlc.arg(user_id)::uuid;

-- name: SetFactUse :exec
INSERT INTO fact_use (watch_id, debate_id, statement_id, used, by_id) VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (watch_id, debate_id, statement_id) DO UPDATE SET used = excluded.used, by_id = excluded.by_id, created_at = clock_timestamp();

-- name: ListFactUses :many
SELECT * FROM fact_use WHERE debate_id = $1 ORDER BY created_at, statement_id;

-- name: AddFactRuling :exec
INSERT INTO fact_ruling (id, watch_id, debate_id, holds, note, by_id) VALUES ($1, $2, $3, $4, $5, $6);

-- name: ListFactRulings :many
SELECT sqlc.embed(r), u.handle, u.deleted_at AS author_deleted_at
FROM fact_ruling r JOIN app_user u ON u.id = r.by_id WHERE r.debate_id = $1 ORDER BY r.created_at DESC, r.id;

-- name: EraseFactRulingNotesByUser :exec
UPDATE fact_ruling SET note = NULL WHERE by_id = $1;

-- name: PlanPages :exec
INSERT INTO page_plan (debate_id, by_id, next_at) VALUES ($1, $2, clock_timestamp())
ON CONFLICT (debate_id) DO UPDATE SET by_id = excluded.by_id;

-- name: UnplanPages :exec
DELETE FROM page_plan WHERE debate_id = $1;

-- name: UnplanPagesByUser :exec
DELETE FROM page_plan WHERE by_id = $1;

-- name: GetPagePlan :one
SELECT p.*, u.handle FROM page_plan p JOIN app_user u ON u.id = p.by_id WHERE p.debate_id = $1;

-- name: TakeDuePlans :many
-- Those whose month has passed, which are then set for the next one. Not those of a debate that became private.
UPDATE page_plan p SET next_at = clock_timestamp() + interval '1 month' FROM debate d
WHERE d.id = p.debate_id AND d.visibility = 'PUBLIC' AND d.archived_at IS NULL AND p.next_at <= clock_timestamp() RETURNING p.*;

-- name: TellDueFacts :many
-- The followed debates that have a fact whose day has come, each fact once.
WITH told AS (
  UPDATE page_watch w SET due_told = clock_timestamp() FROM page_plan p JOIN debate d ON d.id = p.debate_id AND d.archived_at IS NULL AND d.deleted_at IS NULL
  WHERE p.debate_id = w.debate_id AND w.due_on <= current_date AND w.due_told IS NULL RETURNING p.debate_id AS debate, p.by_id AS follower
) SELECT DISTINCT t.debate, t.follower FROM told t;

-- name: LastPageReading :one
-- What the server found the time before.
SELECT * FROM page_reading WHERE watch_id = $1 AND NOT by_person ORDER BY read_at DESC, id LIMIT 1;

-- name: ToldUnread :one
SELECT EXISTS (SELECT 1 FROM notification WHERE user_id = $1 AND debate_id = $2 AND type = $3 AND read_at IS NULL);

-- name: ListFactsToWatch :many
-- The facts found online for a debate, with what to look for in their page.
SELECT f.id, 'STARTING_FACT'::text AS kind, f.text::text AS measure, concat_ws(' ', f.text, f.caveat)::text AS words, f.source_url::text AS url, s.created_at::timestamptz AS since
FROM starting_fact f JOIN situation s ON s.debate_id = f.debate_id WHERE f.debate_id = sqlc.arg('debate')::uuid
UNION ALL
SELECT c.id, 'CHECK', c.finding, concat_ws(' ', c.finding, c.fact), c.source_url, c.created_at FROM fact_check c WHERE c.debate_id = sqlc.arg('debate')::uuid AND c.source_url IS NOT NULL;
