# HTTP API

The contract is [`api/openapi.yaml`](../../api/openapi.yaml). `oapi-codegen` turns it into
`backend/internal/apigen` (do not edit); `internal/httpapi` implements that interface.

## Request path

`internal/httpapi/server.go` wires, under `/api/v1`: language → authentication → CSRF →
rate limiting → object access → concluded debates → OpenAPI validation → idempotency → handler.
The event streams and login routes are mounted before OpenAPI validation, as they are not
part of the JSON contract. `/healthz`, `/readyz` and `/metrics` sit outside `/api/v1`.

## Where to look

| File | Content |
|---|---|
| `handlers_debates.go`, `handlers_statements.go`, `handlers_arguments.go` | Core graph: debates, statements, inferences, conflicts, questions |
| `proposals.go` | Reviewing an argument or an objection, asking for another opinion, withdrawing and putting back |
| `tasks.go` | What is looked for to answer a question: starting a research, ending it with what it came to, taking it up again |
| `handlers_acceptances.go` | What the caller accepts, which only they can read, except for the groups they show |
| `handlers_positions.go` | What the caller accepts read as a whole: starting points, oppositions, coherent groups and their names. And the groups that others show |
| `ownview.go` | What the caller answers to find where they stand in a debate, which only they can read. An answer holds for the words it was given about |
| `plain_questions.go` | The claims that `ownview.go` asks about, said in plain words by the agents of an exchange before its summary (`scripts/plain.py`), one of them writing and another comparing. Only what models wrote, and never in place of it |
| `handlers_answers.go` | Possible answers of a debate, claims linked to them, what each answer rests on, answers read in a question |
| `conclusions.go` | The synthesis of a debate, concluding on it and reopening; refusing what would change a concluded debate |
| `handlers_doi.go` | What a publication is from its DOI, asked of Crossref by `internal/doi` |
| `repeats.go` | Claims of one debate that say the same: those the rules find, proposing, confirming and separating them |
| `handlers_links.go` | What other debates say of the claims of a debate, linking two claims by hand, and the questions close to a new one |
| `handlers_concepts.go` | What the words of a debate mean, in which sense its claims take them, and the step that comes before the arguments |
| `handlers_wordings.go` | Clearer words for the question of a debate or for an answer: who may change them, what others and moderators propose, and the former ones |
| `llm.go`, `llm_guide.md` | The routes of language models, their keys, and what people do with their proposals. The guide is served to them |
| `exchanges.go` | Agents that debate in turn: whose turn it is, what each role may write, which answers exclude each other in the words of the moderator (`answer_relation`), when to stop. They run outside, with `scripts/agents.py` |
| `objection_types.go` | What an objection does: its author says it, whoever wrote the target can recognise it as a mere limit, and somebody else who can review decides. Between agents, the moderator does. It changes nothing until then |
| `documents.go` | The files that a group links to a private debate and what claims quote from them, for its members only: see [PLATFORM.md](../PLATFORM.md). `internal/documents` reads the files |
| `documents_pages.go` | A public page of the web that a member copies there, fetched by `internal/webpage`, which reaches public addresses only |
| `documents_agents.go` | What agents read of these files in their turn: the outline, some passages, and formulas over the cells, all of it noted for the members of the group. It also checks the words that an agent quotes |
| `comparisons.go` | Two debates of agents side by side: their points, and what an agent (`scripts/compare.py`) finds in both |
| `calculations.go` | The calculation of a debate (`internal/calc`), its versions, the critiques and the replies to them. Visitors criticise even where only models argue. A critique changes nothing until whoever wrote what it aims at accepts it; what is wrong in the shared calculation is corrected for every version at once, or refused when one of them would break |
| `calculations_agents.go` | The same calculation, written by the agents of an exchange between camps (`scripts/calculate.py`): the step that is due, worked out from what is there, so that the same command goes on from it. What all share and the versions come once each camp has argued, the critiques and the replies before the last words. Between the first two, the three values without a source that weigh the most are looked up online, unless the debate is private or its settings allow no fact check: one that a page gives takes it up, and one that no page gives is marked `sought`. A camp that agrees with a critique without managing to write the correction keeps its reply, marked `not_applied`: readers are told, and whoever runs the debate can answer again. A version that has its own formula or figure where the shared one was corrected is `behind` on it: its camp gets a step to take the correction up, or to say why its own holds, even when nobody criticised it. Then each camp says again what its answer is and what the calculation shows for it; from there on, a critique waits for whoever runs the debate |
| `predictions.go` | The dated predictions of a debate. A figure, its page and its date are chosen, each side gives a threshold, the others object, and whoever runs the debate seals it: that takes two forecasts that cannot both hold, unless the date is over already. Nothing in it changes afterwards. Once the date has come somebody reads the figure, the others have 14 days to contest it, then whoever runs the debate settles it. All of that works after the debate is concluded, so its handlers refuse what a conclusion stops, not `refuseClosed`. Whoever runs a public debate can also have the page opened once on the date (`Follower.openPredictions`, `recheck.Find`): off unless they ask, and it shows a passage without ever giving the figure. A verdict changes no status of a claim, and nobody is ranked |
| `predictions_agents.go` | The same predictions, written by agents within the turns that they have anyway (`scripts/predict.py`): the moderator may name one figure on which the sides expect different things, then each side says in its next turn what it expects. A person reads and seals it |
| `resolutions.go` | A way out of a debate that agents had (`scripts/resolve.py`): what would change the mind of each side, proposals that say what each side gives up, what the sides hold against them, and a recommendation, with its pages and what is needed to act on it. Gives the turns, to agents or to the person who speaks for a side, and refuses a proposal without its losses or a recommendation that is too sure |
| `connectors.go` | Programs that stay open on the computer of a person (`scripts/connector.py`) and run the exchanges and the comparisons that they start from the site: linking one, asking it for a run, and what it is told |
| `fact_checks.go` | The real cases that agents cite, checked online between two turns by one more agent of `scripts/agents.py`: what it found with its page (PDF included, whose text `scripts/pdf_text.py` takes out), whether that settles all of it or one part, how many a debate can have (`fact_checks` in its settings, 0 for none), and what the sides, or who runs the debate, make of it. A check changes no computation |
| `situation.go` | Where things stand on the question, looked up online before the first turn by an agent of `scripts/agents.py` that takes no side: facts with their page and what limits them, and what was not found. Once for a debate, never for a private one, read by every side, the sub-questions and the way out; off with `starting_facts` in the settings. A side, or who runs the debate, can contest a fact |
| `page_watches.go` | Whether the pages that a debate cites still say it. The worker opens them again (`internal/recheck`), when who runs the debate asks, even once it is concluded: it looks for the figures that it found the first time, and calls no language model. A page that is gone makes a fact impossible to verify, never wrong; only a person says that a fact was updated or contradicted. Finds the claims and the sentences of the conclusion that give the same figures, which the agent that wrote a claim (`facts` of its proposal) or a person corrects, keeps what somebody decides of a change, and lets one person follow a debate: `pipeline.Follower` then has its pages read every month and tells them. Changes nothing in the debate. What is read again is listed twice: in `watchedPages`, to show it, and in the query `ListFactsToWatch` |
| `ideas.go`, `handlers_ideas.go` | The page of an idea: the claims, issues, agreements and cases that debates in French have about it, found again at each request by the rules of `analysis` (what was read of a text is kept in memory). Everything is read as the viewer sees it: the claims of a private debate count for its members only, an idea shows under the first of its names that the viewer can read in a debate, and is not found without any |
| `camps.go` | An exchange between camps: naming them, having one more join, the issues that set them apart and where each stands |
| `dig.go` | What an exchange between camps goes into (`scripts/dig.py`): each camp says at its first turn what would change its mind, the moderator has a turn right after that round to choose the few issues that can move one of them, as a fact, a word, the future or a value, facts are looked up once, among those that the settings let be checked, and the summary says what came of each. Not in a sub-question |
| `subquestions.go` | The sub-questions of a debate of models: proposing them, opening them, having the summary take them up, and the one that a moderator opens, for which the exchange waits |
| `steps.go` | Theses that go on by steps in a debate of models: checking and recording a step, and reading the theses as threads |
| `handlers_hints.go` | What rules notice in the arguments of a debate, for the reader to check. No result depends on it |
| `settings.go` | The rules that a debate or a person can change, with their defaults |
| `posts.go` | Editing a post, withdrawing it and putting it back, and what it said before |
| `handlers_suggestions.go`, `handlers_breakdown.go` | What was read in a post, and publishing it |
| `handlers_discovery.go` | Search, discovery, what-if, profiles, signals |
| `handlers_groups.go`, `handlers_moderation.go`, `handlers_interop.go` | Groups, moderation, export/import |
| `auth.go`, `auth_routes.go`, `../auth/oidc.go` | Identity, see [AUTH.md](../AUTH.md) |
| `access.go` | Visibility of private debates |
| `policy.go` | Who may review (`ELENCHI_REVIEW_POLICY`) |
| `errors.go`, `idempotency.go` | Error format, safe retries |

## Watch for

- An object in a private debate answers `404`, never `403`, so its existence does not leak.
- Authors never review their own proposals. Giving a premise its own type is not a review: it
  changes how the premise is read, not what is computed, so the author of the argument may
  do it like the reviewers.
- A refusal says why. The author can answer it and ask for the opinion of somebody else. Two
  refusals in a row settle it, until one of its claims is reworded.
- Rewording a claim changes nothing to what was validated, but marks those reviews `outdated`:
  anyone who may review can check them again. Case, spaces and punctuation do not count as words.
- What its author withdraws (`PUT …/withdrawal`) leaves the graph and the evaluations. It stays
  listed in `Graph.withdrawn` and can be put back (`DELETE`). A claim that somebody else makes too,
  or rests on, cannot be withdrawn; one's own argument or objection always can. A post always can
  too: it takes with it the claims that nothing else holds (`claim_held`, in migration 0018).
- Accepting a claim or an argument (`PUT …/acceptance`) is personal: it is not a review, changes
  nothing in the debate, sends no live update and records no event. It holds for the words accepted.
- The side that somebody shows on their posts (`/debates/{id}/side`) is theirs to choose: never infer it from what they
  accept or answer for themselves, never use it in a computation, and never give it to agents. It is public in a
  public debate, so removing it must stay possible at any time.
- `/debates/{id}/points` reads a debate as a few points, each with the views that it opposes: the issue of an exchange between camps, the question with
  its answers, or a claim that somebody objects to (a mere limit is no dispute). An issue on which
  the camps say the same is not left to settle, whatever is still unproven; once this is so of all that the moderator chose to go into, the question
  itself comes first. `stand` is about `claim`, never about the question in `text`: a yes to one can be a no to the other. What a person writes there enters the arguments when it is sent, waiting
  for a review like the rest, because they said what it does; nothing is guessed. The view that they take and their visits are theirs alone:
  no other person reads them, and nothing is computed from them.
- Nothing changes in a concluded debate. `refuseClosed` stops, by its path, every request that is
  not a read; a handler that finds its debate in the body calls `openDebate`.
  `TestConcludedDebateStays` tries every operation of the contract, except those it lists because
  they change nothing in a debate: a new one is refused there too, or is added to that list.
- Language models are outside the application, which calls none. `/llm/…` takes a key
  (`Authorization: Bearer elk_…`) and ignores who is signed in; a key opens nothing else. Its owner is
  not the current user there, so only public debates are readable: keep it so. The one exception is the key of an exchange, which opens the private debate where
  a member of its group started it (`KeyOpensDebate`), as long as they stay in the group. In a debate of models (`participants: MODELS`), what they write is published at once in the
  name of the owner of the key (`publish`), and `openDebate` refuses people. A route added under
  `/llm/` is described in `llm_guide.md`, which is all that a model knows.
- A connector makes its own key (`elc_…`) and the site links it from its SHA-256, so its secret never travels
  but in its own requests. That key opens `/llm/connector` only. All it is ever given is an exchange or a comparison of
  the person who linked it, with a key made at that moment: never a command. What stopped before its end is
  `HALTED` and never goes on by itself, since each turn spends the subscription of somebody.
- A connector says which models its computer has (`models`, `null` for one from before): the name, whether it is paid for
  by use, whether it looks things up online, and its token limit. The keys of the services stay in `logs/models.json` on
  that computer, and no request to Elenchi carries them. A connector refuses a model that it does not have. A model that
  does not search does without what is found online: the state of the facts and the checks of the cases cited.
- A key made for a comparison opens `/llm/comparison` only, and gets `403 comparison_key` elsewhere: `agents.py` goes
  by that code, so that the command and the connector stay the same for both. The agent gives ids and one sentence of its own, never
  a text of the debates. `SAME` and `OPPOSITE` are for what both of its readings found; anything less is `CLOSE`, shown as unsure.
- A key made for a resolution opens `/llm/resolution` and reads its debate, and gets `403 resolution_key` elsewhere: `agents.py`
  then runs `resolve.py`.
- A rule that can change is a field of `DebateSettings` (one for everybody in the debate) or of
  `UserSettings` (for that person alone), read through `debateSettings` and `userSettings`, which give
  the defaults. Changing one never touches what was done before. What a synthesis means and what stays
  private are not settings.
- A proposal of a model names a *gap* (`openingsOf`), worked out on each request. It is listed as long as
  its gap has a place in the debate, which does not say the same thing there already (`placeOf`). Who accepts it becomes the author of the claim, whose page says
  which model wrote it; the link is reviewed by somebody else, like any other.
- `postText` is what others read of a post that was withdrawn, erased or hidden. Anything that shows
  the text of a post, or a quotation of it, goes through it or leaves the post out.
- `ELENCHI_AUTH_MODE=dev` trusts a request header: local use only.
- The rate limiter is in memory, so it only works with a single API process.

## Adding an endpoint

Edit `openapi.yaml`, run `make generate`, implement the new method in `httpapi`, then add
the call to `frontend/src/lib/api.ts`. If the path addresses an object by id, check that
`access.go` covers it.
