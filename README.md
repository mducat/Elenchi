# Elenchi

An argumentation social network: debates are mapped as a navigable, revisable graph of
**typed statements, evidence, inferences, critical questions and disagreements** — so
discussion can refocus on the substance of issues instead of volume and rhetoric.

The design is in [`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md), and a short guide to each
module is in [`docs/modules`](docs/modules/README.md). This repository is the
MVP-phase instantiation of it (roadmap §13.1), with parts of V1 (opt-in extraction,
grounded semantics) and V2 (value profiles, preferred semantics, subjective-logic trust
engine) already present as working modules.

```
elenchi/
├── api/openapi.yaml            REST contract (source of the generated Go server)
├── analysis/                   Go module: French sentences → comparable structures, by rules and dictionaries
├── backend/                    Go 1.24 module `elenchi`
│   ├── cmd/api                 HTTP API (chi + oapi-codegen strict server)
│   ├── cmd/worker              job runner: extraction + evaluation
│   ├── cmd/migrate             embedded SQL migrations
│   ├── cmd/graphbench          SQL vs Apache AGE traversal benchmark (docs/GRAPH_BENCHMARK.md)
│   ├── db/migrations           0001 core · 0002 pgvector · 0003 AGE · 0004 seed values · 0010 vocabulary
│   ├── db/queries              SQL for sqlc  →  internal/db (generated)
│   ├── schemas/                JSON Schemas (Draft 2020-12): §4.3–4.6 + extraction output contract
│   └── internal/
│       ├── argumentation       Dung grounded/preferred/stable, h-categorizer, VAF, pivots
│       ├── trust               Jøsang opinions, cumulative/averaging fusion, Brier score
│       ├── extraction          rule-based breakdown of a post, validation
│       ├── pipeline            extraction & evaluation job handlers
│       ├── queue               PostgreSQL job queue (SKIP LOCKED, backoff, dead-letter)
│       ├── httpapi             handlers, auth, idempotency, errors, SSE
│       ├── snapshot            immutable, content-addressed computation input
│       ├── store               pgx pool, transactions, snapshot loader, AGE projection
│       ├── domain              scheme catalog + critical questions, statement kinds
│       ├── events              append-only domain events (App. B)
│       └── integrity           write rate limiting
├── frontend/                   SvelteKit 2 + Svelte 5 + TypeScript + Cytoscape.js (SPA)
├── deploy/postgres             PostgreSQL 16 image with Apache AGE + pgvector
├── scripts/demo_swedish.py     end-to-end run of the architecture's running example
├── scripts/seed_complex_debate.py  a nested multi-party test debate (en/fr) with evaluations
├── scripts/seed_natural_debate.py  the same debate as raw posts through extraction + review, with a report
├── scripts/seed_heated_debate.py   capitalism vs. collective ownership, with incivility on both sides and its moderation
├── scripts/agents.py          agents debate in turn, for and against an answer or in several camps, through Claude Code (command given by the page of the debate; log in logs/agents)
├── scripts/pdf_text.py        the text of a PDF, for the agent that checks facts online (standard library only)
├── scripts/compare.py         what comes back in two debates between agents (run by agents.py when its key was made for that)
├── scripts/resolve.py         looks for a way out of a debate that agents had, once it is over (run by agents.py in the same way)
├── scripts/plain.py           the points of a debate said in plain words, for readers who look for where they stand (run by agents.py before the summary)
├── scripts/calculate.py       the calculation of a debate between camps, written by its agents (run by agents.py before a turn)
├── scripts/dig.py             what a debate between camps goes into: the few points that can move one of them (used by agents.py)
├── scripts/connector.py       stays open so that the site can start these agents with a button (also in the launcher, or downloaded from the site)
├── scripts/models.py          the models other than Claude Code that agents can speak with, and where their keys stay (used by agents.py)
├── .run/                       shared GoLand/WebStorm run configurations · go.work at the root
├── api/requests.http           JetBrains HTTP Client walkthrough of the API
├── docker-compose.yml · Makefile · .github/workflows/ci.yml
```

## Quick start

Prerequisites: Go 1.24+, Node 20+, Docker, Python 3 (for the demo script).

```bash
make setup        # go mod tidy (completes go.sum), npm install, creates .env
make db           # PostgreSQL 16 + AGE + pgvector on host port 5433
make migrate
make api          # terminal 1 — http://localhost:8080
make worker       # terminal 2
make web          # terminal 3 — http://localhost:5173
make demo         # optional: plays the Swedish carbon-tax journey through the API
python scripts/seed_complex_debate.py --lang fr   # optional: a large, nested test debate (en|fr)
python scripts/seed_natural_debate.py --lang fr   # optional: the same debate typed as raw posts, extracted by the worker
python scripts/seed_heated_debate.py --lang fr    # optional: a heated debate with incivility and moderation (acts as the first ELENCHI_ADMIN_HANDLES handle)
```

Or everything but the frontend in containers: `cp .env.example .env && docker compose up --build`.
On a Linux server, from the Windows launcher: see [`docs/SERVER.md`](docs/SERVER.md).

**GoLand / WebStorm:** open the repository root; shared run configurations in `.run/`
cover every step above (no `make` needed on Windows). See [`docs/JETBRAINS.md`](docs/JETBRAINS.md).
The Go binaries load `.env` from their working directory or any parent.

**Identity in development:** pick a handle in the header bar (e.g. `martin`, `dubois`,
`leroy`). The API trusts the `X-Elenchi-User` header when `ELENCHI_AUTH_MODE=dev`.
This mode must never be exposed publicly. For real sign-in set `ELENCHI_AUTH_MODE=oidc`
(Keycloak, Google, Microsoft…): see [`docs/AUTH.md`](docs/AUTH.md), which also explains how
to try it locally with the bundled Keycloak and test users.

**Extraction** is done by rules, offline: no language model and no external service. (Models outside the
application can propose claims through the API, with a key made on `/llm`: see its
[guide](backend/internal/httpapi/llm_guide.md).) In
French, the [analysis module](docs/modules/analysis.md) also recognises claims already made
in the debate in other words.

## What the demo shows

`scripts/demo_swedish.py` replays §1.5 end to end and prints three evaluations:

1. Martin posts the Swedish sentence; it is stored verbatim and the extractor proposes
   4 premises + 1 conclusion linked by a `causal_reasoning` inference ("this shows" is an
   inference marker, not a fact — §5.4).
2. Martin accepts the proposals; the scheme's four catalog critical questions attach.
3. Martin cannot validate his own inference (`403 self_review`); Dubois validates it as
   *well-formed* (not *true*).
4. Dubois's undercut without a rationale is refused (`422 rationale_required`, §10.2).
5. While the undercut is only `PROPOSED`, the computation ignores it (§4.8).
6. Once Leroy validates it, the grounded evaluation rejects only the causal conclusion;
   S1–S4 stay accepted, the disagreement is classified `INFERENTIAL`, and removing the
   undercut is reported as a pivot. Editorial status (`UNVERIFIED`) is shown beside the
   dialectical status throughout.

## Architecture → code map

| Architecture | Where |
|---|---|
| P1 typed statements, F-01/F-02 | `statement`, `occurrence` tables; `createStatement` in `httpapi/handlers_statements.go` |
| P2 dedup without erasing provenance, §6.4 | `FindSimilarStatements` (pg_trgm), `DUPLICATE` suggestions, `statement_relation`; accepting a duplicate links the new occurrence to the existing statement |
| P3 actionable gaps, F-06, F-10 | `critical_question`, `research_task`; catalog in `domain/schemes.go` |
| P5 structure over volume | no vote counts anywhere in computation; `trust.Combine` averages within independence groups |
| P6/P7 traceability, revision | statements are immutable versions (`supersedes`), append-only `domain_event` (trigger-enforced), content-addressed `snapshot` |
| P8 automation under human control, ADR-002/007 | `suggestion` table, `ReviewSuggestion`, peer validation of inferences/conflicts |
| §4.7 DDL | `db/migrations/0001_core.sql` (extended: debates, contributions, suggestions, jobs, events, idempotency, moderation) |
| §6.1 pipeline steps 1–12 | `extraction/provider.go` (preprocess, PII masking), `validate.go` (schema + deterministic checks), `pipeline/extract.go` |
| §6.3 output contract | `schemas/extraction-output.json`, `extraction/contract.go` |
| §7 engine, §7.6 pseudocode | `argumentation/evaluate.go` (`Build` = editorial→abstract mapping, `Evaluate`) |
| §8 no single score | `Result.Dimensions` + separate disagreements, dependencies, pivots (ADR-004) |
| §9 trust | `trust/opinion.go` (not yet wired to an endpoint) |
| §10.1 idempotency | `httpapi/idempotency.go` + `idempotency_key` table |
| §10.8 reproducibility | evaluations record snapshot id/hash, semantics, profile, engine version, budget |
| §12.2 endpoints | `api/openapi.yaml` (all listed endpoints + catalog, values, profiles, reports) |
| §12.7 security | object-level checks, 404 on foreign jobs (IDOR), restrictive CORS, security headers, body limits, request validation against the OpenAPI spec, URIs never fetched (SSRF) |
| App. E invariants | tested in `argumentation_test.go`, `extraction_test.go`, `trust/opinion_test.go`, DB constraints, and the demo |

## Implementation decisions not fixed by the architecture

- **Peer validation.** Inferences and conflicts are created `PROPOSED`; a *different*
  participant validates them ("well-formed and on target", not "true"). This is the MVP
  corroboration policy for ADR-007 / §10.2; reviewer roles exist for later tightening.
- **Version chains.** A revision inserts a new row (`supersedes` → previous,
  `canonical_id` → chain root). Snapshots resolve every reference to the current head,
  so revising a premise never silently detaches an inference.
- **Editorial → abstract mapping (MVP ASPIC+ subset).** Validated inferences are
  arguments; statements not concluded by a validated inference are defeasible premises.
  Attacks on a statement propagate to super-arguments only when it has a single
  derivation (otherwise skipped and noted in the explanation). VAF never lets value
  priorities override a value-neutral (empirical) attack (P4).
- **Catalog questions** are attached automatically when an inference is published; the
  extraction can only add *custom* questions, which go through review.
- **Extensions are optional.** pgvector and AGE migrations are skipped (with a notice)
  when the extensions are missing; lexical `pg_trgm` similarity is the fallback, and the
  AGE projection is a rebuildable copy, off by default (`ELENCHI_AGE_PROJECTION`).
- **Erasure** anonymizes the account and redacts contribution text while keeping
  canonical statements and identifier-only events (§12.8, open question 13.4 #5).

## Overview, answer assessment and sign-in

- **Concepts** (`/debates/{id}/concepts`, `handlers_concepts.go`): what a word means in a
  debate is a claim like any other, so it is accepted, contested and reworded the same way,
  and what it implies is an argument of the `definition` scheme. In which sense a claim takes
  the word is said by people (or follows from the one definition that implies it) and changes
  no calculation: it only shows where two sides talk about different things. While
  `settings.defining` is on, only what bears on a definition can be argued.
- **Possible answers** (`/debates/{id}/answers`, `internal/argumentation/answers.go`,
  migration 0014): a debate starts from the answers to its question, proposed from its words
  when it is opened ("Faut-il fermer le centre ou instaurer un péage ?" names two). Arguments
  and objections sit under each one, and the claims linked to none are listed so that anyone
  can link them. Whoever added an answer, whoever opened the debate, reviewers and the group's
  moderators can take it off the list; its claim and its arguments stay.
- **Replies** (`reply_to` on a post, `POST /contributions/{id}/breakdown`, migration 0016): "Reply"
  is on every post and claim, so the analysis knows what a text answers. Its author checks the
  whole breakdown in one click, and is asked on which side the post is only when its words do not
  tell.
- **Overview tab** (`GET /debates/{id}/summary`): a plain-language state of the debate —
  main claims and whether they currently stand, common ground, disputes and their nature,
  what is missing. Built deterministically from the debate's own content; every quotation
  links to its node and nothing is paraphrased or invented (`internal/summary`).
- **Synthesis and conclusion** (`/debates/{id}/synthesis`, `internal/synthesis`,
  `internal/httpapi/conclusions.go`, migration 0020): the debate told as an article, which nobody
  writes: its answers and where they stand, what is agreed, what is still disputed, what is missing,
  what people take words to mean, the sources. Whoever opened the debate, a reviewer or a moderator
  of its group concludes it on that synthesis, which keeps its date. The debate is then only read,
  until somebody has something new to add: anyone who takes part can reopen it, saying what. Each
  synthesis stays, and so does the reason to reopen. That of a public debate can be saved as one HTML
  file, to be read without the application: every exchange in full, no script, and nobody's handle.
- **Assessing answers** (`POST /critical-questions/{id}/assessments`): anyone but the
  answerer judges whether an answer *settles* the question. Agreement decides, not volume
  (`internal/domain/assessment.go`); a unanimous "does not settle" reopens the question;
  "settled" is a separate dimension of the analysis.
- **Research tasks** (`internal/httpapi/tasks.go`, migration 0019): what to look for to answer an
  open question, and when it will be found. Anybody who takes part ends the research, saying what
  was found or why it is given up, or takes it up again. Whoever started it is told.
- **Sign-in** with OpenID Connect (code flow + PKCE, server-side sessions): `docs/AUTH.md`.
- **English and French interface.** The EN/FR switch in the header (default: the browser's
  language, remembered per browser) translates the whole UI — `frontend/src/lib/i18n.svelte.ts`,
  catalogs in `lib/i18n/en.ts` and `fr.ts` (the compiler rejects a key missing from `fr.ts`).
  The page sends `Accept-Language`, so the API also writes the overview, the scheme names
  and the catalog's critical questions in French (`internal/i18n`, `domain/schemes_fr.go`,
  `summary/phrases.go`). Debate content is never translated: statements are quoted as written.
  New contributions default to the interface language.

## Reviewing, moderation and notifications

- **Review policy** (`ELENCHI_REVIEW_POLICY`, `internal/httpapi/policy.go`): who may validate
  others' arguments and objections and judge answers — `open` (anyone but the author),
  `trusted` (reviewer roles, or accounts old and active enough), or `reviewers` only. The
  interface explains a refusal before the user tries.
- **Refusals and corrections** (`internal/httpapi/proposals.go`, migration 0017): refusing an
  argument or an objection takes a reason. Its author can answer and ask for the opinion of
  somebody else. Whoever said something can withdraw it and put it back, or reword it: the former
  words stay in the history, and what was validated is marked to be checked again. The Arguments
  tab ends with what was set aside or withdrawn, and why.
- **Claims that say the same** (`/debates/{id}/repeats`, `internal/httpapi/repeats.go`, migration 0026):
  anyone can say that two claims of a debate are the same, and *To review* lists those that the text
  analysis reads as such. Somebody else confirms it, unless the claim replaced is only that of who
  says so, or a reviewer agrees with the analysis. They then count as one, shown with the words of
  both, and can be separated at any time.
- **What one accepts** (`/accepted`, `internal/httpapi/handlers_acceptances.go`, migration 0021):
  "I accept" on a claim, or on an argument with the claims it links. The page gathers them by debate
  and says what was reworded or withdrawn since. Nobody else can read it, except for the groups one shows, and it is not a review.
- **Starting points and coherent groups** (`GET /debates/{id}/position`, `argumentation/positions.go`,
  migration 0022): among what one accepts in a debate, the claims that no accepted argument supports,
  the objections between two accepted things ("both hold together" settles one), and the largest
  groups that lead to none. A group can be named; its name follows it as one accepts more or less.
- **Groups shown to others** (`/debates/{id}/positions`, `GET /debates/{id}/shown-sets`, migration
  0023): private until its author shows it, a named group can then be read by whoever can read the
  debate, with the handle of its author and only what they still accept of it. The page sets it
  against what the reader accepts: in common, opposed by an objection, not accepted. Shown groups
  can be reported and hidden like posts.
- **Themes** (`GET /themes`, `PUT /debates/{id}/themes`, migration 0027): up to three per debate, from
  the list in `api/openapi.yaml`, by which the home page finds it (`GET /debates?theme=`). Whoever may
  conclude a debate can change them, even once it is concluded. Numbers only count what the reader sees.
- **Sources from a DOI** (`POST /analysis/source`, `internal/doi`): the address of a source can be a
  DOI, which fills in its title, authors, journal and date from Crossref. A retracted publication is
  said so, and does not count as support. Only the DOI is sent, to `api.crossref.org`, by the server;
  `ELENCHI_DOI_LOOKUP=false` turns it off.
- **Editing one's post** (`internal/httpapi/posts.go`, `internal/pipeline/reread.go`, migration
  0018): its author checks only what the new text changes in the debate, which waits for them. A
  post can be withdrawn too, with what it brought, and put back. Anyone can read what it said.
- **Roles**: `ELENCHI_ADMIN_HANDLES` bootstraps administrators, who assign reviewer, moderator
  and admin roles in *Moderation → Roles*.
- **Moderation** (`/moderation`, `internal/httpapi/handlers_moderation.go`, migration 0007):
  "Report" links on posts and statements feed a queue grouped by reported item. Actions —
  hide/restore text (structure is kept and the text masked everywhere), retract an objection,
  warn, suspend/reinstate — settle every report on that item and are recorded in an audit log.
  The person concerned is notified and can appeal once; a *different* moderator decides. A
  suspended account can still read its notifications and appeal, nothing else.
- **Setting a debate aside** (`httpapi/set_aside.go`, migration 0085), from its "More" menu, for moderators,
  those of its group and administrators, once no agent is at work in it. *Archived*, it leaves the lists, the
  search and the ideas, and is only read at its address. *Deleted*, it answers 404 to everybody; its texts stay
  in the database, and *Moderation → Debates* restores it. Its sub-questions follow it. A deleted debate has the
  visibility `DELETED` and no group, so a query that checks who can see a debate leaves it out by itself.
- **Notifications** (bell in the header, `internal/notify`): objections to your claims,
  answers to questions on your arguments and judgements of your answers, validation of your
  proposals or the reason of their refusal, your post's breakdown being ready, the end of a
  research you started, moderation decisions — plus the proposals awaiting your review in
  debates you take part in. People are never notified of their own actions; notifications
  store identifiers only, so hidden text never leaks.
- **Crucial questions** (`GET /debates/{id}/crucial-questions`, `argumentation/crucial.go`):
  each open critical question is ranked by what would change if it were answered against
  its argument (a simulated undercut, grounded semantics). The Questions tab lists them in
  that order and flags those that could change a main claim.

## Platform

Details in [`docs/PLATFORM.md`](docs/PLATFORM.md).

- **Live updates**: database triggers announce every change to a debate; open pages update
  themselves (`GET /debates/{id}/events`, Server-Sent Events, `internal/live`).
- **Groups and private debates** (`/groups`): classes and teams with invitation codes, public
  or members-only debates, and their own moderators.
- **Export / import**: AIF and JSON-LD export of the argument graph; schema.org ClaimReview
  fact-checks imported as sources (the ⋯ menu of a debate).
- **Metrics and tracing**: Prometheus `/metrics` on the API (and the worker with
  `ELENCHI_WORKER_METRICS_ADDR`), an admin *Metrics* tab, W3C trace ids from request to job to
  worker.
- **Graph store**: an optional Apache AGE projection kept fresh by the worker
  (`ELENCHI_AGE_PROJECTION`); benchmarked against recursive SQL in
  [`docs/GRAPH_BENCHMARK.md`](docs/GRAPH_BENCHMARK.md).

Database-backed tests run when `ELENCHI_TEST_DATABASE_URL` is set (they apply migrations
themselves), e.g. `ELENCHI_TEST_DATABASE_URL=postgres://elenchi:elenchi@127.0.0.1:5433/elenchi?sslmode=disable go test ./...`.

## Search, trust and comparison

- **Search** across every debate you can see — debates and claims, accent-insensitive with
  fuzzy matching, each claim listing the debates it appears in (`GET /search`, `/search`,
  Ctrl/⌘ K from anywhere).
- **Trust indicator**: a statement's sources combined with subjective logic (evidence level,
  dependent sources counted once, retracted ones ignored) into support / uncertainty /
  against, on the statement page and in the graph's side card. It models the evidence on
  file; it is not a verdict.
- **Value-profile comparison** in the Analysis tab: the same debate evaluated under two value
  orderings, the claims that change status listed first.

## Focus mode (prototype)

"Help move it forward" on a debate opens `/debates/{id}/focus`: one card at a time — a weak
spot to answer, a step or objection to check, a fact to source, an answer to judge — the most
consequential first, and after each action what it changed for the main claims. See
`docs/ROADMAP.md` for why.

## What-if, discovery, profiles and signals

- **What would change it?** (Analysis tab, or from a claim in the graph): minimal sets of up
  to three moves that would change a claim's status (`GET /debates/{id}/what-if`).
- **Discover** (`/discover`, `GET /discover`): new independent sources, answered questions,
  objections to key points and clarifications across the debates you can see — no
  popularity ranking, no combined score.
- **Profiles** (`/users/{handle}`): how someone's work was received per task and kind of
  claim, judged by others only; never a single score.
- **Signals** (Moderation → Signals, platform moderators): anomaly patterns to review, never
  automatic sanctions; dismissals are recorded (migration `0009_integrity.sql`).

## Browser tests

`frontend/e2e` holds Playwright journeys: posting, answering, correcting oneself, arguments,
groups, moderation, live updates, search… CI runs them for every change. They need the API in
development auth mode, never on a public deployment, with an admin handle, and the worker:

```sh
# terminal 1 (backend/)
ELENCHI_AUTH_MODE=dev ELENCHI_ADMIN_HANDLES=e2eadmin ELENCHI_WRITES_PER_MINUTE=6000 ELENCHI_WRITE_BURST=2000 go run ./cmd/api
# terminal 2 (backend/)
go run ./cmd/worker
# terminal 3 (frontend/)
npm install && npx playwright install chromium
npm run build && npm run test:e2e        # or E2E_BASE_URL=http://localhost:5173 against `npm run dev`
```

### Pictures of the pages

`npm run shots`, with the same three terminals, takes a picture of every page on a computer and on
a phone, for somebody to check that they are clear. It writes its own invented debates in the
database (use one kept for that), then leaves the pictures and their list, `index.md`, in
`frontend/shots-out`, which git ignores. The list also tells what a machine can see: a page wider than
the screen, still loading, or in error. A new page is one line to add in `frontend/shots/pages.ts`.

| Variable | Effect |
|---|---|
| `SHOTS_ONLY=home,graph` | Only these pages |
| `SHOTS_LANG=en` | The interface in English (or `es`, `de`, `it`, `pt`); the debates stay in French |
| `SHOTS_DARK=1` | Dark colours |
| `SHOTS_DIR` | Another folder; it also remembers the debates, so keep one per database |
| `SHOTS_CHROMIUM` | The browser to use, when Playwright's own is not installed |

The full list of possible next features is in [`docs/ROADMAP.md`](docs/ROADMAP.md).

## Not implemented yet

- Provider-side logout and roles from identity-provider claims.

- Source-provenance endpoints; a Wikidata adapter and fetching ClaimReview
  feeds by URL (pasting ClaimReview JSON-LD works) (V2).
- Cross-profile signals, anti-Sybil beyond the review signals (V3).
- OpenTelemetry span export (trace ids are propagated and logged; Prometheus metrics exist).

## Verification status

- Backend: `go build`, `go vet` and the unit tests pass; migrations were applied to a
  real PostgreSQL 16 (without AGE/pgvector) and the full demo journey ran against the
  API + worker, including idempotent replay, IDOR, validation and append-only checks.
- `go.sum` is partial: run `go mod tidy` once (done by `make setup`) and commit it.
- The AGE projection and traversals were exercised against PostgreSQL 16 + Apache AGE 1.5
  (`docs/GRAPH_BENCHMARK.md`); the AGE docker image was written
  against its documented interface but not exercised here.
- Frontend: `svelte-check` reports 0 errors and 0 warnings; it has not been run through a
  production `vite build` in this environment. The Playwright journeys passed (twice in a
  row) against the app served from source; the CI job that runs them on a production build
  has not run yet.

## Regenerating code

`make generate` runs `sqlc generate` (queries → `internal/db`), `oapi-codegen`
(OpenAPI → `internal/apigen`) and `openapi-typescript` (→ `frontend/src/lib/api/schema.d.ts`).
Install the tools with `go install github.com/sqlc-dev/sqlc/cmd/sqlc@v1.27.0` and
`go install github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.4.1`.
