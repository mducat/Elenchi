# Data and jobs

PostgreSQL is the source of truth, and also carries the job queue and live notifications.

## Schema

Migrations are in `backend/db/migrations`, embedded in the binaries and applied in file-name
order by `cmd/migrate`. The API refuses to start while any are pending.

| Migration | Adds |
|---|---|
| `0001` | Core tables: debates, statements, inferences, conflicts, questions, sources, jobs, events |
| `0002`, `0003` | pgvector and Apache AGE, both optional |
| `0004` | Seed data |
| `0005`–`0007` | Sessions, answer assessments, moderation and notifications |
| `0008`, `0009` | Groups, live-update triggers and graph projection; integrity signals |
| `0010` | Vocabulary: the dictionary of meanings, shared and per debate |
| `0011` | Vocabulary: links taken from definitions |
| `0012` | Vocabulary: the "is about" link |
| `0013` | Deductions accepted or rejected by participants |
| `0014` | The possible answers of a debate, in order |
| `0015` | The type of one premise, when it is not that of its argument |
| `0016` | What a post answers: another post, or one claim |
| `0017` | Every review with its reason and the answer of the author; arguments and objections withdrawn |
| `0018` | Posts edited or withdrawn, with what they said before; the post that each link comes from |
| `0019` | What a research came to, each time somebody ended it |
| `0020` | Debates concluded, the synthesis of each time, and why they were reopened |
| `0021` | The claims and the arguments somebody accepts, for themselves |
| `0022` | The objections somebody holds both sides of, and the groups of claims they named |
| `0023` | When somebody chose to show a group they named |
| `0024` | The keys of language models, what they propose, and who dismissed it |
| `0025` | Claims of different debates that somebody said are the same; no computation reads it |
| `0026` | Announces that two claims were said to be the same, and finds these relations by claim |
| `0027` | What a debate is about, as codes of the list in `openapi.yaml` |
| `0028` | The rules of a debate that differ from the defaults. Those of a person are in `app_user.settings`, since `0001` |
| `0029` | The exchanges between three agents, their turns, and the role in which a claim was proposed |
| `0030` | The concepts of a debate and their definitions, and whether it defines them before arguing |
| `0031` | The directions that the moderator of an exchange gives to the two sides |
| `0032` | What a side of an exchange grants to the other |
| `0033` | The wordings of a question, and those proposed |
| `0034` | The steps of a thesis: the objection answered, the words, the wording from there on, what is granted and when |
| `0035` | The camps of an exchange, the issues that set them apart, and where each stands on them over time |
| `0036` | The turn in which the moderator closed an exchange, before the last words and the summary |
| `0037` | What each claim said when a side granted it |
| `0038` | Whether a camp joined an exchange that was over, which goes on for it |
| `0039` | The turn that stays with who writes it when a camp joins |
| `0040` | What the moderator of an exchange asks of one side |
| `0041` | The sub-questions of a debate: those opened, which are debates with a `parent_id`, those proposed, and when a summary took them up |
| `0042` | The connectors linked to accounts, and where an exchange was asked to run |
| `0043` | The sub-question that a moderator opens by itself, with the exchange made for it |
| `0046` | The comparisons of two debates of agents, what each one matches, and what a person made of it |
| `0049` | Why a moderator that could open a sub-question did not |
| `0051` | The sides that people hold in an exchange between agents, and who wrote a turn or answered a check |
| `0053` | The ideas that have a page, their names and definitions, and the expressions that somebody dismissed |
| `0054` | The group that a source belongs to, when a member added it to a claim of a private debate |
| `0055` | The documents of private debates: their files, what is read in them, and what claims quote. Deleting one erases all of it |
| `0056` | Which of these documents agents may read, all that they were given of them, and the figures that they had calculated |
| `0059` | The searches for a way out of a debate between agents, with what was said in each turn |
| `0061` | Which claims bear on each issue between camps, as whoever wrote them said |
| `0062` | The pages of the web copied into a private debate, with the address of each |
| `0064` | Where things stand on the question of a debate between agents, looked up online before its first turn: facts with their page, what was not found, and why some are contested |
| `0066` | The calculation that a debate argues about, its versions as lists of changes, and the critiques with what came of them |
| `0067` | What the agents of an exchange between camps did about the calculation of their debate, step by step |
| `0068` | What each side of a debate expects a published figure to be by some date, the objections to how it is counted, and what came of it |
| `0069` | The pages that the facts of a debate come from, and what each said when it was read again |
| `0070` | What somebody answered to find where they stand in a debate, which nobody else reads |
| `0071` | What becomes of a fact found online: the claims said to use it or not, the day when it can change, what somebody decided, and who follows a debate |
| `0072` | What each objection does (a contradiction, a doubt or a limit), as said by its author, disputed by whoever wrote the target and decided by a third party. The last word of the author or of the third party counts. None for older objections |
| `0073` | What each camp says its answer is once the critiques of the calculation are over, beside what it answered before |
| `0074` | Who asked that the page of a prediction be opened on its date, and when it was |
| `0075` | The claims of a debate said in short and plain words by an agent, one text for a version, to ask readers whether they agree with them |
| `0076` | Whether a correction that a model agreed to could not be made in the calculation, so that its results do not count it |
| `0077` | What a debate between camps goes into: what would change the mind of each camp, which issues the moderator chose and what kind of disagreement each is, what was found online about a fact, what each came to, and why the others were left out. Exchanges from before go on without it |
| `0078` | The side that somebody shows on their posts in a debate, one row for each change. Taking it back deletes them all, and no event records it |
| `0079` | The messages written on a point of a debate and what each does there, the view that a person takes on a point, and when they last came. The last two are for them alone |
| `0081` | What each version of a calculation has in its own way and that was corrected since for everybody, with the reason of its author if they gave one |
| `0082` | The models that a connector says its computer has, never their keys. None for a connector from before |
| `0084` | The step where the values without a source that weigh the most on a calculation are looked up online |

SQL queries live in `backend/db/queries`; `sqlc` generates `internal/db` from them (do not
edit). `internal/store` adds transactions and snapshot loading.

## Jobs and updates

- `queue`: jobs are leased with `SKIP LOCKED`, retried with backoff, then marked `DEAD`.
  Enqueue inside the transaction that creates the work. Kinds: `extraction`, `evaluation`,
  and `reading`, which opens one page that a debate cites or where a prediction is read (`internal/recheck`).
- `events`: append-only log, protected by a trigger. Identifiers and enums only, no text.
- `live`: triggers announce debate changes, and the API relays them to browsers.
- `store/graphproj.go`: optional AGE copy of the graph, off by default and rebuildable.
  See [GRAPH_BENCHMARK.md](../GRAPH_BENCHMARK.md).

## Watch for

- Revising a statement inserts a new row (`supersedes`); snapshots resolve to the latest one.
  Withdrawing a claim (`RETRACTED`) and putting it back are versions too.
- `review_status` is what the last review not answered says (`Settle…` queries). Read it, and write
  to `review`.
- A post that is edited is read by another job. Only the suggestions of its `extraction_job_id`
  await its author; the former ones tell what was decided before.
- `conclusion.content` holds identifiers and states, never words: those are in the snapshot it was
  made from. A synthesis so says for good what was read that day, and still hides what moderation
  hides.
- `0001` needs the `pg_trgm` extension.

## Changing the schema

Add a new numbered migration, list it under `schema` in `backend/sqlc.yaml`, update the
queries, then run `make generate`. Do not edit an applied migration: it will not run again.
