-- name: CreateExchange :one
INSERT INTO llm_exchange (id, debate_id, key_id, statement_id, max_turns, camps, opens_questions, digs) VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING *;

-- name: ListExchanges :many
-- Those of a debate, the latest first, with who answers for them.
SELECT sqlc.embed(x), k.model, u.id AS user_id, u.handle, u.deleted_at AS owner_deleted_at, c.name AS connector,
       COALESCE(c.revoked_at IS NULL AND c.last_seen_at > now() - interval '15 seconds', false)::bool AS connector_open
FROM llm_exchange x JOIN llm_key k ON k.id = x.key_id JOIN app_user u ON u.id = k.user_id LEFT JOIN llm_connector c ON c.id = x.connector_id
WHERE x.debate_id = $1
ORDER BY x.created_at DESC, x.id;

-- name: ListDebateTurns :many
SELECT * FROM llm_turn WHERE debate_id = $1 ORDER BY exchange_id, number;

-- name: ExchangeOfKey :one
SELECT * FROM llm_exchange WHERE key_id = $1;

-- name: SetExchangeAnswer :exec
UPDATE llm_exchange SET statement_id = $2 WHERE id = $1;

-- name: AddTurn :exec
INSERT INTO llm_turn (exchange_id, debate_id, number, role, written, note, defining, directions, granted, camp, granted_as, asks, author_id, not_opened) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14);

-- name: CountWrittenSinceTurn :one
-- What the agent whose turn it is has published, without the answer of a camp that joined meanwhile, nor what it takes for granted.
SELECT count(*) FROM llm_proposal p
WHERE p.key_id = $1 AND p.role = sqlc.arg('role')::text AND p.gap <> 'ASSUMPTION' AND p.created_at > COALESCE((SELECT max(t.created_at) FROM llm_turn t WHERE t.exchange_id = $2), '-infinity');

-- name: ListDebateSeats :many
-- The sides that people hold in the exchanges of a debate.
SELECT s.exchange_id, s.user_id, s.side, u.handle FROM llm_seat s JOIN app_user u ON u.id = s.user_id
WHERE s.debate_id = $1 ORDER BY s.exchange_id, s.created_at;

-- name: TakeSeat :exec
-- Or chooses a side, for somebody who waited for the camps to be named.
INSERT INTO llm_seat (exchange_id, debate_id, user_id, side) VALUES ($1, $2, $3, $4)
ON CONFLICT (exchange_id, user_id) DO UPDATE SET side = EXCLUDED.side;

-- name: LeaveSeat :exec
DELETE FROM llm_seat WHERE exchange_id = $1 AND user_id = $2;

-- name: LeaveSeatsByUser :many
-- Gives the debates of the exchanges that may have waited for them.
DELETE FROM llm_seat WHERE user_id = $1 RETURNING debate_id;

-- name: EraseTurnNotesByAuthor :exec
UPDATE llm_turn SET note = NULL WHERE author_id = sqlc.arg('author')::uuid;

-- name: EraseStanceReasonsByAuthor :exec
UPDATE llm_stance s SET reason = NULL, proposes = NULL FROM llm_issue i, llm_turn t
WHERE i.id = s.issue_id AND t.exchange_id = i.exchange_id AND t.camp = s.camp AND t.number = s.turn AND t.author_id = sqlc.arg('author')::uuid;

-- name: ListSidesOfClaims :many
-- Who wrote the claims of an exchange, by their first version, the first time that each was said.
SELECT DISTINCT ON (statement_id) statement_id, role, camp FROM llm_proposal
WHERE key_id = $1 AND statement_id IS NOT NULL AND role IS NOT NULL
ORDER BY statement_id, accepted_at, id;

-- name: CountWrittenByOthers :one
-- How many of some claims were published with a key by the others than a given role, or a given camp.
SELECT count(DISTINCT statement_id) FROM llm_proposal
WHERE key_id = $1 AND role <> 'MODERATOR' AND (role, camp) IS DISTINCT FROM (sqlc.arg(role)::text, sqlc.narg(camp)::text) AND statement_id = ANY(sqlc.arg(claims)::uuid[]);

-- name: EndExchange :execrows
UPDATE llm_exchange SET ended_at = now(), end_reason = $2 WHERE id = $1 AND ended_at IS NULL;

-- name: StopDebateExchanges :exec
-- With the one of the sub-question that it waits for, which runs with it.
UPDATE llm_exchange x SET ended_at = now(), end_reason = 'STOPPED' WHERE x.ended_at IS NULL AND (x.debate_id = $1
  OR x.id IN (SELECT q.exchange_id FROM sub_question q WHERE q.debate_id = $1)
    AND EXISTS (SELECT 1 FROM llm_exchange m WHERE m.debate_id = $1 AND m.ended_at IS NULL));

-- name: StopExchangesByUser :exec
UPDATE llm_exchange SET ended_at = now(), end_reason = 'STOPPED'
WHERE ended_at IS NULL AND key_id IN (SELECT k.id FROM llm_key k WHERE k.user_id = $1);

-- name: ListDebateCamps :many
SELECT * FROM llm_camp WHERE debate_id = $1 ORDER BY exchange_id, number;

-- name: AddCamp :exec
INSERT INTO llm_camp (exchange_id, debate_id, number, name, statement_id, text, why, after_turn, reopens, joined_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, CASE WHEN $5::uuid IS NULL THEN NULL ELSE now() END);

-- name: DropProposedCamp :exec
-- Once it joins, or is proposed in other words.
DELETE FROM llm_camp WHERE exchange_id = $1 AND joined_at IS NULL AND number = $2;

-- name: CloseExchange :exec
-- Each side has a last word, then the moderator sums up.
UPDATE llm_exchange SET closed_by = $2 WHERE id = $1;

-- name: ExtendExchange :exec
-- It goes on again if it was over, or closing. The turn in progress, if any, stays the one of who writes it.
-- Where it ran is forgotten if it was over: somebody has to run it again.
UPDATE llm_exchange SET max_turns = $2, kept_turn = $3, kept_by = $4, ended_at = NULL, end_reason = NULL, closed_by = NULL, updates_after = NULL,
  connector_id = CASE WHEN ended_at IS NULL THEN connector_id END, run_state = CASE WHEN ended_at IS NULL THEN run_state END
WHERE id = $1;

-- name: ListDebateIssues :many
SELECT * FROM llm_issue WHERE debate_id = $1 ORDER BY exchange_id, number;

-- name: AddIssue :exec
INSERT INTO llm_issue (id, exchange_id, debate_id, number, text, turn) VALUES ($1, $2, $3, $4, $5, $6);

-- name: ListDebateStances :many
SELECT s.* FROM llm_stance s JOIN llm_issue i ON i.id = s.issue_id WHERE i.debate_id = $1 ORDER BY s.turn, s.camp;

-- name: AddStance :exec
INSERT INTO llm_stance (issue_id, camp, turn, holds, reason, proposes) VALUES ($1, $2, $3, $4, $5, $6);

-- name: ListIssueClaims :many
SELECT c.issue_id, c.statement_id FROM llm_issue_claim c JOIN llm_issue i ON i.id = c.issue_id JOIN statement s ON s.id = c.statement_id
WHERE i.debate_id = $1 ORDER BY s.created_at, s.id;

-- name: AddIssueClaim :exec
INSERT INTO llm_issue_claim (issue_id, statement_id) VALUES ($1, $2) ON CONFLICT DO NOTHING;

-- name: RelateAnswers :exec
INSERT INTO answer_relation (debate_id, first_id, second_id, exclusive, reason, exchange_id)
VALUES (sqlc.arg('debate_id'), LEAST(sqlc.arg('one')::uuid, sqlc.arg('other')::uuid), GREATEST(sqlc.arg('one')::uuid, sqlc.arg('other')::uuid),
        sqlc.arg('exclusive'), sqlc.arg('reason'), sqlc.arg('exchange_id'))
ON CONFLICT (debate_id, first_id, second_id) DO UPDATE
SET exclusive = EXCLUDED.exclusive, reason = EXCLUDED.reason, exchange_id = EXCLUDED.exchange_id, created_at = EXCLUDED.created_at;

-- name: ListAnswerRelations :many
SELECT r.first_id, r.second_id, r.exclusive, r.reason, k.model FROM answer_relation r
JOIN llm_exchange x ON x.id = r.exchange_id JOIN llm_key k ON k.id = x.key_id
WHERE r.debate_id = $1 ORDER BY r.created_at, r.first_id, r.second_id;

-- name: DigIssue :exec
UPDATE llm_issue SET kind = $2, question = $3, word = $4, left_out = NULL WHERE id = $1;

-- name: LeaveIssueOut :exec
UPDATE llm_issue SET left_out = $2 WHERE id = $1 AND kind IS NULL;

-- name: SetIssueFinding :exec
UPDATE llm_issue SET verdict = $2, finding = $3, source_url = $4, source_title = $5 WHERE id = $1;

-- name: SetIssueOutcome :exec
UPDATE llm_issue SET outcome = $2, outcome_text = $3, missing = $4 WHERE id = $1;

-- name: ListDebateCruxes :many
SELECT * FROM llm_crux WHERE debate_id = $1 ORDER BY exchange_id, turn;

-- name: AddCrux :exec
INSERT INTO llm_crux (exchange_id, debate_id, camp, turn, shown, then_says) VALUES ($1, $2, $3, $4, $5, $6) ON CONFLICT DO NOTHING;

-- name: TieCrux :exec
UPDATE llm_crux SET issue_id = $3 WHERE exchange_id = $1 AND camp = $2;

-- name: WordAnswerInTurn :exec
UPDATE llm_turn SET answer_id = $3 WHERE exchange_id = $1 AND number = $2;

-- name: ListAdmissions :many
-- The objections to the answer of a side that this side granted, the oldest first: which version of the objection it was, whether
-- the answer was worded again since, by the side itself or otherwise, and what the side had replied to the objection.
SELECT c.id AS conflict_id, a.said::uuid AS said, a.created_at,
  EXISTS (SELECT 1 FROM llm_turn w WHERE w.exchange_id = a.exchange_id AND w.number >= a.number AND w.role = a.role
    AND w.camp IS NOT DISTINCT FROM a.camp AND w.answer_id IS NOT NULL)::bool AS met,
  EXISTS (SELECT 1 FROM statement v WHERE v.canonical_id = a.answer AND v.created_at > a.created_at)::bool AS outdated,
  ARRAY(SELECT r.id FROM conflict r JOIN statement s ON s.id = r.source_statement_id JOIN statement o ON o.id = r.target_statement_id
    WHERE r.debate_id = a.debate_id AND o.canonical_id = a.claim AND EXISTS (SELECT 1 FROM llm_proposal p
      WHERE p.key_id = a.key_id AND p.statement_id = s.canonical_id AND p.role = a.role AND p.camp IS NOT DISTINCT FROM a.camp))::uuid[] AS replies
FROM (
  SELECT t.exchange_id, t.debate_id, t.number, t.role, t.camp, t.created_at, x.key_id, g.claim, t.granted_as[g.n] AS said,
    CASE WHEN t.role = 'FOR' THEN x.statement_id ELSE m.statement_id END AS answer
  FROM llm_turn t JOIN llm_exchange x ON x.id = t.exchange_id
    LEFT JOIN llm_camp m ON m.exchange_id = t.exchange_id AND m.name = t.camp
    CROSS JOIN LATERAL unnest(t.granted) WITH ORDINALITY AS g(claim, n)
  WHERE t.debate_id = $1) a
JOIN conflict c ON c.debate_id = a.debate_id AND c.created_at <= a.created_at
JOIN statement f ON f.id = c.source_statement_id AND f.canonical_id = a.claim
JOIN statement o ON o.id = c.target_statement_id AND o.canonical_id = a.answer
ORDER BY a.created_at, c.id;

-- name: GrantedSince :one
-- Whether a side granted a claim since then, or something in a step of a thesis of its own, known by its first version.
SELECT (EXISTS (SELECT 1 FROM llm_turn t WHERE t.exchange_id = $1 AND t.role = sqlc.arg('role')::text AND t.camp IS NOT DISTINCT FROM sqlc.narg('camp')::text
    AND sqlc.arg('claim')::uuid = ANY(t.granted) AND t.created_at > sqlc.arg('since')::timestamptz)
  OR EXISTS (SELECT 1 FROM thesis_step s JOIN llm_exchange x ON x.id = $1 AND x.debate_id = s.debate_id
    JOIN llm_proposal p ON p.key_id = x.key_id AND p.statement_id = s.statement_id AND p.role = sqlc.arg('role')::text AND p.camp IS NOT DISTINCT FROM sqlc.narg('camp')::text
    WHERE s.statement_id = sqlc.arg('claim')::uuid AND s.granted IS NOT NULL AND s.created_at > sqlc.arg('since')::timestamptz))::bool;
