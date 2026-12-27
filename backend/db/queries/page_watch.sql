-- name: WatchPage :exec
-- Keeps what is to be read again, under the id of what it is about. What is known of it already stays.
INSERT INTO page_watch (id, debate_id, kind, measure, url, spare_url, not_before) VALUES ($1, $2, $3, $4, $5, $6, $7) ON CONFLICT (id) DO NOTHING;

-- name: AskReading :execrows
-- None when one is on its way already, unless it was lost, when the page was read within the hour, or when its day has not come.
UPDATE page_watch w SET asked_at = clock_timestamp()
WHERE w.id = $1 AND (w.asked_at IS NULL OR w.asked_at < now() - interval '15 minutes') AND (w.not_before IS NULL OR w.not_before <= current_date)
  AND NOT EXISTS (SELECT 1 FROM page_reading r WHERE r.watch_id = w.id AND NOT r.by_person AND r.read_at > now() - interval '1 hour');

-- name: GetPageWatch :one
SELECT * FROM page_watch WHERE id = $1;

-- name: ListPageWatches :many
SELECT w.*, COALESCE(w.asked_at > now() - interval '15 minutes', false)::bool AS reading FROM page_watch w WHERE w.id = ANY(sqlc.arg('ids')::uuid[]);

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
