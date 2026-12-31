# Frontend

A SvelteKit 2 / Svelte 5 single-page app (`adapter-static`). All data comes from the API;
in development Vite proxies `/api` to `localhost:8080` (override with `ELENCHI_API`).

## Pages (`src/routes`)

| Route | Purpose |
|---|---|
| `/` | Debates |
| `/debates/[id]` | A debate |
| `/debates/[id]/graph` | The debate on one map: the points most discussed are written out, the others are dots; choosing one opens what bears on it. « Tout réduire » (`?reduced=1`) shows all of it in the frame, as dots |
| `/debates/[id]/synthesis` | What the debate comes to, as an article; concluding it and reopening it. `?n=` shows an earlier synthesis |
| `/debates/[id]/focus` | One suggested action at a time (prototype) |
| `/statements/[id]`, `/users/[handle]` | Statement and profile |
| `/accepted` | What the reader accepts, by debate; only they see it |
| `/ideas`, `/ideas/[id]` | The ideas that several debates talk about, as a map, and the expressions that could get a page; then what every debate says of one of them |
| `/dictionary` | The dictionary of the text analysis as a graph; `?debate=` adds the words of a debate, `?focus=` centres on a notion |
| `/dictionary/origin?of=` | What the definition of a notion rests on, down to the basic notions |
| `/search`, `/discover`, `/groups`, `/moderation` | Search, discovery, groups, moderation |

## Shared code (`src/lib`)

| File | Content |
|---|---|
| `api.ts`, `types.ts` | API client and its hand-maintained types |
| `session.svelte.ts` | Current user, `dev` or `oidc` mode |
| `writing.svelte.ts` | Who can write in what is on screen: nobody, in a concluded debate |
| `live.svelte.ts` | Live updates, using `fetch` so the dev identity header can be sent |
| `focus.ts` | Builds and ranks the focus-mode cards |
| `i18n.svelte.ts`, `i18n/` | English and French text |
| `pending.ts` | Busy state on buttons, prevents double submission |
| `argumentMap.ts`, `components/DebateMap.svelte` | Graph view: which points of the debate are written out, drawn as dots or folded, and where. Same trees as the Arguments tab, plus one per concept: its definitions, and what follows from them alone. `drawMap` writes the main points out and may be higher than the frame, `fitMap` never is. A point glides from where it was seen to its new place, and what was just added or changed is ringed; nothing moves when the system asks for reduced motion |
| `components/DebateSummary.svelte` | Overview tab: one card per possible answer, or per thesis when the debate lists none |
| `components/SynthesisArticle.svelte` | The synthesis: each point first with what leaves it unsettled, then with the whole exchange |
| `themes.ts`, `components/ThemePicker.svelte`, `DebateThemes.svelte` | What a debate is about, from a fixed list: choosing up to three themes, and what leads from one to the debates that have it |
| `languages.ts`, `components/LanguageFilter.svelte`, `LanguageField.svelte` | The language of a debate: which ones are listed (`?lang=en`, `?lang=all`; without it, those in the language of the site), and choosing it, read from the question by its little words until somebody does. What people write in a debate is in its language (`writingIn` in `writing.svelte.ts`), whatever the one they read the site in |
| `components/SynthesisFile.svelte`, `standalone.ts` | The synthesis as one HTML file, for people who do not have the application: the article drawn `still`, with the styles it uses, without scripts or handles |
| `components/DoiLookup.svelte` | Under the address of a source: which publication its DOI is, its title filled in, whether it was retracted |
| `components/Elsewhere.svelte`, `LinkedDebates.svelte`, `LinkElsewhere.svelte`, `SimilarDebates.svelte` | How debates lead to each other: from a claim, for a whole debate, linking by hand, and close questions when opening one |
| `components/AnswerFields.svelte`, `DebateAnswers.svelte`, `LinkClaims.svelte` | Possible answers: writing the first ones, proposed from the question, then linking claims to them |
| `components/Discussion.svelte`, `ContributionEditor.svelte` | The posts, each under the one it answers; writing one, editing it, withdrawing it |
| `points.ts`, `components/Points.svelte`, `PointGestures.svelte`, `PointNews.svelte`, `InOrder.svelte` | The debate one point at a time, on which it opens while there is something to choose between and no agent is speaking: take one of the views, add one's own, then write. What the message does is known from that, so it is among the arguments at once and its author can place it otherwise. What is new since the last visit comes first. `InOrder` is the same as a conversation reads |
| `components/MySide.svelte`, `sides.ts` | The side that somebody chooses to show next to their name on their posts |
| `breakdown.ts`, `components/BreakdownReview.svelte` | What was read in a post: its author corrects it, then publishes it in one go. Once the post is edited, only what changes in the debate |
| `argumentTree.ts`, `components/ArgumentSteps.svelte`, `ArgumentTree.svelte` | Arguments tab: the graph read as trees, one point at a time; each statement is developed once, where it is closest to a thesis. Arguments that differ in nothing are read as one (`again`), and a claim confirmed to repeat another as that one (`wordings`). The type of a point is changed there |
| `components/SameClaim.svelte`, `LikelyRepeats.svelte`, `words.ts` | Claims of the debate that say the same: found by hand from a point, by the words they share, or by the rules |
| `reviews.ts`, `components/ReviewQueue.svelte`, `ReviewHistory.svelte`, `SayWhy.svelte` | Reviewing: who may, what was decided before, and the reason of a refusal |
| `components/ReviseClaim.svelte`, `WithdrawPanel.svelte`, `SetAside.svelte` | Correcting oneself: rewording, withdrawing, and the list of what is out of the debate |
| `acceptances.svelte.ts`, `components/AcceptButton.svelte` | What the reader accepts: claims, and arguments with their claims |
| `components/Position.svelte` | On `/accepted`: starting points, oppositions to settle, coherent groups to name and to show |
| `routes/debates/[id]/positions` | The groups that people show in a debate, against what the reader accepts |
| `ObjectionTag.svelte`, `ObjectionType.svelte` | What an objection does, in a word with its effect; and, in the step-by-step reading, who said so and the reader's part in it. Nothing is shown for an objection without a type |
| `routes/debates/[id]/support`, `supportTree.ts` | What each answer rests on, as a tree: the points that carry it, and what becomes of it if some are refuted. The server works out every state. A claim that a page found online contradicts is marked so instead of holding, without changing any state. Below it, which answers exclude each other, as the moderator says |
| `routes/debates/[id]/own-view` | "Where do I stand?": a few questions, one at a time, then the answers that follow from what the reader said. The server picks the questions and works out the result |
| `routes/debates/[id]/facts`, `FactWatch`, `FactNews`, `watches.ts` | Whether the facts found online still hold: those whose page changed first, with the claims and the sentences of the conclusion that use them, what would fall without them, and what somebody decides. `FactNews` says it beside the debate and its synthesis |
| `routes/debates/[id]/calculation`, `calc.ts`, `calcView.ts`, `components/Calc*.svelte` | The calculation of a debate: its versions compared, the way from the result down to each value and its source, critiques at any point with their effect, and a version of one's own. Before the results, it names the values without a source that weigh the most, says whether they were looked up online, and whether one value alone would put another answer first; beside them, how far each goes when a single value moves within its range, which answers do no better than nothing, what was added only after the critiques, which ones did not take up what was corrected for everybody and so do not compare, and which ones are apart in the first year already. `calc.ts` works everything out in the browser, as `internal/calc` does on the server, which has the last word on what is kept |
| `routes/debates/[id]/predictions`, `predictions.ts`, `verdicts.ts`, `components/Prediction*.svelte`, `ForecastForm.svelte` | What each side expects of a figure, on one line, with a figure to try, what is missing before it is sealed, the result and what is said afterwards. `verdicts.ts` gives the verdicts of `predictions.go` for the figures that a reader tries: a change to one changes both, and their tests |
| `theses.ts`, `components/ThesisThreads.svelte`, `ThesisLanes.svelte` | Theses that go on by steps: one from its start to now in the Arguments tab, two face to face in the graph view. A camp is whoever wrote the thesis, however many there are |
| `camps.ts`, `components/Camps.svelte` | The camps of a debate: two at a time, the table of what sets them apart after any turn, what each granted, and having one more join |
| `components/Connector.svelte`, `agents.svelte.ts` | Linking the connector that runs agents, knowing whether one is open and which models it has |
| `components/ModelPicker.svelte` | Choosing the model of the agents, with what it costs and what it cannot do |
| `connectorZip.ts` | The connector to download: the files of `scripts/` and the address of this site, zipped in the browser. A script that `connector.py` or `agents.py` starts to use is to be listed there |
| `components/DebateAside.svelte` | From the "More" menu of a debate, for its moderators: archiving or deleting it. The Debates tab of `/moderation` brings it back |
| `components/Exchange.svelte`, `AgentCommand.svelte` | In a debate of models: getting agents ready, following their turns, stopping them |
| `components/SubQuestions.svelte`, `LargerDebate.svelte` | The sub-questions of such a debate, and in a sub-question what comes from the debate above it |
| `routes/settings`, `routes/debates/[id]/settings`, `components/SettingsForm.svelte`, `ChoiceField.svelte` | What somebody changes for themselves, and the rules of a debate |
| `components/CriticalQuestions.svelte`, `Research.svelte` | The questions each argument leaves open, and what is being looked for to answer them |
| `components/ArgumentFigure.svelte` | One link of a debate in boxes: overview, open questions, review, analysis of a post |
| `typeColours.svelte.ts` | One colour per type, changed by the reader and kept in the browser. A point has the type of its argument unless it was given its own, which everyone sees (`typeOf` in `argumentTree.ts`). Possible answers, theses, concepts and definitions have a colour of their own, the same everywhere (`lookOf`) |
| `components/Skeleton.svelte` | Placeholder shaped like what is loading: lines, cards, posts, a title, a graph |
| `ideas.ts`, `components/IdeaSource.svelte` | Where the ideas are on their map, always the same for the same ideas; the colour and the short name of each debate |
| `components/VocabularyGraph.svelte`, `vocabulary.ts` | Cytoscape graph of the dictionary, and how its links look |
| `components/TextWorkshop.svelte`, `draft.ts` | Home page: a text cut into claims, linked and matched with a public debate (`POST /analysis/preview`), then handed over to the editor |
| `theme.svelte.ts`, `app.html`, `app.css` | Light and dark: the system's choice until the header button is used, kept in the browser |
| `canvas.ts` | Drawing with Cytoscape: zoom, repeatable and layered layouts |

## Watch for

- While an answer is awaited, show `Skeleton.svelte`: never a blank area, nor a message saying
  that there is nothing. The graphs keep theirs until their nodes are placed, which can take
  longer than the request.
- Add each interface string to both `i18n/en.ts` and `i18n/fr.ts`; a key missing from French
  fails the type-check. The other languages can lack a key: its English text shows until it is
  translated. `npm run i18n` lists what each lacks, and fails on a translation whose `{names}`
  are not those of the English text. When a text changes its meaning, translate it again in all of
  them, or remove its key there: nothing tells that a translation is out of date.
- Spanish says "tú", Italian "tu", Portuguese (of Brazil) "você", German "Sie", French "vous".
- English comes with the page; the catalogs of the other languages are fetched when they are chosen.
- A debate reloads whenever somebody writes in it. What a person is filling in must be read once,
  with `onMount`: an `$effect` that reads a prop runs again at each reload.
- What lets somebody write in a debate depends on `writer`, not on `session`: a concluded debate is
  read by everybody the way a guest reads it. What a person makes of it for themselves (accepting,
  reporting) stays on `session`.
- A claim gets another id when it is reworded, maybe while somebody answers it. Its `canonical_id`
  stays: key what shows it on that (`first` in `argumentTree.ts`), or an open form is lost.
- A new link type in the dictionary is drawn without any change; add `voc.<TYPE>` to the
  language files so that it reads as words.
- To add a language: its catalog in `i18n/`, `LOCALES`, `LOADERS` and `QUOTES` in `i18n.svelte.ts`, its little words in
  `languages.ts`, `DebateLanguage` in `openapi.yaml`, then what the server writes (`internal/i18n` and where its `Words` are
  used, `summary/phrases_*.go`, `domain/schemes_*.go`) and what `scripts/agents.py` and `dig.py` write themselves. The rules that read a text (`analysis/`) serve in French only, but for the likely duplicates, found in English too.
- When the API contract changes, update `types.ts` as well.

## Checks

`npm run check` type-checks. `npm run test:e2e` runs the Playwright journeys in `e2e/`, which
need a running API in `dev` mode and the worker (see the main [README](../../README.md)). CI runs both.
