# Software Architecture — Argumentation Social Network

> **Status:** Design proposal for stakeholder review.  
> **Version:** 0.1 — October 28, 2026  
> **Audience:** Product, engineering, research, moderation, security, and governance.  
> **Scope:** A public debate platform centered on typed statements, evidence, inferences, and disagreements.

## Contents

1. Vision, goals, and principles
2. Requirements, constraints, and glossary
3. System overview and container architecture
4. Domain model and persistence
5. Granularity: surface, canonical, formal
6. Rule-based extraction pipeline
7. Argumentation engine and dialectical analysis
8. Argument quality and presentation of evaluations
9. Factual trust and source provenance
10. Resistance to mass attacks and abuse
11. Discovery, exploration, and research
12. API, UX, security, privacy, and observability
13. Roadmap, risks, decisions, and open questions
Appendix A. Conceptual graph diagram
Appendix B. Suggested domain events
Appendix C. Additional data glossary
Appendix D. Combined domain object example
Appendix E. Consistency invariants to test
Appendix F. Technical document validation

---

## 1\. Vision, goals, and principles

### 1.1 Product vision

The platform turns a discussion thread into a navigable, revisable argumentative knowledge graph. It does not replace human exchange with an algorithmic verdict. It helps people see precisely:

* which propositions are being asserted;
* which reasons support them;
* which sources substantiate those reasons;
* which inferences connect premises and conclusions;
* whether a disagreement concerns facts, rules, values, or priorities; and
* which critical questions remain open and could become research tasks.

The product optimizes understanding and traceability, not maximum engagement. The graph serves as a map, collective memory, and revision protocol. People can contribute without knowing argumentation theory; the interface translates formal concepts into simple actions.

### 1.2 Running example: carbon tax and the Swedish experience

The illustrative debate concerns the proposition: “A carbon tax is a desirable and effective policy.” People named below are fictional characters used only as examples. The figures are scenario inputs and have not been independently verified here. Before publication as facts, they must be sourced, dated, defined, and open to challenge.

* **Martin**, in favor, supports a carbon tax and cites Sweden’s experience.
* **Dubois**, opposed or skeptical, challenges the causal inference and notes possible confounders.
* **Leroy**, not yet characterized in the discussion, may contribute a clarification, value, or research question.
* **S1:** “Sweden has applied a carbon tax since 1991.”
* **S2:** “The Swedish rate is around €120/t” — period, coverage, conversion, and source need clarification.
* **S3:** “Swedish GDP increased by around 90%” — period, measure, and source need clarification.
* **S4:** “Territorial emissions fell by around 33%” — start/end year, gases, and method need clarification.
* **S5:** An implicit proposition: “The tax caused some or all of the emissions reduction without compromising growth.”
* **Dubois’s attack:** S5 is causally underdetermined; hydropower, nuclear power, structural change, and other policies are competing factors to investigate.

The system must not infer S5 from S1–S4 without exposing the causal scheme, assumptions, and critical questions. It may represent “S5 is Martin’s hypothesis” without presenting S5 as an established fact.

### 1.3 Design principles

#### P1 — A typed statement is the basic unit

A statement is an atomic or revisable proposition, not an entire post. It receives a type: fact, norm, definition, qualification, modality, or a controlled extension. The interface retains the original text and links its spans to canonical statements.

#### P2 — Deduplicate without erasing provenance

Equivalent formulations may point to one canonical statement. Every occurrence retains its author, context, date, and surface wording. Deduplication never merges sources or editorial responsibility. Automatic matching is a suggestion; irreversible semantic merging is prohibited.

#### P3 — Gaps are visible and actionable

An open critical question is not a defect to hide. It is shown with its context and can become a task: find a source, specify a period, test a hypothesis, or document an objection. Tasks may have an owner and due date and always retain an edit history.

#### P4 — Separate facts, values, and inference rules

Descriptive data do not settle normative priorities. The system separates empirical facts, values, norms, definitions, and inferences. In the Swedish example, even if S1–S4 are established, choosing a tax depends on values and a contestable causal generalization.

#### P5 — Give structure more weight than volume

One hundred repetitions of a claim are not one hundred independent proofs. The number of people approving a claim is not a substitute for logical validity or source quality. Reputation helps prioritize verification; it does not establish truth.

#### P6 — Traceability rather than pronouncements of truth

The system makes the state of knowledge observable: provenance, reasoning, disagreement, uncertainty, date, and revisions. Computed statuses are model outputs for a particular snapshot, never ontological verdicts. Users must be able to ask “why?” and trace dependencies to sources and assumptions.

#### P7 — Revision and interpretive pluralism

Users may challenge atomization, type, scheme, source, or relation direction. A correction creates a new version; it does not silently rewrite history. Different value profiles may produce different evaluations without any one being presented as universally true.

#### P8 — Automation under human control

Extraction rules propose spans, relations, and questions; they do not publish “proof” without attribution. High-impact or high-uncertainty proposals await human review or corroboration under an explicit policy. Every machine suggestion is labeled with the version of the rules and its confidence.

### 1.4 Non-goals

* Automatically determine who is right on every topic.
* Replace fact-checking institutions, scientific research, or democratic judgment.
* Reduce debate quality to one score or a ranking of people.
* Guarantee that a highly ranked source is always correct.
* Conflate social consensus, factual truth, and normative legitimacy.
* Eliminate disagreement; the goal is to make disagreement intelligible.

### 1.5 Illustrative user journey

1. Martin posts a sentence combining policy, figures, and a causal conclusion.
2. The interface retains the surface text and proposes S1–S5 as separate units.
3. Martin confirms the units and adds missing sources and periods.
4. A causal scheme is suggested between the tax, emissions, and macroeconomic outcomes.
5. Open critical questions include: “Which other policies changed?”, “What is the counterfactual?”, and “Is the rate real or nominal?”
6. Dubois adds an undercut targeting the causal inference without necessarily denying S1–S4.
7. Leroy may provide a source, clarify scope, or state a value priority.
8. Views show what is documented, contested, inferred, and still unknown.

---

## 2\. Requirements, constraints, and glossary

### 2.1 Functional requirements

|ID|Requirement|Indicative acceptance criterion|
|-|-|-|
|F-01|Publish a contribution and retain its original text|Occurrence and spans are linked without loss of raw text|
|F-02|Create, type, edit, and link statements|Types and version history are inspectable|
|F-03|Suggest semantic duplicates|User can accept, reject, or defer a merge|
|F-04|Attach sources with citations and provenance|Every sourced fact points to a locatable reference|
|F-05|Represent support, rebuttal, undercut, and undermine|Typed relation, author, status, and scope are visible|
|F-06|Generate and answer critical questions|OPEN, ANSWERED, or CONCEDED status with traceable response|
|F-07|Distinguish empirical objections from value disagreements|Graph identifies disagreement type and relevant profiles|
|F-08|Compute argumentation extensions|Reproducible result from graph snapshot and parameters|
|F-09|Explore by question, value, evidence, or uncertainty|Filters and navigation are available from debate view|
|F-10|Convert gaps into research tasks|Task links to critical question and closure criteria|
|F-11|Report and moderate content and abusive behavior|Auditable report, triage, and appeal path|
|F-12|Export debate data and user history|Readable format and documented minimization policy|
|F-13|Show provenance of machine suggestions|Extractor version, date, and human validation are accessible|
|F-14|Compare value profiles|Side-by-side results with explicit assumptions|
|F-15|Manage granularity|Partial attack may trigger a proposed statement split|

### 2.2 Non-functional requirements

|Area|Design requirement|Initial target to confirm|
|-|-|-|
|Availability|Degraded reading remains possible if argumentation computation is unavailable|99.9% monthly read API after MVP|
|Latency|Text stream and simple view are fast; complex calculations are asynchronous|Read p95 < 400 ms, excluding long calculations|
|Consistency|Transactional graph writes for primary aggregates|Strong consistency on creation; asynchronous indexing tolerated|
|Scalability|Separate ingestion, computation, and API|Queues and workers scale horizontally|
|Security|Logical tenant isolation and object-level access control|Authorization tests for every sensitive endpoint|
|Privacy|Minimize collection; export and deletion follow legal basis|Privacy review before public launch|
|Auditability|Append-only history for critical events|Protected audit log with justified access|
|Explainability|Every evaluation exposes parameters and dependencies|No opaque score without a statement of its scope|
|Accessibility|Keyboard navigation, contrast, and text equivalents|WCAG 2.2 AA as a goal|
|Portability|JSON-LD/JSON export and tested backups|Periodic restore tests|
|ML quality|Measure by language, domain, and task type|Precision/recall thresholds set before production|
|Observability|Structured logs, distributed traces, and product metrics|Actionable SLOs and alerts|

Performance figures are provisional design targets, not measured results. Launch thresholds must be adjusted after load tests, user studies, and cost analysis.

### 2.3 Argumentation glossary

* **ASPIC+:** a framework for structured argumentation systems; distinguishes premises, inference rules, attacks, and preferences between arguments.
* **Argument:** a structured set of premises connected to a conclusion by a rule or scheme.
* **AIF (Argument Interchange Format):** a vocabulary for representing argument nodes and relations; useful for interoperability but does not prescribe all application semantics.
* **Dung framework:** an abstract framework in which an argument graph and its attacks receive different acceptability semantics.
* **Walton scheme:** a recurring reasoning form, such as argument from expert opinion or argument from consequences; each scheme has critical questions.
* **Critical question (CQ):** a dialectical test associated with a scheme, examining relevance, reliability, exceptions, alternatives, or similar issues.
* **Rebuttal:** attacks an argument’s conclusion or asserts an incompatible conclusion.
* **Undercut:** attacks an inference rule or the link from premises to conclusion without necessarily denying the premises.
* **Undermine:** attacks a premise of an argument.
* **VAF (Value-based Argumentation Framework):** an extension where the effect of an attack may depend on values assigned to arguments and a priority profile.
* **Bench-Capon:** key reference associated with value-based argumentation frameworks and value preferences.
* **Jøsang subjective logic:** represents opinion by belief `b`, disbelief `d`, and uncertainty `u`, often with base rate `a`, such that `b+d+u=1`.
* **Entailment / NLI:** language-processing task estimating whether one proposition entails, contradicts, or does not resolve another; it is not a logical proof.
* **Computed status:** result dependent on a snapshot, semantics, profile, and algorithm version.

### 2.4 Product vocabulary

* **Occurrence:** a message span associated with a canonical statement.
* **Canonical statement:** shared representation of a proposition with controlled wording, scope, and time.
* **Formal statement:** structured version precise enough for a particular calculation or analytical tool.
* **Value profile:** ordering or priority policy among values for a VAF simulation.
* **Source independence:** explicit assumption that two sources do not repeat the same documentary chain.
* **Pivot point:** minimal set of premise, source, or priority changes that alters a given result.

---

## 3\. System overview and container architecture

### 3.1 C4 context

```mermaid
C4Context
    title Context — argumentation social network
    Person(user, "Participant", "Posts, reviews sources, answers critical questions")
    Person(moderator, "Moderator", "Handles reports and debate integrity")
    Person(researcher, "Researcher / verifier", "Contributes provenance and answers")
    System(platform, "Argumentation platform", "Structured debate, knowledge graph, and comprehension tools")
    System_Ext(identity, "Identity provider", "OIDC; optional third-party authentication")
    System_Ext(sourceweb, "External sources", "Documents, open databases, media, fact registries")
    Rel(user, platform, "Posts and explores")
    Rel(moderator, platform, "Moderates and audits")
    Rel(researcher, platform, "Verifies and annotates")
    Rel(platform, identity, "Authenticates when enabled")
    Rel(platform, sourceweb, "Resolves references and metadata")
```

The C4 diagram uses Mermaid `C4Context`; some Mermaid hosts require the C4 pack. This portable fallback conveys the same context:

```mermaid
flowchart LR
    U[Participant] --> P[Argumentation platform]
    M[Moderation] --> P
    R[Verifier] --> P
    P --> I[OIDC provider]
    P --> S[External sources]
```

### 3.2 C4 containers

```mermaid
C4Container
    title Containers — logical view
    Person(user, "Participant", "Browsing, posting, contributing")
    System_Boundary(sys, "Argumentation platform") {
      Container(web, "Web client", "SvelteKit + TypeScript + Cytoscape.js", "Feed, editor, graph, accessible views")
      Container(api, "API", "Go + chi", "AuthZ, REST, validation, orchestration")
      Container(extract, "Extraction workers", "Go worker pool", "Segmentation and structured proposals")
      Container(arg, "Argumentation engine", "Go service/module", "Dung, ASPIC+ subset, and VAF")
      Container(trust, "Trust engine", "Go service/module", "Opinions, provenance, calibration")
      Container(queue, "Job queue", "PostgreSQL-backed jobs or Redis Streams", "Async work, retries, and dead-letter handling")
      ContainerDb(db, "Relational and graph store", "PostgreSQL + Apache AGE", "Transactional data and relations")
      ContainerDb(vocabulary, "Vocabulary", "PostgreSQL", "Dictionary of meanings, shared and per debate")
      Container(antiabuse, "Integrity controls", "Rules + account graphs", "Limits, anomalies, anti-Sybil review")
    }
    Rel(user, web, "HTTPS")
    Rel(web, api, "REST/JSON, SSE")
    Rel(api, db, "SQL via pgx/sqlc; AGE Cypher via SQL")
    Rel(extract, vocabulary, "Words and meanings")
    Rel(api, queue, "Enqueues jobs")
    Rel(queue, extract, "Dispatches jobs")
    Rel(extract, db, "Proposals and events")
    Rel(api, arg, "Computes snapshot")
    Rel(api, trust, "Evaluates opinions and sources")
    Rel(api, antiabuse, "Checks risk and limits")
```

C4Container is a presentation notation; deployment boundaries may differ. Initially, API and workers may share a repository and libraries while remaining separate processes.

### 3.3 Component responsibilities

#### Frontend: SvelteKit, TypeScript, and Cytoscape.js

* Information-value-oriented feed, not rage or simple popularity ranking.
* Contribution editor previews atomization and obtains consent for suggestions.
* Cytoscape.js graph visualizes arguments, evidence, and attacks, with an accessible list alternative.
* Critical-question panel, task status, and revision history.
* Heavy calculations run on the server; the client is never authoritative for status.

#### Go API

* Input validation, authentication, object-level authorization, and usage limits.
* Versioned REST API; SSE for job and update events.
* Application layer orchestrates transactions and queues.
* Idempotent creation commands; idempotency keys for non-trivial operations.
* `chi` router; `pgx` PostgreSQL driver; `sqlc`-generated typed query layer; `oapi-codegen` for API contracts and generated Go types/handlers as appropriate.

#### Extraction pipeline

* Asynchronous, versioned processing; never executes code from user text.
* Strict structured JSON output, followed by deterministic validation; invalid output is quarantined or retried.
* Extraction runs by rules inside the worker: post text is never sent to a third party or to a language model.
* Proposals retain the version of the rules and their provenance.
* Jobs run in a bounded Go goroutine worker pool, with timeouts, retry budgets, and cancellation.

#### Argumentation engine

* Pure computation over a graph snapshot and configuration.
* Computes extensions and dialectical views; publishes reproducible, timestamped results.
* Distinguishes argumentation status, epistemic strength, and value preferences.
* Exact computation may be expensive; enforce size limits, deadlines, and asynchronous mode.

#### Trust engine

* Represents opinions about propositions, sources, or evidence chains.
* Fuses only testimony considered independent under explicit rules.
* Produces uncertainty, provenance, and calibration, not an absolute truth label.

#### Storage

* PostgreSQL is the transactional source of truth.
* Apache AGE supports neighborhood and graph traversals where operational maturity is sufficient. Cypher queries are invoked through SQL from Go.
* pg_trgm and the text analysis module retrieve candidates; similarity alone never determines identity.
* Consider Neo4j only if graph traversals dominate and operating/licensing costs are acceptable.

### 3.4 Logical data flow

```mermaid
flowchart TD
    A[Submitted text] --> B[Go API: validation, identity, idempotency]
    B --> C[(PostgreSQL: raw occurrence)]
    B --> Q[Job queue]
    Q --> E[Go worker pool: extraction and schema validation]
    E --> D[Suggestions: spans, types, schemes, CQs]
    D --> H[Human review]
    H --> G[(Versioned canonical graph)]
    G --> V[Vector duplicate search]
    G --> AR[Argumentation engine]
    G --> TR[Trust engine]
    AR --> R[Explained results]
    TR --> R
    R --> UX[Debate feed and graph]
```

### 3.5 Initial deployment

The MVP may deploy the API, workers, and analytical modules as separate processes on a small number of nodes. Logical separation should precede organizational or network separation. Regular PostgreSQL backup and restore is more important than premature distribution. Raw and canonical data have distinct access and retention policies.

---

## 4\. Domain model and persistence

### 4.1 Primary entities

#### Statement

Canonical or formal-layer statement containing:

* `id` UUID, nullable `canonical_id` UUID pointing to the canonical root;
* `text`, `language`, `kind` in `FACT`, `NORM`, `DEF`, `QUAL`, `MODAL`;
* `scope` (population, jurisdiction, sector), `valid_time`, `created_at`;
* `granularity_layer` in `SURFACE`, `CANONICAL`, `FORMAL`;
* sources through explicit relations, never only an unstructured free-text field;
* publication state, version, creator, and revision reasons.

`FACT` describes what is or was; `NORM` expresses what should be done or permitted; `DEF` fixes a meaning; `QUAL` restricts or nuances a proposition; `MODAL` carries necessity, possibility, obligation, or probability. Business subtypes use validated attributes rather than an uncontrolled proliferation of incompatible types.

#### Inference

* `id`, `scheme` (Walton or versioned internal scheme), `qualifier`;
* `warrant_id` referencing the explicit rule/bridge;
* references to premises and conclusion;
* generated or selected critical questions;
* validation status and author/assistant trace.

#### Conflict

* Targeted relation: `REBUT`, `UNDERCUT`, or `UNDERMINE`;
* source and target argument/premise/inference according to type;
* `status`: `PROPOSED`, `VALIDATED`, `REJECTED`, `RETRACTED`;
* rationale, creator, dates, and revisions.

A proposed attack does not affect the public computation as a validated relation, except in a clearly labeled hypothetical view.

#### CriticalQuestion

* Linked scheme, text, and `OPEN`, `ANSWERED`, or `CONCEDED` status;
* response linked to one or more statements;
* acceptance state and closure criteria;
* optional conversion into a research task.

“Answered” means a response has been proposed and assessed; it does not mean the response is correct.

#### Value and ValueProfile

* `Value`: semantic domain, definition, description, version, and possible incompatibility relations.
* `ValueProfile`: partial or total ordering, context, author/group, and date.
* In high-stakes scenarios, a value must not be inferred from a lexical marker alone without confirmation.

#### Question

* `INQUIRY`: descriptive or explanatory, e.g. “What effect is attributable to the tax?”
* `DELIBERATION`: practical, e.g. “Should a tax be adopted, and at what level?”
* Deliberation may use factual results but cannot be reduced to them.

#### Source

* `type`, title, author/organization, URL or stable identifier, publication and retrieval dates;
* indicative hierarchy levels 1–5, defined by domain and local policy;
* locatable citations: page, paragraph, table, dataset identifier;
* citation chain: primary source, reproduction, synthesis, verifier;
* known correction, retraction, version, and conflict-of-interest indicators.

The 1–5 hierarchy is a triage aid, not a universal score. A level replaces neither methodological review nor context.

#### User and reputation

* Minimal identity, privacy settings, role, and moderation status;
* reputation by domain and task (sources, causality, definitions, etc.);
* auditable and contestable measures, not aggregated into a general social score;
* high reputation grants no right to suppress others or declare truth.

### 4.2 Relations

|Relation|Meaning|Constraint|
|-|-|-|
|`OCCURS_AS`|Surface occurrence expresses a statement|Retain original context|
|`SUPPORTS`|Premise/argument supports conclusion|Attach to inference or warrant|
|`ATTACKS`|Argument challenges another unit|Subtype, scope, and status required|
|`USES_SCHEME`|Inference instantiates a scheme|Scheme version required|
|`HAS_PREMISE`|Inference uses a premise|Explicit role; order and own scheme optional|
|`HAS_CONCLUSION`|Inference yields a conclusion|At least one main conclusion|
|`HAS_QC`|Scheme or inference has a CQ|Versioned question|
|`ANSWERS`|Statement responds to a CQ|Assessment distinct from answered status|
|`CITES`|Statement or evidence cites a source|Locatable citation recommended|
|`DERIVED_FROM`|Source or secondary source depends on another|Provenance relation documented|
|`HAS_VALUE`|Argument carries a value|Multiple values possible|
|`PREFERS`|Profile orders two values|Profile source and context|
|`DUPLICATE_OF`|Occurrences/statements proposed as duplicates|Reversible, traceable decision|
|`REFINES`|More precise statement refines a general statement|Retain granularity relation|

### 4.3 Indicative JSON Schema: quantitative fact

Conceptual illustration, to be converted and tested as JSON Schema Draft 2020-12 during implementation. Swedish example values remain explicitly unverified until sourced.

```json
{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "$id": "https://example.invalid/schemas/fact-quantitative.json",
  "title": "Quantitative fact",
  "type": "object",
  "required": ["kind", "metric", "value", "unit", "population", "period", "status"],
  "properties": {
    "kind": {"const": "FACT"},
    "metric": {"type": "string", "minLength": 1},
    "value": {"type": "number"},
    "unit": {"type": "string"},
    "denominator": {"type": ["string", "null"]},
    "population": {"type": "string"},
    "geography": {"type": "string"},
    "period": {"type": "object", "required": ["start", "end"], "properties": {"start": {"type": "string"}, "end": {"type": "string"}}, "additionalProperties": false},
    "methodology": {"type": ["string", "null"]},
    "source_ids": {"type": "array", "items": {"type": "string"}},
    "status": {"enum": ["UNVERIFIED", "SUPPORTED", "CONTESTED", "RETRACTED"]}
  },
  "additionalProperties": false
}
```

Candidate example: `metric=territorial_emissions`, `value=-33`, `unit=percent_change`, with period and scope to be supplied. `status` is editorial state, not probability of truth.

### 4.4 Indicative JSON Schema: causal fact

```json
{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "$id": "https://example.invalid/schemas/fact-causal.json",
  "title": "Causal hypothesis",
  "type": "object",
  "required": ["kind", "cause", "effect", "claim_type", "counterfactual", "confounders"],
  "properties": {
    "kind": {"const": "FACT"},
    "cause": {"type": "string"},
    "effect": {"type": "string"},
    "claim_type": {"enum": ["CAUSAL", "CONTRIBUTORY", "ASSOCIATIONAL"]},
    "population": {"type": "string"},
    "period": {"type": ["string", "null"]},
    "counterfactual": {"type": ["string", "null"]},
    "confounders": {"type": "array", "items": {"type": "string"}},
    "identification_strategy": {"type": ["string", "null"]},
    "source_ids": {"type": "array", "items": {"type": "string"}},
    "uncertainty_note": {"type": ["string", "null"]}
  },
  "additionalProperties": false
}
```

This structure makes explicit the difference between “after the tax” and “because of the tax.” Initial confounders may include hydropower, nuclear power, economic structure, and other policies, all to be examined empirically.

### 4.5 Indicative JSON Schema: norm

```json
{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "$id": "https://example.invalid/schemas/norm.json",
  "title": "Norm or practical proposition",
  "type": "object",
  "required": ["kind", "deontic", "action", "agent", "conditions"],
  "properties": {
    "kind": {"const": "NORM"},
    "deontic": {"enum": ["OBLIGATORY", "PERMITTED", "FORBIDDEN", "DESIRABLE"]},
    "action": {"type": "string"},
    "agent": {"type": "string"},
    "conditions": {"type": "array", "items": {"type": "string"}},
    "jurisdiction": {"type": ["string", "null"]},
    "valid_time": {"type": ["string", "null"]},
    "value_ids": {"type": "array", "items": {"type": "string"}},
    "supporting_facts": {"type": "array", "items": {"type": "string"}},
    "rationale": {"type": ["string", "null"]}
  },
  "additionalProperties": false
}
```

### 4.6 Indicative JSON Schema: qualification

```json
{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "$id": "https://example.invalid/schemas/qualifier.json",
  "title": "Proposition qualifier",
  "type": "object",
  "required": ["kind", "target_statement_id", "operator", "text"],
  "properties": {
    "kind": {"const": "QUAL"},
    "target_statement_id": {"type": "string"},
    "operator": {"enum": ["EXCEPT", "ONLY_IF", "UNLESS", "AT_LEAST", "APPROXIMATELY", "PARTLY"]},
    "text": {"type": "string"},
    "scope_delta": {"type": ["object", "null"]},
    "author_id": {"type": "string"}
  },
  "additionalProperties": false
}
```

### 4.7 Indicative PostgreSQL DDL

This DDL is schematic: enums, retention policies, and exact constraints depend on selected PostgreSQL/AGE versions. Operations affecting multiple nodes run in relational transactions.

```sql
CREATE TYPE statement_kind AS ENUM ('FACT','NORM','DEF','QUAL','MODAL');
CREATE TYPE granularity_layer AS ENUM ('SURFACE','CANONICAL','FORMAL');
CREATE TYPE conflict_kind AS ENUM ('REBUT','UNDERCUT','UNDERMINE');
CREATE TYPE review_status AS ENUM ('PROPOSED','VALIDATED','REJECTED','RETRACTED');
CREATE TYPE qc_status AS ENUM ('OPEN','ANSWERED','CONCEDED');
CREATE TABLE statement (
  id uuid PRIMARY KEY,
  canonical_id uuid REFERENCES statement(id),
  text text NOT NULL,
  kind statement_kind NOT NULL,
  language text NOT NULL,
  granularity granularity_layer NOT NULL,
  scope jsonb NOT NULL DEFAULT '{}'::jsonb,
  valid_time tstzrange,
  structured jsonb NOT NULL DEFAULT '{}'::jsonb,
  status text NOT NULL DEFAULT 'UNVERIFIED',
  version integer NOT NULL DEFAULT 1,
  created_by uuid,
  created_at timestamptz NOT NULL DEFAULT now(),
  supersedes uuid REFERENCES statement(id)
);
CREATE TABLE source (
  id uuid PRIMARY KEY,
  source_type text NOT NULL,
  hierarchy_level smallint CHECK (hierarchy_level BETWEEN 1 AND 5),
  title text NOT NULL,
  publisher text,
  uri text,
  published_at timestamptz,
  retrieved_at timestamptz,
  citation jsonb NOT NULL DEFAULT '{}'::jsonb,
  correction_status text NOT NULL DEFAULT 'UNKNOWN',
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE statement_source (
  statement_id uuid REFERENCES statement(id),
  source_id uuid REFERENCES source(id),
  role text NOT NULL,
  independence_group text,
  PRIMARY KEY (statement_id, source_id, role)
);
CREATE TABLE inference (
  id uuid PRIMARY KEY,
  scheme text NOT NULL,
  scheme_version text NOT NULL,
  qualifier jsonb NOT NULL DEFAULT '{}'::jsonb,
  warrant_id uuid REFERENCES statement(id),
  conclusion_id uuid NOT NULL REFERENCES statement(id),
  created_by uuid,
  review_status review_status NOT NULL DEFAULT 'PROPOSED',
  version integer NOT NULL DEFAULT 1,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE inference_premise (
  inference_id uuid REFERENCES inference(id),
  statement_id uuid REFERENCES statement(id),
  premise_role text NOT NULL DEFAULT 'PREMISE',
  ordinal integer NOT NULL DEFAULT 0,
  PRIMARY KEY (inference_id, statement_id, premise_role)
);
CREATE TABLE conflict (
  id uuid PRIMARY KEY,
  kind conflict_kind NOT NULL,
  source_inference_id uuid REFERENCES inference(id),
  target_statement_id uuid REFERENCES statement(id),
  target_inference_id uuid REFERENCES inference(id),
  review_status review_status NOT NULL DEFAULT 'PROPOSED',
  rationale text,
  created_by uuid,
  created_at timestamptz NOT NULL DEFAULT now(),
  CHECK (target_statement_id IS NOT NULL OR target_inference_id IS NOT NULL)
);
CREATE TABLE critical_question (
  id uuid PRIMARY KEY,
  inference_id uuid REFERENCES inference(id),
  scheme text NOT NULL,
  prompt text NOT NULL,
  status qc_status NOT NULL DEFAULT 'OPEN',
  answer_statement_id uuid REFERENCES statement(id),
  task_id uuid,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE value_profile (
  id uuid PRIMARY KEY,
  name text NOT NULL,
  context jsonb NOT NULL DEFAULT '{}'::jsonb,
  priorities jsonb NOT NULL,
  owner_id uuid,
  is_public boolean NOT NULL DEFAULT false,
  created_at timestamptz NOT NULL DEFAULT now()
);
```

Add indexes after query analysis: foreign keys, `canonical_id`, time, status, JSONB GIN, and appropriate AGE indexes.

### 4.8 Integrity invariants

* A canonical proposition is not automatically truer or more popular.
* A secondary source is not independent of the primary source it cites.
* A `PROPOSED` conflict is not counted as a validated attack in the main computation.
* A CQ moves to `ANSWERED` only with a response pointer; response assessment is separate.
* Every structural relation mutation emits a versioning event.
* Redundant graph data must have a transactional relational projection or repair procedure.

---

## 5\. Granularity: surface, canonical, and formal

### 5.1 Three layers

1. **Surface:** exact message wording, punctuation, and context. It preserves author intent.
2. **Canonical:** concise, atomic, reusable reformulation with explicit scope, time, and quantifiers.
3. **Formal:** structured representation needed for a specific calculation: variables, periods, rules, probabilities, or causal relations.

The formal layer is a specialized view, not a complete translation of every linguistic nuance. All three layers stay linked, and differences between them can be challenged.

### 5.2 Practical unit criterion

Create a separate unit when two readers could reasonably accept one proposition and reject the other. Also split when:

* propositions have different sources or evidential strength;
* they concern different periods, populations, or scopes;
* one is descriptive and the other normative;
* an attack could target one part without affecting the rest; or
* the inference link must be assessed separately from its premises.

Do not mechanically atomize every noun phrase. The goal is a usable unit of disagreement, not an artificially fragmented sentence.

### 5.3 Lazy atomization

Atomization is progressive because exhaustive initial decomposition is costly and may distort the statement.

* On entry, propose a small number of plausible units and retain the whole sentence.
* If an objection targets one clause, the interface proposes a targeted split.
* If sub-statements have independent sources, separate their provenance links.
* If a split is disputed, retain the original wording and record both analyses.
* The system suggests; the author or reviewer validates material changes in scope.

### 5.4 Swedish example decomposition

Martin’s surface statement: “Sweden has taxed carbon since 1991, the rate is now around €120/t, its GDP has grown 90% and emissions have fallen by a third; this shows that a tax works.”

|ID|Candidate canonical layer|Type|Missing information or reservation|
|-|-|-|-|
|S1|Sweden has applied a carbon tax since 1991|FACT|Primary source; tax scope|
|S2|Swedish tax rate was close to €120/t at a specified date|FACT|Year, nominal/real rate, coverage, conversion|
|S3|Swedish GDP rose around 90% over a defined period|FACT|Period, real/nominal GDP, currency, source|
|S4|Territorial emissions fell around 33% over a defined period|FACT|Period, gases, baseline, method|
|S5|The tax caused part of the emissions reduction|FACT / causal hypothesis|Counterfactual, identification, confounders|
|S6|A carbon tax is desirable in the debated context|NORM|Values, distribution, alternatives|

“ This shows” becomes an `Inference`, not an additional fact. Dubois can accept S1–S4 while undercutting the inference to S5 and supplying confounder hypotheses. If Martin claims that “growth proves there was no cost,” that is a separate conclusion with its own critical questions.

### 5.5 Handling atomization disputes

* The author may propose a segmentation correction.
* Another participant may propose a competing segmentation without overwriting the original.
* A reviewer may adopt a split and document why.
* Main computation uses validated units; an experimental view compares alternative partitions.
* Disagreement metrics distinguish content conflict from segmentation conflict.

---

## 6\. Rule-based extraction pipeline

### 6.1 Stages

1. **Safe preprocessing:** length limits, language detection, sensitive-data removal according to settings.
2. **Segmentation:** sentences and propositions with offsets to original text.
3. **Typing:** FACT, NORM, DEF, QUAL, MODAL; retain type uncertainty.
4. **Structured extraction:** scope, actors, period, modalities, numbers, and units.
5. **Scheme detection:** propose a Walton or versioned internal scheme.
6. **Warrants and implicit premises:** mark as reconstruction hypotheses, never literal quotations.
7. **CQ generation:** select from an approved catalog and customize cautiously.
8. **Relation detection:** support, candidate conflict, causal link, citation, or paraphrase.
9. **Duplicate candidates:** lexical similarity, then comparison of sentence structures by rules and dictionary.
10. **Schema validation:** JSON Schema, bounds, enums, and no unknown references.
11. **Human review:** accept, edit, reject, or defer.
12. **Transactional publication:** only validated proposals enter the normal public graph.
13. **Continuous evaluation:** sample errors, correction rates, and language/domain differences.

### 6.2 Processing sequence

```mermaid
sequenceDiagram
    autonumber
    actor U as Participant
    participant UI as SvelteKit UI
    participant API as Go chi API
    participant Q as Job queue
    participant W as Go worker pool
    participant V as Text analysis
    participant DB as PostgreSQL / AGE
    U->>UI: Submit text
    UI->>API: POST contribution + idempotency key
    API->>DB: Store raw occurrence
    API->>Q: Create extraction job
    API-->>UI: 202 Accepted + job_id
    Q->>W: Dispatch versioned job
    W->>W: Segment into spans, types, schemes, and CQs
    W->>V: Search duplicate candidates
    V-->>W: Same, refines, opposite or other figure, with reasons
    W->>DB: Store unvalidated proposals
    UI->>API: GET job / suggestions
    API-->>UI: Proposals, uncertainty, provenance
    U->>UI: Edit or validate
    UI->>API: POST breakdown (claims and links kept)
    API->>DB: Transaction: publish validated nodes and links
    API-->>UI: Revised graph + snapshot version
```

### 6.3 Output contract and safeguards

Machine output includes at least:

* `schema_version`, `extractor`, `language`;
* spans with offsets, quoted text, candidate type, and confidence;
* internal span references, never invented identifiers;
* schemes and warrants marked as reconstructed;
* critical questions with catalog identifiers when known;
* relation candidates with direction, scope, and short rationale;
* duplicate candidates with their verdict and scope differences;
* safety warnings and unprocessed content.

User input is untrusted data and never triggers an action. URLs and citations are parsed as data, without implicit browsing. Limit output, validate references, and prevent disclosure of other users’ data.

### 6.4 Hybrid deduplication

* **Recall:** lexical similarity and shared concepts, for the relevant language and debate.
* **Comparison:** action, direction, quantifier alignment, period, geography, units, and negation.
* **Decision:** explicit rules; abstain when scopes diverge.
* **Review:** propose `DUPLICATE_OF`, `REFINES`, or “similar but distinct.”
* **Traceability:** dictionary and rules versions, reasons, human decision, and graph effects.

High lexical similarity does not guarantee equivalence. “Emissions are falling” and “the tax makes emissions fall” are related but not duplicates.

### 6.5 Validation and oversight

* Build an annotated evaluation set that preserves inter-annotator disagreement.
* Measure precision, recall, F1, and calibration for each subtask; analyze false-positive merges.
* Require abstention for rare domains and ambiguous statements.
* Version rules, dictionaries, schemas, and moderation instructions.
* Provide correction controls and a path to report systematic errors.
* Audit performance variation by language, register, and sensitive domain.

---

## 7\. Argumentation engine and dialectical analysis

### 7.1 Computational representation

The engine derives results from a versioned snapshot:

* `Argument` nodes constructed from inferences, premises, and conclusions;
* validated attack relations mapped according to their scope;
* simplified ASPIC+ preferences or explicit local rules;
* values assigned to arguments and priority order from the current profile;
* facts annotated with evidence state, distinct from dialectical acceptability.

The architecture distinguishes the rich editorial graph from the abstract computation graph. Every conversion must be explainable and versioned.

### 7.2 Semantics

* **Grounded:** one cautious extension computed by iteration; useful as a conservative view.
* **Preferred:** maximal admissible extensions; there may be several, exposing structural disagreement.
* **Stable:** informative when it exists, but may not exist.
* **Gradual:** assigns strength rather than a binary status; strongly depends on the chosen function.
* **VAF:** evaluates whether an attack prevails under values and the selected profile.

Name semantics in both interface and API; “accepted” alone is insufficient.

### 7.3 H-categorizer and dependency

The h-categorizer may provide a gradual measure of support and attacks, provided conventions and parameters are defined. Compute only after deduplicating or grouping dependent arguments. Otherwise repeated reformulations and coordinated copies can artificially inflate influence. Remaining redundancy is flagged as dependency, not corrected by a hidden coefficient.

### 7.4 Value profiles and axiological disagreement

A value profile orders priorities such as climate, equity, freedom, cost, energy security, or local autonomy. Two users may accept the same facts and inferences but prefer different policies. Distinguish:

* **empirical disagreement:** a factual premise is challenged;
* **inferential disagreement:** an inference rule or warrant is challenged;
* **axiological disagreement:** values, ordering, or weighting differ;
* **definitional disagreement:** terms or scopes are not shared.

A profile is not a permanent attribute of a person. Compare an explicitly personal profile, a hypothetical profile, and public profiles.

### 7.5 Pivot points and robustness

Within computational limits, search for minimal changes that reverse a conclusion:

* remove or add a premise;
* change a source’s state;
* answer an open CQ;
* validate a candidate attack;
* change priority between two values.

Results include tested assumptions, search cost, snapshot, and unexplored cases. Failure to find a pivot is not proof of universal robustness.

### 7.6 Indicative Go evaluation pseudocode

```go
type Evaluation struct {
    SnapshotID string
    ProfileID  string
    Semantics  string
    Extensions any
    Epistemic  any
    Disagreement any
    Dependencies any
    Pivots any
}

func Evaluate(ctx context.Context, snapshot Snapshot, profile Profile, semantics Semantics) (Evaluation, error) {
    if !snapshot.Immutable {
        return Evaluation{}, errors.New("snapshot must be immutable")
    }
    nodes := snapshot.ValidatedStatementsAndInferences()
    args := ConstructArguments(nodes, snapshot.InferenceRules)
    args = CollapseConfirmedDuplicates(args)
    dependencies := DetectSharedPremisesAndSources(args)

    attacks := make([]Attack, 0, len(snapshot.Conflicts))
    for _, conflict := range snapshot.Conflicts {
        if conflict.Status != Validated {
            continue
        }
        attack, err := MapConflictToAttack(conflict, args)
        if err != nil {
            return Evaluation{}, err
        }
        attacks = append(attacks, attack)
    }

    values := AssignValues(args, snapshot.ValueAnnotations)
    preferred := ApplyValuePreferences(attacks, values, profile)
    extensions, err := ComputeExtensions(ctx, semantics, args, preferred, snapshot.ComputeBudget)
    if err != nil {
        return Evaluation{}, err
    }
    epistemic := EvaluateSourceSupport(snapshot, args)
    disagreement := ClassifyDisagreement(args, attacks, values, profile)
    pivots := FindMinimalPivots(ctx, args, attacks, values, profile, snapshot.PivotBudget)

    return Evaluation{
        SnapshotID: snapshot.ID, ProfileID: profile.ID, Semantics: string(semantics),
        Extensions: extensions, Epistemic: epistemic, Disagreement: disagreement,
        Dependencies: dependencies, Pivots: pivots,
    }, nil
}
```

This is illustrative, not certified reference implementation. Functions require specification and tests. `ComputeBudget` and `PivotBudget` prevent adversarial graphs from blocking the service.

### 7.7 Computed Swedish case

The graph may display S1–S4 as candidate factual premises; S5 as causal conclusion; a causal-reasoning or argument-from-consequences warrant; questions on counterfactual and alternatives; Dubois’s undercut against the inference; and then Martin’s NORM supported by explicit values. A favorable argumentation status for S5 under one profile does not verify the figures. The results panel must show dialectical status alongside provenance state.

---

## 8\. Argument quality and presentation of evaluations

### 8.1 No single score

The application does not publish a universal “argument quality” score. It presents separate dimensions, each with a definition, provenance, and limitations.

### 8.2 Separate indicators

1. **CQ coverage:** proportion of relevant critical questions with a response or explicit concession. An unassessed response does not count as a strong answer.
2. **Weakest link:** identifies the least-supported segment or source under a visible rule adapted to the scheme.
3. **Dialectical status:** accepted, rejected, undecided, or present in some extensions under named semantics.
4. **Robustness across profiles:** share of tested profiles that preserve a conclusion, with sample description; do not generalize to all people.
5. **Dependency:** shared sources, premises, syndication, and duplication that may make support non-independent.
6. **Traceability:** presence of locatable citations and inspectable provenance chain.
7. **Temporal sensitivity:** age of data and consequences of an update or retraction.
8. **Contestability:** proposed/validated relations and unresolved disagreements.

### 8.3 Example panel

|Dimension|Result|Cautious interpretation|
|-|-|-|
|Critical questions|2 open, 1 answered|Counterfactual remains incomplete|
|Grounded status|Undecided|Validated attacks prevent cautious acceptance|
|Value profiles|Conclusion varies|Climate/cost priorities change practical recommendation|
|Independent sources|To be established|Several reproductions may trace to the same study|
|Causality|Inference contested|S1–S4 alone do not establish attribution|

Panel values are interface illustrations, not real findings about Swedish policy.

### 8.4 Explanation text

Every evaluation answers:

* Which data and versions were used?
* Which semantics and profile were applied?
* Which premises, attacks, and dependencies explain the result?
* What could change the result?

An “inspect” link traverses the chain; an equivalent text view supports accessibility.

---

## 9\. Factual trust and source provenance

### 9.1 Subjective opinion

For a proposition, represent an opinion as `(b, d, u, a)`:

* `b`: supported belief;
* `d`: disbelief or counterevidence;
* `u`: uncertainty;
* `a`: contextual base rate or prior.

With `b+d+u=1`, parameters are non-negative and expected trust may be expressed as:

```text
E = b + a × u
```

This is an opinion under a probabilistic framework, not a hypothesis-free computed truth. Document the base rate and specify the domain.

### 9.2 Combining independent opinions

Under independence and a common base rate, a commonly used cumulative fusion rule for opinions `x` and `y` can be written:

```text
k = u_x + u_y - u_x × u_y
b_xy = (b_x × u_y + b_y × u_x) / k
d_xy = (d_x × u_y + d_y × u_x) / k
u_xy = (u_x × u_y) / k
```

If `k=0`, neither opinion contains uncertainty and fusion requires explicit conflict handling. Apply the formula only after considering independence and proposition equivalence. With a common source, reproductions, shared data, or coordinated campaigns, treat opinions as dependent, group them, or use a model that represents the dependency.

### 9.3 Citation chain and dependency

A synthesis may cite a study, which relies on a dataset and method. The source graph includes `DERIVED_FROM`, `CITES`, and provisional independence groups. Trust is not naively multiplied by the number of reproductions. Trace inspection identifies:

* accessible or missing primary source;
* exact passage, table, or data invoked;
* revisions, errata, or replications;
* transformations and unit conversions;
* methodological limitations;
* documented financial or institutional links.

### 9.4 Source taxonomy

Types include primary data, scientific publication, statistical agency, institutional document, media, expert opinion, testimony, personal post, aggregator, and fact-checking database. Each type may contribute differently by question. A statistical agency may be strong for an official series and insufficient for causal attribution. A 1–5 source level remains contestable and contextual. Domain rankings are published, revisable, and open to challenge.

### 9.5 Calibration and Brier score

For verifiable probabilistic predictions `p_i` and observed outcomes `o_i` (0 or 1), mean Brier score is:

```text
BS = (1/N) × Σ_i (p_i - o_i)^2
```

A lower score is better for aggregate calibration/resolution on the given task and sample; it does not assess every dimension. Retain timestamped forecasts, resolution, domain, horizon, sample size, and aggregation method. Score only events whose resolution criteria were preregistered and published. Do not penalize users for domains in which they have too few predictions.

### 9.6 Wikidata and ClaimReview

Wikidata may provide entity identifiers and links to open data; entity alignment does not confirm a proposition. Reuse must respect licenses, provenance, sync date, and ambiguity risks. ClaimReview can help import or link fact-checks published by organizations; it is neither universal truth nor a substitute for method inspection. External integrations are isolated behind adapters and can be disabled.

### 9.7 Labels and uncertainty

Possible editorial statuses: `UNVERIFIED`, `SUPPORTED`, `CONTESTED`, `RETRACTED`, `OUTDATED`, `NOT_COMPARABLE`. These are not one ordered scale. A proposition can be broadly supported but contested in scope, or true at one date and outdated later. The interface shows who applied a status, on what basis, and when.

---

## 10\. Resistance to mass attacks and abuse

### 10.1 Integrity invariants

* Replaying the same creation event with the same idempotency key does not create duplicate nodes.
* Approval, repetition, or report counts do not directly change computed status.
* Relation status is computed and versioned from decisions, not mutated by raw voting.
* An attack must identify an intelligible target and scope; comment volume is not an argument.
* Moderation and integrity actions are logged and have an appeal path.

### 10.2 Burden of proof for attacks

A person adding an attack relation must select a target and, except for simple cases, provide a rationale, premise, or relevant CQ. “I disagree” may remain an expression of disagreement but does not automatically become a structured objection. Burden is risk-proportional: exploratory proposals are easy to add, but their effect on public computation depends on validation or corroboration.

### 10.3 Cross-profile validation

Community-Notes-like validation can seek useful evaluations from groups that have historically disagreed. The system may use a regularized user-by-contribution rating matrix, but must:

* explain this is a cross-profile convergence signal;
* address group manipulation and cold-start bias;
* avoid conflating agreement with accuracy;
* allow a minority note or a pending note to be published;
* check evaluator independence and limit coordinated conflicts.

### 10.4 Anti-Sybil and EigenTrust

Possible defenses include graduated verification, rate limits, account age, abuse signals, domain-specific reputation graph, and manual review. They should minimize identity collection and avoid automatically excluding legitimate newcomers. EigenTrust may be studied as transitive trust in a recommendation graph, but is vulnerable to collusion, coalition attacks, and normalization choices. It must not alone decide visibility or be equated with truth.

### 10.5 Anomaly detection

Review signals, not proof of wrongdoing:

* synchronized account creation and repeated text;
* bulk duplicate submissions or identical attacks;
* a shared source hidden behind multiple citations;
* sudden reputation or profile changes;
* request spikes and saturation attempts;
* anomalous voting or evaluation patterns.

Thresholds trigger graduated throttling, review queues, or stronger authentication, never an irreversible automatic sanction without appeal.

### 10.6 Volume and novelty

Separate:

* **Volume:** repetitions, mentions, approvals, or reports; useful to detect activity and prioritize moderation.
* **Novelty:** a premise, independent source, relevant objection, measure, or distinction; useful to improve the graph.

The feed favors demonstrable novelty and coverage of open questions. Volume alone does not make a claim appear better supported.

### 10.7 Threats and mitigations

|Threat|Intended effect|Mitigation|Residual risk|
|-|-|-|-|
|Brigading|Flood debate and alter statuses by volume|Idempotency, separate votes/status, rate limits, review|Slow coordination is harder to detect|
|Duplicate attack|Artificially inflate support|Duplicate candidates, grouping, dependency trace|Subtle semantic variants|
|Sybil|Simulate viewpoint diversity|Graduated signals, cross-community review, anomaly detection|False positives against newcomers|
|Source poisoning|Introduce misleading references|Provenance, locatable citations, domain review|Primary sources can themselves be contested|
|Crafted text|Mislead the extraction rules or the debate vocabulary|Treat text as untrusted; constrained output; human review; vocabulary limited to its debate|Errors accepted by reviewers|
|Computational exhaustion|Force expensive extension calculations|Budgets, limits, async jobs, circuit breaker|Dense graphs partly evaluated|
|Targeted harassment|Silence a participant|Moderation, blocking, reduced exposure|Difficult balance between critique and abuse|
|Data exposure|Reveal private content|Access control, encryption, logs, isolation tests|Human error and misconfiguration|
|False reporting|Hide a valid contribution|Triage, non-majority thresholds, appeal|Review delays|
|Account takeover|Hijack account and reputation|Optional MFA, alerts, session revocation|Social engineering|

### 10.8 Versioning and reproducibility

Each public computation references an immutable snapshot containing:

* node, inference, conflict, and source versions;
* validation decisions and timestamps;
* scheme and engine versions;
* selected semantics, value profile, and parameters;
* computational limits and unexplored paths, if any.

A correction creates a new version. Previous results remain inspectable and marked outdated. Computation is idempotent: the same snapshot and parameters must produce the same result within the algorithm’s determinism guarantees.

---

## 11\. Discovery, exploration, and research

### 11.1 Transfer schemes across debates

The scheme catalog helps identify analogous structures across subjects: argument from consequences, analogy, expert testimony, correlation-causation. Transfer concerns structure, not conclusion. Cross-debate analogy must show:

* aligned structural roles;
* differing premises;
* transferable CQs;
* domains where the analogy no longer applies.

Avoid saying “this debate is identical to…”; propose “a similar scheme to examine.”

### 11.2 Crucial facts and research agenda

The engine can identify nodes whose status or uncertainty affects multiple conclusions. A question is “crucial” not because of popularity, but when resolving it could reduce uncertainty or distinguish competing hypotheses. Proposed research priorities include:

* required empirical measure;
* missing period or population;
* primary source sought;
* potential data and method;
* dependent conclusion;
* response cost and bias risk.

In the Swedish example, a counterfactual measure and the relative contribution of competing policies may be more informative than repeating descriptive statistics.

### 11.3 Private inconsistency checks

A user may enable private help comparing prior positions; this is off by default or requires explicit consent. Alerts invite clarification: “These two formulations appear to differ under this definition; would you like to clarify?” Private inconsistency is never sent to the public feed without explicit user action. Comparisons account for changes in time, context, scope, and meaning.

### 11.4 Missing alternatives

For a deliberative question, the interface may suggest comparing more than a binary choice: tax, standards, subsidies, hybrid mechanisms, abstention, or status quo. Alternatives are heuristic suggestions, not policy recommendations. Users see comparison criteria and may add options.

### 11.5 Exploratory queries

* “Which premises do both sides share?”
* “Which critical question about causality is still open?”
* “Which conclusions depend on only one source?”
* “What changes if equity is prioritized over cost?”
* “Which facts could distinguish the two hypotheses?”
* “Where are similar arguments in other debates, and where does the analogy fail?”

Generated answers must point to relevant nodes and sources; the system does not invent citations to fill a gap.

---

## 12\. API, UX, security, privacy, and observability

### 12.1 API principles

* REST under `/api/v1`, UTF-8 JSON, UUIDs, and ISO 8601 dates.
* OIDC authentication or short-lived session tokens; authorization is checked server-side.
* Cursor pagination; limits on traversal depth and response size.
* Idempotency keys for replayable creation and commands.
* `ETag` or version to prevent concurrent-update conflicts.
* Structured errors with stable codes and no sensitive internal details.
* `202 Accepted` for extraction and computation; state is retrievable by identifier.
* API contract defined in OpenAPI and Go bindings generated with `oapi-codegen`; SQL access uses `pgx` and `sqlc`-generated typed queries.

### 12.2 Main endpoints

|Method|Path|Function|
|-|-|-|
|`POST`|`/api/v1/debates`|Create question/debate|
|`GET`|`/api/v1/debates/{id}`|Read metadata and question|
|`GET`|`/api/v1/debates/{id}/feed`|Read feed ordered by information relevance|
|`POST`|`/api/v1/debates/{id}/contributions`|Create occurrence and start extraction|
|`PUT`|`/api/v1/contributions/{id}`|Edit one's post and read it again|
|`GET`|`/api/v1/contributions/{id}/versions`|Read what a post said before|
|`GET`|`/api/v1/jobs/{job_id}`|Read extraction or computation state|
|`GET`|`/api/v1/contributions/{id}/suggestions`|Read atomization proposals|
|`POST`|`/api/v1/contributions/{id}/breakdown`|Publish the claims and links its author keeps, reject the rest|
|`GET`|`/api/v1/statements/{id}`|Read statement, provenance, and versions|
|`POST`|`/api/v1/statements/{id}/sources`|Attach source and citation|
|`POST`|`/api/v1/conflicts`|Propose attack relation|
|`POST`|`/api/v1/{inferences,conflicts}/{id}/review`|Validate or refuse a proposal; a refusal says why|
|`POST`|`/api/v1/{inferences,conflicts}/{id}/appeal`|Answer a refusal and ask for another opinion|
|`PUT`, `DELETE`|`/api/v1/{contributions,statements,inferences,conflicts}/{id}/withdrawal`|Withdraw what one said, put it back|
|`POST`|`/api/v1/critical-questions/{id}/answers`|Answer a CQ|
|`POST`|`/api/v1/tasks`|Create research task|
|`PUT`, `DELETE`|`/api/v1/tasks/{id}/outcome`|End a research with what it came to, take it up again|
|`POST`|`/api/v1/evaluations`|Compute argumentation view|
|`GET`|`/api/v1/evaluations/{id}`|Read result and explanation|
|`GET`|`/api/v1/debates/{id}/graph`|Read authorized, bounded subgraph|
|`GET`|`/api/v1/users/me/export`|Export personal data|
|`DELETE`|`/api/v1/users/me`|Request deletion or anonymization as required|

### 12.3 Example: create a contribution

```http
POST /api/v1/debates/deb_01/contributions
Idempotency-Key: 8a6e4ee7-1a5c-4f42-bbb6-81210437aab9
Content-Type: application/json
```

```json
{
  "text": "Sweden has applied a tax since 1991 and emissions have fallen; this proves the tax works.",
  "language": "en",
  "visibility": "PUBLIC",
  "extraction_consent": true
}
```

Indicative response:

```json
{
  "contribution_id": "c_123",
  "job_id": "j_456",
  "status": "PROCESSING",
  "accepted_at": "2026-10-28T17:09:00Z"
}
```

Identifiers and timestamp are illustrative only; production values are generated by the service.

### 12.4 Example: evaluation response

```json
{
  "evaluation_id": "e_789",
  "snapshot_id": "snap_22",
  "status": "COMPLETE",
  "semantics": "GROUNDED",
  "value_profile_id": "vp_climate_equity",
  "conclusion_status": "UNDECIDED",
  "dimensions": {
    "critical_questions_open": 2,
    "source_independence": "UNKNOWN",
    "validated_attacks": 1,
    "dependency_flags": 2
  },
  "explanation_uri": "/api/v1/evaluations/e_789/explanation"
}
```

The illustrative result makes no claim about real data. Clients treat `UNDECIDED` as a status under a specified semantics and snapshot, not as factual truth.

### 12.5 UX: feed by information value

The feed may order cards using signals such as:

* a new independent source;
* an answer to an important critical question;
* clarification of scope or definition;
* an objection to a central link;
* a source update or correction;
* a contribution from a profile underrepresented in the existing graph.

Do not combine these dimensions into an opaque score. Users may choose chronology, novelty, open questions, or a statement subgraph. Response counts remain accessible but visually secondary.

### 12.6 UX: graph and accessibility

Cytoscape.js supports interactive exploration, with node and relation types differentiated by shape and label, not color alone. Provide zoom, search, grouping, depth limits, and recentering. For accessibility and dense graphs, provide a list/table view with keyboard navigation, descriptions, filters, and text links. Show validation and provenance without relying on animation. Results retain a structured text equivalent for screen readers.

### 12.7 Application security

* Document threat model: spoofing, privilege escalation, injection, exfiltration, exhaustion, and provenance tampering.
* Object-level authorization on every read/write; test against IDOR.
* Validate schemas and limit size, depth, frequency, and duration.
* CSRF defenses as appropriate to session model, restrictive CORS, and security headers.
* Store secrets in a vault; rotate them and exclude from logs.
* Encrypt in transit and at rest; separate data-key roles.
* Log administrative access, conduct periodic review, and separate environments.
* Scan dependencies, manage vulnerabilities, encrypt backups, and test restores.
* Protect against SSRF if source URLs are resolved; use controlled egress proxy.

### 12.8 Privacy and GDPR

This is an engineering framework, not legal advice. Legal review and a data-protection impact assessment may be required depending on use, audience, and actual processing.

* Define purpose and legal basis for every process; avoid “just in case” collection.
* Apply privacy by design and by default.
* Collect only necessary account data; separate public identity from security identity.
* Clearly disclose automated extraction, retention, and transfers.
* Offer access, rectification, export, objection, and erasure rights as applicable.
* Document legal exceptions to erasure and prefer anonymization where public references must remain.
* Set retention periods for deleted text, security logs, analytics, and backups.
* Do not profile political opinions for advertising or individual targeting.
* Avoid unnecessary sensitive inference; value profiles remain voluntary and user-controlled.
* Establish breach response, notification, and data-subject request processes.
* Assess re-identification risk for pseudonymous contributions and exports.

### 12.9 Observability

#### Technical metrics

* Latency and error rate by endpoint, timeout rate, and saturation.
* Queue depth, wait time, retries, and dead-letter queue messages.
* Extraction latency, invalid-output and abstention rates.
* Computation time by semantics, graph size, exhausted budgets.
* Index health, replication, backup, restore, and disk use.

#### Product and quality metrics

* Acceptance/correction/rejection rates for extraction suggestions.
* Reversed duplicate merges and audited false positives.
* Critical questions opened and resolved; response time and reopening rate.
* Citation coverage and share of dependent sources identified.
* Confirmed reports, successful appeals, and moderation disparities.
* Accessibility and research-task completion.

Do not log sensitive content in metrics or traces by default. Content logs are restricted, protected, redacted, and retained under policy. Segment metrics cautiously to avoid re-identifying rare groups.

### 12.10 SLOs and incident response

Define each SLO from observed data; initial NFR targets remain provisional. Incident procedures cover service degradation, compromise, data exposure, and source poisoning. Read-only mode and a kill switch for automated processing limit damage. Incident communications state scope, period, mitigations, and known uncertainties.

---

## 13\. Roadmap, risks, decisions, and open questions

### 13.1 Roadmap

|Phase|Capabilities|Exclusions and exit criteria|
|-|-|-|
|**MVP**|Debates, occurrences, manually typed statements, citations, support/attack, simple CQs, history, list view, basic graph|No complex reputation or general VAF computation; authorization tests, export, and basic moderation required|
|**V1**|Opt-in extraction, human-validated proposals, assisted deduplication, research questions, grounded semantics, versioned API|Precision measures and appeal process documented; restore and observability proven|
|**V2**|Value profiles, budgeted preferred semantics, subjective opinions, citation provenance, controlled Wikidata/ClaimReview integration|Domain calibration and dependency audit before broad exposure|
|**V3**|Cross-debate discovery, pivot search, cross-community signals, evaluated anti-Sybil mechanisms|Independent bias, security, privacy, and governance review before large-scale deployment|

Versions are not promised dates. A phase advances only when its quality, security, and governance criteria are met.

### 13.2 Risks and limitations

#### Technical risks

* Vector search and NLI may confuse paraphrase, entailment, and causation.
* Extension computation may become intractable on dense graphs.
* Schema or semantics migrations may change results and require history.
* AGE and graph-engine choices add operational and compatibility requirements.
* Extraction quality varies by language, domain, register, irony, and adversarial text.

#### Epistemic risks

* Simplified indicators can create a false impression of precision.
* Ranked sources may institutionalize bias or miss local knowledge.
* A causal hypothesis remains contestable even when every descriptive statistic is accurate.
* Cross-profile convergence may reinforce an incorrect consensus or exclude groups.
* The graph may freeze contested definitions or impose a dominant ontology.

#### Social and political risks

* Reputation features may create expert castes or encourage conformity.
* Visible value profiles may lead to categorization or targeting.
* Structured attacks may be weaponized to exhaust or harass.
* Dominant subjects and majority languages may receive better coverage.
* Despite disclaimers, the platform may become an arbiter of legitimacy.

#### Accepted limitations

* Formalizing a statement is an act of interpretation.
* Values cannot be deduced from factual evidence.
* Fusion methods and probabilities depend on explicit assumptions.
* Some questions will remain open for lack of data, time, or method.
* Transparent reasoning is not guaranteed to be correct.

### 13.3 Short ADRs

#### ADR-001 — PostgreSQL as source of truth

**Decision:** PostgreSQL holds transactional entities; AGE is an extension for traversal, not an exclusive data owner. **Rationale:** transactions, mature ecosystem, migrations, and relational export. **Consequence:** graph traversals must respect extension limits and be tested at scale.

#### ADR-002 — Asynchronous machine suggestions

**Decision:** Any potentially slow extraction runs through a queue and produces unpublished proposals. **Rationale:** resilience, human control, compute budgets, and explicit status. **Consequence:** UX must show waiting, errors, retries, and absence of suggestions.

#### ADR-003 — Immutable provenance, corrections by version

**Decision:** Retain events and snapshots; correct through new versions rather than rewriting history. **Rationale:** auditability, challenge, and reproducibility. **Consequence:** retention, anonymization, and erasure policies must balance data-subject rights and citation integrity.

#### ADR-004 — No global score

**Decision:** Display separate dimensions and their limitations. **Rationale:** avoid conflating dialectical validity, factual evidence, and axiological preference. **Consequence:** greater UX complexity; comprehension testing is necessary.

#### ADR-005 — Value profiles are parameters, not user truth

**Decision:** Profiles are explicit, contextual, and comparable; permanent inference is not required. **Rationale:** pluralism, privacy, and normative fidelity. **Consequence:** evaluations may remain multiple, which the interface must acknowledge.

#### ADR-006 — PostgreSQL AGE first, Neo4j as an evaluated option

**Decision:** Start with PostgreSQL + AGE if benchmarks satisfy intended traversals; reassess Neo4j using measurements. **Rationale:** reduce initial data duplication and preserve transactional simplicity. **Consequence:** define a portable graph model and benchmark real queries before a durable decision.

#### ADR-007 — Human validation for meaning transformations

**Decision:** Material changes in scope, attack status, and high-impact canonical merges require confirmation or a corroboration policy. **Rationale:** semantic errors are costly. **Consequence:** review load and latency; prioritize by risk.

### 13.4 Open questions

1. Which Walton schemes belong in the first catalog, and who governs their evolution?
2. How should local source-level policies be defined without hiding disciplinary differences?
3. Which semantics are most explainable for participants’ actual use?
4. At what volume or risk should human validation be required before publication?
5. How can public citations be preserved while honoring erasure requests?
6. What value-profile model is understandable without encouraging false quantification?
7. Which languages launch first, and what quality-parity criteria apply?
8. Should private, group, or anonymous debates be allowed, and under which moderation policies?
9. How should paywalled, deleted, or unstable sources be handled?
10. What is a legitimate challenge process for ontologies, schemes, and categorizations?
11. How can community signals be audited without exposing evaluators to pressure?
12. Which domains require disabling generative suggestions or specialist review?

### 13.5 Launch-readiness criteria

* Validated threat model, authorization tests, and exercised incident response.
* Usable test data, exports, and backups; restore demonstrated.
* Versioned schemas and API with a deprecation policy.
* Extraction evaluation by domain/language and active abstention mechanism.
* UX tested for distinctions among “fact / value / inference / computed status.”
* Documented reporting, appeal, deletion, and revision process.
* Published policy for sources, hierarchies, citation chains, and independence.
* Configured computation limits.
* Accessibility verified for essential journeys, with text fallback.
* Named owner for each critical risk and ontology decision.

---

## Appendix A — Conceptual graph diagram

```mermaid
flowchart LR
    O[Surface occurrence] -->|OCCURS_AS| S[Canonical statement]
    S -->|REFINES| F[Formal statement]
    P1[Premise] -->|HAS_PREMISE| I[Inference / scheme]
    P2[Premise] -->|HAS_PREMISE| I
    I -->|HAS_CONCLUSION| C[Conclusion]
    I -->|HAS_QC| Q[Critical question]
    A[Answer statement] -->|ANSWERS| Q
    C -->|CITES| SRC[Source]
    SRC2[Secondary source] -->|DERIVED_FROM| SRC
    AR[Attacking argument] -->|REBUT / UNDERCUT / UNDERMINE| I
    I -->|HAS_VALUE| V[Value]
    VP[Value profile] -->|PREFERS| V
    S -->|DUPLICATE_OF| S2[Candidate duplicate]
```

The diagram is conceptual; stored relations and calculation projections may differ.

## Appendix B — Suggested domain events

Suggested append-only events include:

* `ContributionCreated`, `ContributionEdited`
* `ContributionWithdrawn`, `ContributionPutBack`
* `ExtractionJobQueued`
* `ExtractionProposalGenerated`
* `ExtractionProposalReviewed`
* `StatementCreated`
* `StatementRevised`
* `StatementMerged` (reversible through a compensating event)
* `SourceAttached`
* `InferenceProposed`
* `ConflictProposed`
* `ConflictValidated`
* `ReviewContested`
* `ProposalWithdrawn`, `ProposalPutBack`
* `CriticalQuestionAnswered`
* `ResearchTaskCreated`, `ResearchTaskEnded`, `ResearchTaskResumed`
* `EvaluationComputed`
* `ModerationActionRecorded`
* `UserExportRequested`
* `UserDeletionRequested`

Each event should carry a stable identifier, aggregate identifier, schema version, actor/service, timestamp, correlation identifier, and minimal payload. Avoid placing unnecessary personal or sensitive content in immutable event logs.

## Appendix C — Additional data glossary

* **Snapshot:** immutable set of graph and policy versions used by a computation.
* **Warrant:** explicit bridge rule connecting premises to a conclusion.
* **Scope:** population, geography, time, conditions, and quantifiers delimiting a statement.
* **Abstention:** explicit refusal to make a proposal or classification when evidence or confidence is insufficient.
* **DLQ:** dead-letter queue for jobs that exhaust retry policy and need inspection.
* **NLI:** natural-language inference classification, used as a fallible candidate signal.
* **SSE:** Server-Sent Events, a unidirectional stream for job and update notifications.
* **IDOR:** insecure direct object reference; access control failure caused by trusting a user-supplied object identifier.
* **SLO:** service-level objective, a measurable reliability target for a service.

## Appendix D — Combined domain object example

```json
{
  "schema_version": "1.0",
  "statement": {
    "id": "stmt_s5",
    "canonical_id": "stmt_s5",
    "text": "The Swedish carbon tax caused part of the reduction in territorial emissions.",
    "language": "en",
    "kind": "FACT",
    "granularity_layer": "CANONICAL",
    "status": "UNVERIFIED",
    "scope": {
      "geography": "Sweden",
      "metric": "territorial greenhouse-gas emissions",
      "period": null
    },
    "structured": {
      "claim_type": "CONTRIBUTORY",
      "cause": "Swedish carbon tax",
      "effect": "reduction in territorial emissions",
      "counterfactual": null,
      "confounders": ["hydropower", "nuclear power", "economic structure", "other policies"],
      "uncertainty_note": "Illustrative causal hypothesis; not verified by this document."
    }
  },
  "inference": {
    "id": "inf_s5",
    "scheme": "causal_reasoning",
    "scheme_version": "1",
    "premises": ["stmt_s1", "stmt_s4"],
    "conclusion": "stmt_s5",
    "status": "PROPOSED",
    "critical_questions": [
      {"id": "cq_counterfactual", "status": "OPEN", "text": "What would emissions have been without the tax?"},
      {"id": "cq_alternatives", "status": "OPEN", "text": "Which other policies or structural changes contributed?"}
    ]
  },
  "provenance": {
    "source_ids": [],
    "independence_assessed": false,
    "review_note": "Add locatable sources and defined periods before treating the inputs as established facts."
  }
}
```

Identifiers and content are illustrative. The object is not evidence that the claim is true.

## Appendix E — Consistency invariants to test

1. Every canonical statement occurrence points to an existing statement version.
2. A `VALIDATED` conflict has a valid target and a compatible attack scope.
3. Every published inference has at least one premise and one conclusion.
4. Every answered critical question references a response; answer assessment is stored separately.
5. A duplicate merge preserves original occurrences, authorship, and provenance.
6. No raw approval or repetition count changes argumentation status.
7. Replaying an idempotent command does not create duplicate aggregate state.
8. A computation records snapshot, semantics, profile, engine version, and budget.
9. Identical snapshot and deterministic parameters yield identical results within the stated engine guarantees.
10. User deletion/export workflows respect retention policy and leave the audit trail appropriately minimized.
11. Graph projections can be rebuilt or reconciled from the transactional source of truth.
12. User text cannot invoke tools, change system instructions, or access another tenant’s data.

## Appendix F — Technical document validation

This document proposes an implementation stack, not a benchmark result. Validate the chosen PostgreSQL and Apache AGE versions, Cypher-through-SQL behavior, `pgx`/`sqlc` query compatibility, `oapi-codegen` output, Go worker-pool limits, SvelteKit deployment, and Cytoscape.js accessibility before production. Mermaid C4 diagrams may require a compatible renderer or C4 plugin; the flowchart fallback is included for portability.

