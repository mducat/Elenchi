# Elenchi roadmap

Features beyond the current MVP, grouped by theme. Effort: **S** ≈ a day, **M** ≈ a few
days, **L** ≈ a week or more. Section references point to `docs/ARCHITECTURE.md`.

Status legend: ✅ done · 🚧 in progress · ⬜ not started

## Next: the debate itself

What a run through a whole debate showed to be missing first.

| | Step | Notes |
|---|---|---|
| ✅ | **Start from the question** | A debate lists its possible answers. Every claim is linked to one of them, for or against, and the overview and the main claims start there. |
| ✅ | **Defining the concepts** | A debate lists the words its question turns on, each with competing definitions that can be accepted, contested and followed to what they imply. A new debate starts there, and goes on to the arguments when people decide to. A disagreement whose two sides take a word in different senses is pointed out. |
| ✅ | **Making the question clearer** | The question and the possible answers can be reworded as the debate goes. The former words stay, and each argument tells which ones it was about. Others, and the moderator of agents, propose. |
| ✅ | **Replying** | "Reply" on a post or a claim, so that the analysis knows what a text answers instead of guessing it; a breakdown validated in one click. |
| ✅ | **Correcting oneself** | Edit or withdraw one's post, claim, argument or objection, with its history; a refusal gives its reason and can be reviewed by somebody else. |
| ✅ | **One point at a time** | A debate opens on a few points, each with the views that it opposes. One takes a view or adds one, then writes as in a chat; the message is among the arguments at once. What is new since the last visit comes first. |
| ⬜ | A trial with three to five people | On a real subject, to see where they get stuck. Put off: they need to reach the application first. |
| ✅ | **Concluding** | A debate is closed on a dated synthesis that reads like an article: what is agreed, disputed, missing. It is then only read, until somebody reopens it to add something new. The synthesis of a public debate can be saved as a page to send or to put online. |

## Needed before real users

| | Feature | Effort | Notes |
|---|---|---|---|
| ✅ | **Real login (OIDC)** | M | Replace the dev header with Google/GitHub/Keycloak sign-in, sessions, logout. Blocks any public exposure. |
| ✅ | **Moderation tools** | M | Triage queue for reports, actions (hide, warn, suspend), appeals, audit view (F-11). |
| ✅ | **Reviewer roles and review policy** | S–M | Who may validate inferences/objections; when several reviewers are needed (ADR-007, open question 4). |
| ✅ | **Notifications** | M | "Your argument was objected to", "your question was answered", "a proposal awaits review". |
| ✅ | **Frontend tests and CI** | S–M | Playwright journeys (`frontend/e2e`) against the real API and database, for every change. |

## Making arguments better

| | Feature | Effort | Notes |
|---|---|---|---|
| ✅ | **Assessing answers to critical questions** | S–M | Peers judge whether an answer settles the question; feeds "CQ coverage" (§8.2). |
| ⬜ | Splitting a claim when it is objected to | M | Targeted split when an objection hits part of a statement (§5.3, F-15). |
| ⬜ | Competing breakdowns | M | Alternative segmentation of someone's post without overwriting it (§5.5). |
| ⬜ | Smarter duplicate detection | M | A wider dictionary of meanings for the [analysis module](modules/analysis.md), and other languages (§6.4). |
| 🚧 | **Source helpers** | M | A DOI fills in the source from Crossref, and a publication retracted by then is flagged and not counted. Left: other registries, web pages (SSRF), citation chains, retractions that come later (§9.3, §12.7). |
| ⬜ | Structured facts in the UI | S–M | Forms for figures and causal claims using the existing JSON Schemas. |

## Analysis and understanding

| | Feature | Effort | Notes |
|---|---|---|---|
| ✅ | **Trust indicator per statement** | M | Sources fused by subjective logic: support / uncertainty / against, dependent sources counted once (§9). |
| ✅ | **Value-profile comparison** | M | The same debate under two value orderings, the claims that change first (F-14, §7.4). |
| ✅ | **Pivot search beyond one change** | M–L | Minimal sets of up to three moves (objections, arguments, questions, value swaps) that change a claim (§7.5). |
| ✅ | **Crucial questions** (research agenda next) | M | Rank open questions by dependent conclusions; turn them into tasks, which anybody can end by saying what was found (§11.2). |
| ✅ | **Plain-language debate summary** | M | State of the debate — agreed, disputed (and why), missing — every sentence linked to its nodes, nothing invented (§11.5). |
| ✅ | **Accepted arguments in one view** | M | "I accept" on a claim or on an argument with its claims; `/accepted` gathers them by debate, and says what was reworded or withdrawn since. Only the person sees it. |
| ✅ | **Coherent sets of starting points** | M | On `/accepted`, for the person alone: the accepted claims that no accepted argument supports ("axioms"), the objections between two things they accept, which they settle, and the largest sets without any, which they can name. |
| ✅ | **The sets other people accept** | M | Each person chooses, one named set at a time, what others see: `/debates/{id}/positions` sets it against what the reader accepts (in common, opposed, not accepted). Private by default. |

## Discovery and community

| | Feature | Effort | Notes |
|---|---|---|---|
| ✅ | **Information-value feed** | M | `/discover`: new independent sources, answers, objections to key points, clarifications — kinds take turns, no score (§12.5). |
| ✅ | **Search across debates** | S–M | Debates and claims, accent-insensitive with fuzzy matching; "appears in…"; Ctrl/⌘ K. |
| 🚧 | **Reusing claims across debates** | M | A claim leads to the other debates that have it too and to what they made of it, so does the synthesis, and two claims can be linked by hand. A question close to one already asked is signalled. Sources and history of linked claims are not shared yet. |
| ✅ | **Themes** | S | Up to three per debate, from a fixed list in both languages, chosen by whoever opens it. The home page lists the debates of one theme. |
| ⬜ | Similar reasoning elsewhere | L | Analogous schemes across debates and where the analogy breaks (§11.1). |
| ✅ | **Profiles and per-domain reputation** | M | How someone's work was received, per task and kind of claim, judged by others only (§4.1, §10.4). |
| 🚧 | Private consistency check | M | Hints about one's own conflicting positions (§11.3): within a debate, from the objections made there (`/accepted`). Not yet across debates, nor for contradictions nobody pointed out. |

## Abuse resistance

| | Feature | Effort | Notes |
|---|---|---|---|
| ✅ | **Anomaly signals** | M | Five review signals for platform moderators, dismissable with a reason; nothing automatic (§10.5). |
| ⬜ | Cross-viewpoint validation | L | Community-Notes-style weighting across groups that usually disagree (§10.3). |
| ⬜ | Reporting any text | S | Posts and claims are reported from the interface. The reason of an objection is so only through the API, and that of a refusal not at all. |

## Platform

| | Feature | Effort | Notes |
|---|---|---|---|
| ✅ | **Live updates** | S–M | Database NOTIFY triggers → event stream per debate; the page refreshes, the graph offers the update (`docs/PLATFORM.md`). |
| ✅ | **Graph database projection and benchmarks** | M | AGE projection kept fresh by the worker; SQL vs Cypher benchmark — SQL stays the engine (`docs/GRAPH_BENCHMARK.md`). |
| ✅ | **Metrics and tracing** | M | Prometheus `/metrics` (API and worker), admin Metrics tab, W3C trace ids across API, jobs, worker and events. |
| ✅ | **Export and interoperability** | S–M | AIF (AIFdb JSON) and JSON-LD export; ClaimReview import as a fact-check source. |
| ✅ | **Access for language models** | M | A person gives a key to a model of theirs, on `/llm`. It reads the public debates and proposes claims for the gaps: answers, reasons, objections, replies, critical questions. People add them or not. The application itself still calls no model. |
| ✅ | **Settings** | M | Per debate: who concludes, reopens and chooses the themes, what it takes to merge two claims, what language models may propose. Per person: accepting what one writes, which objections count, showing named groups, long lists, notifications. |
| ✅ | **Debates of language models** | M | Whoever opens a debate says who takes part: people, people helped by models, or models only. In the last case what models write is published at once, under their name, and counts without a review; people read, until the debate is opened to them. |
| ✅ | **Agents that take turns** | M | In a debate of models, three agents: for an answer, against it, and a moderator who gives the directions to explore, asks for what is missing and sums up. They answer what waits before they open new points, grant what they hold too, and read the branches they choose. The server gives the turns and stops them at a limit; `scripts/agents.py` wakes each agent, through Claude Code, on the machine of who asked. |
| ✅ | **Real cases checked online** | M | Agents cite cases from memory, and some are wrong. Before the moderator speaks and before the last words, one more agent that takes no side looks up those just cited: confirmed, contradicted or not found, with the page that it opened. The side concerned answers, others can object, and whoever runs the debate can contest it. A setting limits how many, or turns it off. |
| ✅ | **A debate that starts from facts** | M | Agents reasoned well without ever saying how big the problem was or what was done already. Before the first turn, one that takes no side looks up online where things stand: scale, what is in force, what was tried and what came of it, costs, debated figures; or known positions, when no figure bears on the question. Ten facts at most, not all from one source, each with a page that was opened and that has its figures, and what limits it; what was not found is said. It is told the question only, not the answers. Every side starts from the same facts and can contest one. A setting turns it off, and a private debate never has any. |
| ✅ | **Agents started from the site** | M | A connector (`scripts/connector.py`, or its line in the launcher) stays open on somebody's computer, linked once to their account. As long as it is open, a button in the debate runs the agents there, one exchange at a time, and resumes one that stopped. The command to paste stays for when it is closed. |
| ✅ | **Any model, on any computer** | M | The connector is downloaded from the site and runs on Windows, macOS and Linux. Besides Claude Code, agents speak with Anthropic, OpenAI, Gemini, Mistral, OpenRouter, any service compatible with OpenAI, or a local model through Ollama. Keys stay on the computer, and an exchange stops at a token limit. Only Claude models look facts up online. Tried with imitations of these services only |
| ✅ | **Two debates side by side** | M | Two debates of agents on the same question: the agreements, disagreements, answers, real cases and measures found in both, and those of one alone. An agent matches them in two readings, on demand and with its cost told first; what the two readings do not agree on is shown as unsure, always with the original sentences, and whoever asked can correct it. Both debates often come from the same model, so what comes back is no proof. |
| ✅ | **Theses that go on by steps** | M | In a debate of models, a side answers an objection by taking its own thesis a step further, worded again and granting something if need be, instead of objecting to the objection. The objection then no longer counts against it. The Arguments tab reads each thesis from its start to now; the graph view shows two theses face to face. Nothing says for or against, so that more than two camps can come. |
| ✅ | **More than two camps** | M | In a debate of models, two or three camps at first, four at most, instead of one agent for and one against, each defending a possible answer. They are read two at a time; a table shows what sets them apart, as it was after any turn, with what each granted over time, in the words of then. When nobody holds a position that the debate leaves open, the moderator proposes one more camp, which waits until a person has it join. A thesis that took five steps is not objected to any more. |
| ✅ | **Sub-questions** | M | From a debate of models, a person opens a narrower question that it turns on, proposed by its moderator or written by them. It is a short debate of its own, where the camps chosen come with their answer to that question, two that agree speaking with one voice, and what was granted above is not argued again. When a person asks, each camp says in one turn what the sub-questions change for it, then the moderator sums up again. If it was let when the agents were started, the moderator also opens one by itself during the debate, once, when its answer would change much: the debate waits for it, then goes on with what it came to: its summary, what the camps granted there, and the real cases given. The agents of a sub-question read the debate that it comes from. One level only. |
| ✅ | **Speaking for a side oneself** | M | In a debate of models, whoever started the exchange can hold one of its sides instead of an agent, from the start, for a camp that joins, or at any time, and give it back. When their turn comes, the agents wait and no model is called; the page shows what is said against them and what the moderator asks. All that they answer is published together, and marked as written by a person. On a connector, other exchanges can run meanwhile. |
| ⬜ | Sources proposed by language models | S–M | Left out: they invent some. Needs a check that the document exists and says so. |
| ✅ | **Private or group debates** | M | Groups with invitation codes, public or private debates, group moderators (open question 8). |
| ✅ | Internationalisation | M | French UI done (interface, overview, scheme catalog and critical questions); next: per-language extraction quality (open question 7). |

## Prototype: focus mode (direction change)

After nine rounds of features the product reads like a research instrument: a lot of text,
the formal machinery in view, much asked of people and little given back quickly. Focus
mode (`/debates/{id}/focus`, "Help move it forward" on a debate) tests another loop:

- **One card at a time**, the most consequential first: a weak spot (open critical
  question), a step or an objection to check, a fact others rest on that has no source, an
  answer to judge. Checks near a main claim come first — until someone checks them they
  count for nothing.
- **One small action** per card: a sentence, a source title, or one button.
- **Immediate, visible effect**: the main claims are shapes at the top (● stands, ◆ falls,
  ○ open); after each action the page says what moved ("Main claim … now falls"), or how
  the evidence changed ("No source yet → Supported by its sources").
- The vocabulary stays behind the cards: no scheme names, semantics or review states.
- **Connected to the debate**: an answer is posted in the discussion, linked to the claim
  it states, and the post shows which question it answers and on which claim; every result
  links to its place on the map (`/debates/{id}/graph?select=<node>`) or in the discussion
  (`#c-<post>`), and the end of a session recaps what was done, with those links.
- **A fixed deck**: dealt once and worked through (the count goes down card by card); cards
  that stop making sense meanwhile drop out, new work is offered at the end.

Backend: `GET /debates/{id}/standing` (grounded status of every claim, main claims). Catalog
critical questions no longer use placeholder letters ("Is E an expert in the field that A is
in?" → "Is the expert competent in the field of this claim?"), in both languages.

To learn next, with a few real people: do they finish a deck, come back, and understand what
changed? If yes, the rest of the interface can be simplified around this loop.

## Done in the latest round

1. **What would change a claim** — the Analysis tab's third mode (also reachable from a
   claim's card in the graph) lists the smallest sets of moves — an objection refuted or
   upheld, an argument accepted or rejected, a critical question conceded, two adjacent
   values swapped — that would change the claim's status. Only moves that can reach the
   claim are considered; sets are minimal (no superset of a found set is reported); the
   search is bounded (candidates, combinations, time) and says when it stopped early.
2. **Discover** — a cross-debate feed of what adds information: a first or independent
   source, an answered critical question (main claims flagged), a validated objection to a
   reasoning step or to a claim others rest on, a reworded claim or new definition. Filter
   by kind; "mixed" order lets the kinds take turns, "newest" is chronological; each card
   says why it is there. Limited to debates the reader can see, hidden text excluded.
3. **Profiles** — `/users/{handle}`: contributions in debates the reader can see, and how the
   person's arguments, objections, answers, sources and reviews were received, per kind of
   claim (facts, norms, definitions). Only judgements by someone else count. No total, no
   ranking. Author names in discussions link to profiles; "My profile" in the account menu.
4. **Anomaly signals** — a *Signals* tab for platform moderators: the same text from
   several accounts, three or more accounts objecting to the same point within an hour,
   accounts created together then active in the same debate, one document cited as several
   independent sources on a claim, two accounts validating each other's proposals. A
   moderator can dismiss a pattern with a reason (stored, migration 0009); nothing is
   sanctioned automatically.

Also: the browser suite gained two journeys (what-if, discover/profile/signals).

Natural follow-ups: what-if moves on sources (a source retracted, an independent one
added); signals for evaluation patterns and request spikes; per-domain reputation by topic
once debates carry topics; letting people contest a count on their profile.

## Done one round ago

1. **Frontend tests and CI** — Playwright journeys in `frontend/e2e`: choosing a handle,
   opening a debate and posting; switching language; a private group debate hidden from an
   outsider (page and search) until they join with the code; a report handled by a
   moderator; live updates; the graph view; search with Ctrl+K. A new CI job starts
   PostgreSQL, the API (development auth, CI only) and the worker, builds the app and runs
   them (`npm run test:e2e`, report uploaded on failure).
2. **Search across debates** — `GET /search`: debates and claims (current versions, hidden
   text excluded) by substring or trigram similarity, only within debates the reader may
   see; each claim lists the debates it appears in. A search box in the navigation bar
   (Ctrl/⌘ K), a `/search` page with live results and highlighting. Fixed on the way: the
   "similar claims" of a statement could include claims from private debates.
3. **Trust indicator** — each statement's sources are combined with subjective logic: a
   source weighs by its evidence level, sources in the same independence group count once,
   retracted ones are ignored, context ones are not counted. Shown as one bar (support /
   uncertainty / against) with a plain label ("Sources disagree", "Thinly sourced"…) on the
   statement page and in the graph's side card. A model of the evidence on file, not a
   verdict.
4. **Value-profile comparison** — the Analysis tab has a "Compare two value profiles"
   mode: two evaluations run side by side and the claims whose status changes are listed
   first, with each profile's ordering shown.

Natural follow-ups: search filters (kind, status, language) and claim deduplication across
debates; the trust indicator as a graph overlay; comparing more than two profiles, or a
profile against the participants' declared priorities; visual regression snapshots in CI.

## Done two rounds ago (platform)

1. **Live updates** — PostgreSQL triggers announce every committed change to a debate;
   the API streams them (`/debates/{id}/events`), coalesced; the debate page refreshes
   itself, the full-screen graph offers "The graph has changed — Update".
2. **Graph store** — the AGE projection is rebuilt by the worker after changes (skipped when
   the snapshot is unchanged); four traversals written in SQL and Cypher, checked equal and
   benchmarked: recursive SQL is faster and stays the engine; AGE stays optional, for
   exploratory Cypher. Fixed: the graph was named like the database role, whose schema could
   capture the application's tables.
3. **Metrics and tracing** — Prometheus exposition without a client library: requests by
   route template, extraction acceptance/correction, queue depth/lag/run time, model tokens
   and estimated cost, live connections; worker metrics on their own port; W3C trace ids
   followed from request to job to worker to domain events. Admin Metrics tab.
4. **Export and interoperability** — AIF and JSON-LD export (rejected items left out, hidden
   text masked); schema.org ClaimReview import, matched to an existing claim or added, with
   the rating mapped to supports / contests / context.
5. **Groups and private debates** — owners/moderators/members, invitation codes and links,
   public or private debates; everything addressed by id inherits its debate's visibility
   (404 to outsiders); group moderators handle their debates' reports, suspension stays
   with the platform.

Natural follow-ups: live presence ("3 people are here") and live notifications; a statement
"impact" panel built on the downstream traversal; OpenTelemetry span export; AIF import;
group-level review policies and member-only participation in public group debates.

## Done three rounds ago

1. **Reviewer roles and review policy** — `open` / `trusted` / `reviewers`, roles assigned by
   administrators, the reason for a refusal shown up front.
2. **Moderation tools** — report queue grouped by item, hide/restore, retract, warn,
   suspend/reinstate, one-time appeal decided by a second moderator, audit log.
3. **Notifications** — objections, answers, judgements, review outcomes, breakdown ready,
   moderation; plus proposals awaiting your review.
4. **Crucial questions** — open questions ranked by the conclusions a negative answer would
   change; main-claim questions flagged.

Natural follow-ups: email/push delivery and per-type preferences for notifications; several
reviewers required per proposal under the `trusted` policy; turning the crucial-question
ranking into a research agenda with owners and deadlines.

## Done four rounds ago

1. **Real login** — OIDC code flow with PKCE, server-side sessions, CSRF origin check,
   local Keycloak with test users (`docs/AUTH.md`).
2. **Assessing answers to critical questions** — peer verdicts, agreement-based outcome,
   reopening, "settled" coverage in the analysis.
3. **Plain-language debate summary** — the Overview tab; deterministic, every quotation
   linked to its node.

Natural follow-ups: provider-side logout and roles from claims; showing assessment notes.
