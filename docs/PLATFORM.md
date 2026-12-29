# Platform features

Live updates, observability, interchange formats and groups. Configuration lives in `.env`
(see `.env.example`).

## Live updates

Every committed change that affects a debate is announced by the database itself:
triggers (migration 0008) call `pg_notify('debate_changed', {"debate", "what"})` for
contributions, statements, arguments, objections, critical questions, sources, tasks,
evaluations and moderation masks. NOTIFY is transactional — nothing is announced for a
rolled-back write — and it covers changes made by the worker as well as by the API.

* The API holds one `LISTEN` connection (`internal/live`) and coalesces bursts (300 ms).
* Browsers follow `GET /api/v1/debates/{id}/events` (Server-Sent Events, not part of the
  JSON contract): `event: change` with `{"debate": …, "what": ["inference", …]}`, and a
  keep-alive comment every 25 s. Access follows the debate's visibility.
* The debate page refreshes itself; the full-screen graph *offers* the update
  ("The graph has changed — Update") so the layout never moves under the reader.
* Behind a reverse proxy, disable response buffering for `/api/v1/debates/*/events`
  (the API already sends `X-Accel-Buffering: no` for nginx).

## Metrics and tracing (§12.9)

**Prometheus.** The API serves `/metrics` (text format 0.0.4, no client library):

| Metric | What |
|---|---|
| `elenchi_http_requests_total{route,method,code}` | Requests by route *template* (never raw paths, which carry ids) |
| `elenchi_http_request_duration_seconds` | Latency histogram by route |
| `elenchi_extraction_suggestions{kind,status}` | Extraction proposals by review outcome |
| `elenchi_extraction_acceptance_ratio`, `…_correction_ratio` | Kept / reviewed; edited / kept |
| `elenchi_jobs{kind,status}`, `elenchi_jobs_oldest_queued_seconds` | Queue depth and lag |
| `elenchi_job_run_seconds_p50`, `…_p95` | Job run time over 24 h |
| `elenchi_live_subscribers` | Open event streams |

The worker exposes its own process metrics when `ELENCHI_WORKER_METRICS_ADDR` is set:
`elenchi_worker_jobs_total{kind,outcome}`, job latency histograms and graph projections.

Keep `/metrics` private (network policy), or set `ELENCHI_METRICS_TOKEN` and configure the
scraper with `authorization: { credentials: … }`.

Administrators see the same figures on the **Moderation → Metrics** tab
(`GET /api/v1/admin/metrics`).

**Tracing.** Each request gets a W3C `traceparent` (the caller's is continued when valid)
and returns it. The trace id appears in the API's request log, becomes the
`correlation_id` of the domain events the request writes, is stored on the jobs it queues
(`job.trace_id`), and the worker logs and events of those jobs carry the same id — one
search finds a user action across processes. Ids only; put an OpenTelemetry collector in
front if you need span timings.

## Export and import (F-12, §9.6)

* `GET /api/v1/debates/{id}/export?format=aif` — the Argument Interchange Format in the AIFdb
  JSON layout (`nodes` of type I / RA / CA, `edges`), readable by OVA and argument-mining
  tools. Node ids are Elenchi's UUIDs.
* `GET …/export?format=jsonld` — linked data: `schema:Claim` + `aif:I-node` per statement,
  `aif:RA-node` / `aif:CA-node`, critical questions, sources as `schema:citation`.
* Both leave out what was refused or withdrawn and mask hidden text; statuses are editorial
  states, never verdicts on truth.
* `POST /api/v1/debates/{id}/import/claimreview` — a fact-check published as schema.org
  ClaimReview (an object, an array or a JSON-LD `@graph`). The checked claim is matched to
  the same claim in the debate or created; the review is attached as a `FACT_CHECK` source
  that **supports**, **contests** or **adds context** depending on the rating (textual
  rating first — "False", "Half true", "Faux", "En partie vrai"… — then the numeric scale).
  The review URL is stored, never fetched.

In the interface: the **⋯** menu next to "Graph view" on a debate.

## Groups and private debates (open question 8)

A group — a class, a team, an association — has owners, moderators and members, and joins
by invitation code or link (`/groups/join/<code>`); owners and moderators can issue a new
code, which disables the old one.

* A group's debates are **public** (anyone reads and takes part; the group moderates them)
  or **private** (only members learn they exist). A private debate always has a group.
* Everything addressed by id — statements, arguments, objections, questions, contributions,
  evaluations — inherits the visibility of its debate(s): outsiders get `404`, never `403`,
  and cannot report or export what they cannot see. A statement shared with a public debate
  stays visible there.
* A source that a member adds to a claim that their group debates in private stays in the group:
  a public debate with the same claim neither shows nor counts it.
* **Moderation**: group owners and moderators see the reports about their group's debates
  and can hide, restore, retract, warn and dismiss. Suspending an account affects the whole
  platform, so it stays with platform moderators, who see every report. Appeals are decided
  by a moderator other than the one who acted, as before.
* Administrators can open private debates to investigate, but not their documents.

### Documents of a private debate

The members of the group can link files to a private debate (PDF, Word, Excel, CSV or text; at most 20 MB, 500 pages,
50,000 rows, and 20 per debate), read them in the application and quote them for a claim: words of a passage, which
have to be there as they are, or cells of a sheet. A quote changes nothing in what is computed about the claim.

* **Who reads them**: the members of the group, under `/debates/{id}/documents`. Anybody else gets `404`, administrators
  included. Quotes show on the page of the claim to members only, even when a public debate has the claim too. Neither
  exports, search, the feed nor logs hold the name or the words of a document.
* **Language models**: agents read a private debate only when a member of its group starts them, and the page says first
  what will be sent. A document stays hidden from them until whoever added it, or a moderator of the group, allows it.
  Each turn is given its titles, or the headings of its columns, then at most six excerpts of about 1,500 characters that
  the agent asks for, and the results of at most twelve formulas, which the server computes (`formula.go`). A formula can
  give up to twelve values of a column. What the exchange already opened comes with each turn, up to 8,000 characters, and
  so do its last 40 results. Of a copied page, agents also get the address, the date and the first words. The words that an agent quotes are looked for in the document: a message whose
  quote is not there is left out. Everything that was sent is listed on the page, for the members. Nothing is searched
  online, and the journal of the agents keeps neither the texts nor the excerpts. Taking a document back stops what comes
  next, not what was sent: how long the model's provider keeps that depends on the account of whoever started the agents.
* **Where they are**: in the database (`document`, `document_passage`, `document_row`, `document_citation`,
  `document_sent`), so whoever
  runs it can reach them, and so can its backups.
* **Deleting one**, for who added it or a moderator of the group, erases the file, what was read in it and the words
  quoted from it. The claims stay and say that the document was deleted. Backups made before still have it, and
  PostgreSQL reuses the space on the disk at its next `VACUUM`.
* **Copying a page** (`internal/webpage`): a member gives the address of a public page, or of a PDF file, and the server
  copies it once, without its images nor the pages that it links to. It only connects to public addresses, on ports 80 and
  443: this is checked on each connection, so neither a redirect nor a name that changes leads inside its network. An
  internal address is refused with the words of one that does not answer. What the page hides from its readers is left
  out. The site sees a visit from the server. `ELENCHI_PAGE_COPY=false` turns it off.
* **Reading again the pages that a public debate cites** (`internal/recheck`) goes through the same code, in the worker, and
  the same setting turns it off. It keeps 400 characters of the page at most.
* **Reading a file** (`internal/documents`): what a file holds is data. PDF files are read by PDFium inside
  WebAssembly, without access to the files or the network of the machine and with 512 MB of memory at most; Word and
  Excel files are unzipped up to a limit, and no formula nor macro is run. The name of a file has to match what it holds.
