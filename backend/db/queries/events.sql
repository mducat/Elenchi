-- name: AppendEvent :exec
INSERT INTO domain_event (id, type, aggregate_type, aggregate_id, schema_version, actor_id,
                          service, correlation_id, payload)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9);

-- name: ListEventsForAggregate :many
SELECT * FROM domain_event WHERE aggregate_type = $1 AND aggregate_id = $2 ORDER BY seq;

-- name: ListEventsByActor :many
SELECT * FROM domain_event WHERE actor_id = $1 ORDER BY seq;
