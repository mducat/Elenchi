-- 0001_core.sql — transactional source of truth (ADR-001).
-- Plain PostgreSQL only: pgvector and Apache AGE live in later, optional migrations
-- so that the core keeps working (degraded) when those extensions are unavailable.

CREATE EXTENSION IF NOT EXISTS pg_trgm;   -- lexical duplicate-candidate fallback

-- ---------------------------------------------------------------------------
-- Enums (architecture §4.7)
-- ---------------------------------------------------------------------------
CREATE TYPE statement_kind    AS ENUM ('FACT','NORM','DEF','QUAL','MODAL');
CREATE TYPE granularity_layer AS ENUM ('SURFACE','CANONICAL','FORMAL');
CREATE TYPE conflict_kind     AS ENUM ('REBUT','UNDERCUT','UNDERMINE');
CREATE TYPE review_status     AS ENUM ('PROPOSED','VALIDATED','REJECTED','RETRACTED');
CREATE TYPE qc_status         AS ENUM ('OPEN','ANSWERED','CONCEDED');
CREATE TYPE question_kind     AS ENUM ('INQUIRY','DELIBERATION');
CREATE TYPE editorial_status  AS ENUM ('UNVERIFIED','SUPPORTED','CONTESTED','RETRACTED','OUTDATED','NOT_COMPARABLE');
CREATE TYPE user_role         AS ENUM ('PARTICIPANT','REVIEWER','MODERATOR','ADMIN');
CREATE TYPE job_status        AS ENUM ('QUEUED','RUNNING','SUCCEEDED','FAILED','DEAD');
CREATE TYPE suggestion_kind   AS ENUM ('SPAN','INFERENCE','CRITICAL_QUESTION','RELATION','DUPLICATE');
CREATE TYPE suggestion_status AS ENUM ('PENDING','ACCEPTED','EDITED','REJECTED','DEFERRED');
CREATE TYPE statement_rel_kind AS ENUM ('DUPLICATE_OF','REFINES');
CREATE TYPE task_status       AS ENUM ('OPEN','IN_PROGRESS','DONE','ABANDONED');
CREATE TYPE report_status     AS ENUM ('OPEN','TRIAGED','ACTIONED','DISMISSED','APPEALED');

-- ---------------------------------------------------------------------------
-- Users (minimal identity, §4.1 "User and reputation", §12.8)
-- ---------------------------------------------------------------------------
CREATE TABLE app_user (
  id                uuid PRIMARY KEY,
  handle            text NOT NULL UNIQUE,            -- public pseudonym
  oidc_subject      text UNIQUE,                     -- security identity, kept separate
  role              user_role NOT NULL DEFAULT 'PARTICIPANT',
  moderation_status text NOT NULL DEFAULT 'ACTIVE',
  settings          jsonb NOT NULL DEFAULT '{}'::jsonb, -- privacy + extraction consent defaults
  created_at        timestamptz NOT NULL DEFAULT now(),
  deleted_at        timestamptz
);

-- Reputation is per domain and task, never a global social score (§4.1).
CREATE TABLE reputation (
  user_id    uuid NOT NULL REFERENCES app_user(id),
  domain     text NOT NULL,
  task       text NOT NULL,          -- sources | causality | definitions | ...
  measure    jsonb NOT NULL DEFAULT '{}'::jsonb,
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (user_id, domain, task)
);

-- ---------------------------------------------------------------------------
-- Debates / questions (§4.1 "Question")
-- ---------------------------------------------------------------------------
CREATE TABLE debate (
  id          uuid PRIMARY KEY,
  title       text NOT NULL,
  question    text NOT NULL,
  kind        question_kind NOT NULL,
  language    text NOT NULL DEFAULT 'en',
  visibility  text NOT NULL DEFAULT 'PUBLIC',
  created_by  uuid NOT NULL REFERENCES app_user(id),
  created_at  timestamptz NOT NULL DEFAULT now()
);

-- Contribution = raw surface text, kept verbatim (F-01, P1).
CREATE TABLE contribution (
  id                 uuid PRIMARY KEY,
  debate_id          uuid NOT NULL REFERENCES debate(id),
  author_id          uuid NOT NULL REFERENCES app_user(id),
  text               text NOT NULL,
  language           text NOT NULL,
  visibility         text NOT NULL DEFAULT 'PUBLIC',
  extraction_consent boolean NOT NULL DEFAULT false,
  extraction_job_id  uuid,
  created_at         timestamptz NOT NULL DEFAULT now(),
  redacted_at        timestamptz          -- erasure keeps the row, drops the text (§12.8)
);
CREATE INDEX contribution_debate_idx ON contribution (debate_id, created_at DESC);

-- ---------------------------------------------------------------------------
-- Statements (§4.1, §4.7). Rows are immutable versions; a revision inserts a new
-- row with supersedes = previous version and the same canonical root (ADR-003).
-- ---------------------------------------------------------------------------
CREATE TABLE statement (
  id            uuid PRIMARY KEY,
  canonical_id  uuid REFERENCES statement(id),   -- root of the version chain
  text          text NOT NULL,
  kind          statement_kind NOT NULL,
  language      text NOT NULL,
  granularity   granularity_layer NOT NULL,
  scope         jsonb NOT NULL DEFAULT '{}'::jsonb,
  valid_time    tstzrange,
  structured    jsonb NOT NULL DEFAULT '{}'::jsonb,
  status        editorial_status NOT NULL DEFAULT 'UNVERIFIED',
  version       integer NOT NULL DEFAULT 1,
  revision_reason text,
  created_by    uuid REFERENCES app_user(id),
  created_at    timestamptz NOT NULL DEFAULT now(),
  supersedes    uuid UNIQUE REFERENCES statement(id)  -- a version is superseded at most once
);
CREATE INDEX statement_canonical_idx ON statement (canonical_id);
CREATE INDEX statement_text_trgm_idx ON statement USING gin (text gin_trgm_ops);

CREATE TABLE debate_statement (
  debate_id    uuid NOT NULL REFERENCES debate(id),
  statement_id uuid NOT NULL REFERENCES statement(id),
  added_at     timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (debate_id, statement_id)
);

-- OCCURS_AS: a span of a contribution expresses a statement (§2.4, §4.2).
CREATE TABLE occurrence (
  id              uuid PRIMARY KEY,
  contribution_id uuid NOT NULL REFERENCES contribution(id),
  statement_id    uuid NOT NULL REFERENCES statement(id),
  span_start      integer NOT NULL CHECK (span_start >= 0),  -- Unicode code-point offsets
  span_end        integer NOT NULL CHECK (span_end > span_start),
  quote           text NOT NULL,
  created_by      uuid REFERENCES app_user(id),
  created_at      timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX occurrence_statement_idx ON occurrence (statement_id);

-- DUPLICATE_OF / REFINES — reversible, traceable decisions (P2, §6.4).
CREATE TABLE statement_relation (
  id           uuid PRIMARY KEY,
  kind         statement_rel_kind NOT NULL,
  from_id      uuid NOT NULL REFERENCES statement(id),
  to_id        uuid NOT NULL REFERENCES statement(id),
  review_status review_status NOT NULL DEFAULT 'PROPOSED',
  evidence     jsonb NOT NULL DEFAULT '{}'::jsonb,   -- similarity, NLI label, thresholds, versions
  created_by   uuid REFERENCES app_user(id),
  decided_by   uuid REFERENCES app_user(id),
  created_at   timestamptz NOT NULL DEFAULT now(),
  decided_at   timestamptz,
  CHECK (from_id <> to_id)
);

-- ---------------------------------------------------------------------------
-- Sources and provenance (§4.1 "Source", §9)
-- ---------------------------------------------------------------------------
CREATE TABLE source (
  id                uuid PRIMARY KEY,
  source_type       text NOT NULL,
  hierarchy_level   smallint CHECK (hierarchy_level BETWEEN 1 AND 5),
  title             text NOT NULL,
  publisher         text,
  uri               text,
  published_at      timestamptz,
  retrieved_at      timestamptz,
  citation          jsonb NOT NULL DEFAULT '{}'::jsonb,
  correction_status text NOT NULL DEFAULT 'UNKNOWN',
  created_by        uuid REFERENCES app_user(id),
  created_at        timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE statement_source (
  statement_id       uuid NOT NULL REFERENCES statement(id),
  source_id          uuid NOT NULL REFERENCES source(id),
  role               text NOT NULL,
  locator            jsonb NOT NULL DEFAULT '{}'::jsonb,   -- page, paragraph, table, dataset id
  independence_group text,
  created_by         uuid REFERENCES app_user(id),
  created_at         timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (statement_id, source_id, role)
);

-- DERIVED_FROM between sources (citation chain, §9.3).
CREATE TABLE source_derivation (
  source_id   uuid NOT NULL REFERENCES source(id),
  derived_from uuid NOT NULL REFERENCES source(id),
  note        text,
  PRIMARY KEY (source_id, derived_from),
  CHECK (source_id <> derived_from)
);

-- ---------------------------------------------------------------------------
-- Inferences, conflicts, critical questions (§4.1, §4.7)
-- ---------------------------------------------------------------------------
CREATE TABLE inference (
  id             uuid PRIMARY KEY,
  debate_id      uuid NOT NULL REFERENCES debate(id),
  scheme         text NOT NULL,
  scheme_version text NOT NULL,
  qualifier      jsonb NOT NULL DEFAULT '{}'::jsonb,
  warrant_id     uuid REFERENCES statement(id),
  conclusion_id  uuid NOT NULL REFERENCES statement(id),
  created_by     uuid REFERENCES app_user(id),
  assistant_trace jsonb,                 -- model id / prompt version when machine-suggested
  review_status  review_status NOT NULL DEFAULT 'PROPOSED',
  reviewed_by    uuid REFERENCES app_user(id),
  version        integer NOT NULL DEFAULT 1,
  created_at     timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX inference_debate_idx ON inference (debate_id);

CREATE TABLE inference_premise (
  inference_id uuid NOT NULL REFERENCES inference(id),
  statement_id uuid NOT NULL REFERENCES statement(id),
  premise_role text NOT NULL DEFAULT 'PREMISE',
  ordinal      integer NOT NULL DEFAULT 0,
  PRIMARY KEY (inference_id, statement_id, premise_role)
);

CREATE TABLE conflict (
  id                  uuid PRIMARY KEY,
  debate_id           uuid NOT NULL REFERENCES debate(id),
  kind                conflict_kind NOT NULL,
  source_inference_id uuid REFERENCES inference(id),
  source_statement_id uuid REFERENCES statement(id),
  target_statement_id uuid REFERENCES statement(id),
  target_inference_id uuid REFERENCES inference(id),
  review_status       review_status NOT NULL DEFAULT 'PROPOSED',
  rationale           text,
  critical_question_id uuid,
  created_by          uuid REFERENCES app_user(id),
  reviewed_by         uuid REFERENCES app_user(id),
  created_at          timestamptz NOT NULL DEFAULT now(),
  reviewed_at         timestamptz,
  CHECK (target_statement_id IS NOT NULL OR target_inference_id IS NOT NULL),
  CHECK (source_inference_id IS NOT NULL OR source_statement_id IS NOT NULL),
  -- an UNDERCUT targets an inference; REBUT / UNDERMINE target a statement (§2.3)
  CHECK ((kind = 'UNDERCUT') = (target_inference_id IS NOT NULL))
);
CREATE INDEX conflict_debate_idx ON conflict (debate_id);

CREATE TABLE research_task (
  id                uuid PRIMARY KEY,
  debate_id         uuid NOT NULL REFERENCES debate(id),
  title             text NOT NULL,
  description       text NOT NULL DEFAULT '',
  closure_criteria  text NOT NULL,
  status            task_status NOT NULL DEFAULT 'OPEN',
  owner_id          uuid REFERENCES app_user(id),
  due_at            timestamptz,
  created_by        uuid NOT NULL REFERENCES app_user(id),
  created_at        timestamptz NOT NULL DEFAULT now(),
  updated_at        timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE critical_question (
  id                  uuid PRIMARY KEY,
  inference_id        uuid REFERENCES inference(id),
  scheme              text NOT NULL,
  catalog_id          text,
  prompt              text NOT NULL,
  status              qc_status NOT NULL DEFAULT 'OPEN',
  answer_statement_id uuid REFERENCES statement(id),
  answered_by         uuid REFERENCES app_user(id),
  -- Assessment of the answer is distinct from "answered" (§4.1, App. E #4).
  answer_assessment   text NOT NULL DEFAULT 'UNASSESSED',
  task_id             uuid REFERENCES research_task(id),
  created_at          timestamptz NOT NULL DEFAULT now(),
  updated_at          timestamptz NOT NULL DEFAULT now(),
  CHECK (status <> 'ANSWERED' OR answer_statement_id IS NOT NULL)
);
ALTER TABLE conflict ADD CONSTRAINT conflict_cq_fk FOREIGN KEY (critical_question_id) REFERENCES critical_question(id);

-- ---------------------------------------------------------------------------
-- Values and value profiles (§4.1, §7.4, ADR-005)
-- ---------------------------------------------------------------------------
CREATE TABLE value (
  id          uuid PRIMARY KEY,
  name        text NOT NULL UNIQUE,
  domain      text NOT NULL DEFAULT 'general',
  definition  text NOT NULL,
  version     integer NOT NULL DEFAULT 1,
  created_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE inference_value (           -- HAS_VALUE
  inference_id uuid NOT NULL REFERENCES inference(id),
  value_id     uuid NOT NULL REFERENCES value(id),
  confirmed_by uuid REFERENCES app_user(id),
  PRIMARY KEY (inference_id, value_id)
);

CREATE TABLE value_profile (
  id          uuid PRIMARY KEY,
  name        text NOT NULL,
  context     jsonb NOT NULL DEFAULT '{}'::jsonb,
  priorities  jsonb NOT NULL,             -- ordered list of value ids, most preferred first
  owner_id    uuid REFERENCES app_user(id),
  is_public   boolean NOT NULL DEFAULT false,
  created_at  timestamptz NOT NULL DEFAULT now()
);

-- ---------------------------------------------------------------------------
-- Async jobs (ADR-002). PostgreSQL-backed queue using SKIP LOCKED.
-- ---------------------------------------------------------------------------
CREATE TABLE job (
  id           uuid PRIMARY KEY,
  kind         text NOT NULL,                 -- extraction | evaluation
  payload      jsonb NOT NULL,
  status       job_status NOT NULL DEFAULT 'QUEUED',
  attempts     integer NOT NULL DEFAULT 0,
  max_attempts integer NOT NULL DEFAULT 3,
  run_after    timestamptz NOT NULL DEFAULT now(),
  locked_by    text,
  locked_at    timestamptz,
  last_error   text,
  result       jsonb,
  created_by   uuid REFERENCES app_user(id),
  created_at   timestamptz NOT NULL DEFAULT now(),
  updated_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX job_ready_idx ON job (run_after) WHERE status IN ('QUEUED','FAILED');

-- LLM proposals: unpublished until human review (§6.1 steps 10–12, F-13).
CREATE TABLE suggestion (
  id               uuid PRIMARY KEY,
  contribution_id  uuid NOT NULL REFERENCES contribution(id),
  job_id           uuid NOT NULL REFERENCES job(id),
  kind             suggestion_kind NOT NULL,
  ref              text NOT NULL,             -- internal span/inference ref from the model output
  payload          jsonb NOT NULL,
  confidence       double precision CHECK (confidence BETWEEN 0 AND 1),
  provenance       jsonb NOT NULL,            -- model_id, prompt_version, schema_version, parameters
  status           suggestion_status NOT NULL DEFAULT 'PENDING',
  result_id        uuid,                      -- statement / inference / cq created on acceptance
  reviewed_by      uuid REFERENCES app_user(id),
  reviewed_at      timestamptz,
  review_note      text,
  created_at       timestamptz NOT NULL DEFAULT now(),
  UNIQUE (job_id, kind, ref)
);
CREATE INDEX suggestion_contribution_idx ON suggestion (contribution_id);

-- ---------------------------------------------------------------------------
-- Snapshots and evaluations (§7, §10.8). Snapshots are content-addressed and immutable.
-- ---------------------------------------------------------------------------
CREATE TABLE snapshot (
  id           uuid PRIMARY KEY,
  debate_id    uuid NOT NULL REFERENCES debate(id),
  content_hash text NOT NULL,
  content      jsonb NOT NULL,
  created_at   timestamptz NOT NULL DEFAULT now(),
  UNIQUE (debate_id, content_hash)
);

CREATE TABLE evaluation (
  id               uuid PRIMARY KEY,
  debate_id        uuid NOT NULL REFERENCES debate(id),
  snapshot_id      uuid REFERENCES snapshot(id),
  job_id           uuid REFERENCES job(id),
  semantics        text NOT NULL,
  value_profile_id uuid REFERENCES value_profile(id),
  parameters       jsonb NOT NULL DEFAULT '{}'::jsonb,
  engine_version   text NOT NULL,
  status           text NOT NULL DEFAULT 'PENDING',  -- PENDING | COMPLETE | PARTIAL | FAILED
  result           jsonb,
  requested_by     uuid REFERENCES app_user(id),
  created_at       timestamptz NOT NULL DEFAULT now(),
  completed_at     timestamptz
);

-- ---------------------------------------------------------------------------
-- Idempotency (§3.3, §10.1, App. E #7)
-- ---------------------------------------------------------------------------
CREATE TABLE idempotency_key (
  user_id       uuid NOT NULL REFERENCES app_user(id),
  key           text NOT NULL,
  method        text NOT NULL,
  path          text NOT NULL,
  request_hash  text NOT NULL,
  status_code   integer,
  response_body bytea,
  created_at    timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (user_id, key)
);

-- ---------------------------------------------------------------------------
-- Append-only domain events (App. B, §10.8). UPDATE/DELETE are rejected.
-- ---------------------------------------------------------------------------
CREATE TABLE domain_event (
  seq            bigserial PRIMARY KEY,
  id             uuid NOT NULL UNIQUE,
  type           text NOT NULL,
  aggregate_type text NOT NULL,
  aggregate_id   uuid NOT NULL,
  schema_version integer NOT NULL DEFAULT 1,
  actor_id       uuid,
  service        text NOT NULL,
  correlation_id text,
  payload        jsonb NOT NULL DEFAULT '{}'::jsonb,   -- minimal: ids and enums, no free text
  occurred_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX domain_event_aggregate_idx ON domain_event (aggregate_type, aggregate_id, seq);

CREATE FUNCTION domain_event_append_only() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  RAISE EXCEPTION 'domain_event is append-only';
END $$;
CREATE TRIGGER domain_event_no_update BEFORE UPDATE OR DELETE ON domain_event
  FOR EACH ROW EXECUTE FUNCTION domain_event_append_only();

-- ---------------------------------------------------------------------------
-- Moderation (F-11, §10)
-- ---------------------------------------------------------------------------
CREATE TABLE moderation_report (
  id           uuid PRIMARY KEY,
  reporter_id  uuid NOT NULL REFERENCES app_user(id),
  target_type  text NOT NULL,     -- contribution | statement | conflict | user
  target_id    uuid NOT NULL,
  reason       text NOT NULL,
  details      text,
  status       report_status NOT NULL DEFAULT 'OPEN',
  resolution   text,
  resolved_by  uuid REFERENCES app_user(id),
  created_at   timestamptz NOT NULL DEFAULT now(),
  resolved_at  timestamptz
);
