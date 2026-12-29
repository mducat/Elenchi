# Text analysis

Reads French sentences with dictionaries and hand-written rules, compares them, and finds
which statements of a graph a new text talks about. No language model, no machine
learning, no network. It is a Go module of its own, without database access; the worker
uses it to find earlier claims that a post restates.

```
cd analysis
go run ./cmd/analyze compare \
  "Fermer le centre aux voitures supprime l’essentiel de ce trafic" \
  "Interdire les autos en ville fait disparaître la majorité de la circulation"
```

```
Fermer le centre aux voitures supprime l’essentiel de ce trafic
  → quantite− objet=trafic (50 % à 100 %) cause=[acces− objet=voiture lieu=centre-ville]
Interdire les autos en ville fait disparaître la majorité de la circulation
  → quantite− objet=trafic (50 % à 100 %) cause=[acces− objet=voiture lieu=ville]
refines
  - lieu : « centre-ville » fait partie de « ville »
```

`analyze parse TEXT` shows the structure of a text, `analyze find STATEMENTS.json TEXT`
searches a list of `{"id", "text"}`. `-json` prints everything, `-vocab FILE` adds a
dictionary.

## How it works

| Package | Role |
|---|---|
| `lexicon` | 537,000 French word forms with lemma and category, from the DELA dictionary; and English ones |
| `concept` | The dictionary of meanings, a graph: concepts and actions |
| `frame` | Text → clauses → *frame*: process, direction, object, place, cause, amounts; and the words left unread |
| `match` | Two frames → verdict and its reasons; index keys for a database search |
| `argument` | A post → its claims, the reasons given for them, and the claims it disputes |
| `shift` | Two wordings of a claim → how it moved |
| `question` | A question → the answers it names |
| `deduce` | Statements → what follows from them, with the reasoning (a trial, see below) |
| `analysis` | The entry point: `Read`, `Reply`, `Answered`, `Parse`, `Compare`, `Find`, `Repeats`, `Keys`, `Deduce`, `Answers`, `Shifts`, `ReadWords` |

Verdicts: `same`, `refines` (one is more specific), `opposite`, `quantity` (another
figure), `related` (something in common, no link proposed), `none`.

## Reasons and objections

`analyze read TEXT` breaks a post down. `argument` follows the words that announce a move,
listed in `argument/cues.go` for French and English:

- **Reasons**: "donc", "cela montre que", "car", "puisque".
- **Reported claims**: a quotation of four words or more, "Martin écrit que …", "selon Nadia, …".
- **Objections**: a reported claim is rejected ("je n'y crois pas", "il est faux de dire
  que …", "rien ne prouve que …") or answered with "mais", "pourtant", "sauf que". The claim
  given against it is the objection.
- **Implicit objections**: a claim quoted, or reported with doubt ("tu dis que", "prétend
  que"), then another claim with no word to link them. Marked `implicit`, less reliable.

In a long text, up to 20,000 characters:

- titles claim nothing, a block quotation (`> …`) is somebody else's claim, and the items
  of a list, or "premièrement … enfin …", support the claim that announced them ("pour trois
  raisons");
- a conclusion gathers up to five claims of its paragraph; when it opens the paragraph, it
  follows from the earlier conclusions;
- a claim repeated in other words is kept once, with the links of each occurrence.

The worker adds the objections nobody announces: a claim that is the opposite of a
statement of the debate, or gives another figure, is proposed as an objection to it.

"C'est trop cher" or "cela ferait fuir les clients", after a claim about an action, is
completed: "Fermer le centre est trop cher".

## Replies

`analyze reply CLAIM TEXT` breaks down a text that answers a claim. That claim comes first in
the result, marked `answered`, and the text's own claims are linked to it when its words tell
their side (`argument/reply.go`):

- **For or against**: "oui", "je suis contre", "bonne idée", "c'est faux" hold for the claims
  that follow. "Les parkings sont pleins. Je suis donc contre." holds for the ones before.
- **"Mais"**: "oui, mais les bus sont pleins" is an objection, and that one only. "Oui, mais il
  faut des bus" sets a condition: no link. Later in the text, "mais" qualifies the text itself.
- **A quotation** of the claim answered, even cut short, is that claim: "vous écrivez que les bus
  suffisent. Or ils sont pleins" objects to "les bus suffisent, même le dimanche".
- **What follows**: "alors il faut plus de bus" follows from the claim answered.
- **Nothing** says a side in most texts ("les travaux dureraient dix ans"). No link is made up:
  the author is asked once.

`Answered` picks which of several claims a text answers: the one it quotes or reports, one it
repeats or contradicts, or the one that shares most words with it, or none.

`Alike` tells how much two wordings have in common, from 0 to 1, and 0 when only one of them says
"not" or "less". Above 0.5, a claim of a post that was edited is one of its former claims in other
words. It only compares words: a claim that keeps few of them is taken for a new one, and its author
sees the former one leave.

Measured on texts set aside before the rules: 29 sides found out of 32 in 40 invented replies,
with one wrong link. In 2,007 real comments with the writer's own label (public proposals of
the Conference on the Future of Europe, whose texts have no licence and stay out of this
repository), the words told a side in 350, right in 305 (87 %).

## Answers named by a question

`analyze answers QUESTION` lists them. They are proposed when a debate is opened, and to a
debate that lists none yet.

- "Faut-il fermer le centre ?" names one answer, "Il faut fermer le centre". What goes against
  it is an objection to it, not another answer.
- "Faut-il fermer le centre, instaurer un péage ou ne rien changer ?" names three. What follows
  "ou" takes the place of the last words of the same kind: a verb, a noun with its article, a
  group after a preposition, an adjective, a number, a name.
- A question whose alternatives cannot be told apart gives nothing, like "Comment…" or
  "Pourquoi…".

`question/testdata/questions.tsv`: 60 questions written after the rules. 51 of the 55 that name
an answer were read right, 3 missed and 1 wrong; the rules were then corrected with them, and one
is still missed. In English, only the questions to answer by yes or no are read, when the end of
their subject is easy to see.

## The concept graph

`analysis/concept/data/concepts.fr.json` holds two kinds of node.

- A **concept** has labels (synonyms, abbreviations, common expressions), and `broader` or
  `part_of` edges: `voiture` is a `vehicule`, `centre-ville` is part of `ville`.
- An **action** is defined by its effect, a process and a direction: "interdire" and
  "fermer" are both `acces` −, "autoriser" is `acces` +. `roles` says where its object and
  prepositions go: in "fermer le centre aux voitures" the object is the place.

Labels are written in their base form ("voiture particulière"); inflected forms are
recognised. `Graph.With` merges the vocabulary of one debate over the common one.

### Definitions

Every concept has a definition, a sentence for people, and links that say the same to the
module, read "concept link target":

| Link | Example |
|---|---|
| `USED_FOR` | a hospital is used for treating the sick |
| `DOES` | a teacher teaches |
| `CAUSES` | a car causes pollution |
| `MADE_OF` | a forest is made of trees |
| `HAS` | a bicycle has pedals |
| `LACKS` | an unemployed person has no job |
| `ABOUT` | inflation is about prices; never used to recognise a description |

They serve twice:

- **A notion named by its description** (`frame/description.go`): "les personnes sans emploi" is
  read as "les chômeurs", "un véhicule à pédales" as "un vélo". The description must fit one
  notion only: "un véhicule à moteur" may be a car or a lorry, and stays a vehicle.
- **A reason for a distant link** (`defined` in `match/match.go`): claims about cars and about
  pollution are `related`, "par définition, « voiture » cause « pollution »". A definition never makes two
  claims the same, nor proposes a link by itself.

Keep to what a dictionary would say: what a debate disputes is not a definition. An action with
`phrase` names a verb and its object, "louer un logement", for definitions to point to.

Measured on 30 pairs written before the definitions: 13 of 20 descriptions recognised on the
first run, none of the 10 false ones. 16 after fixing the bugs they showed. The same author wrote both:
expect less from other people.
In the 2,956 real comments and proposals, 47 descriptions are replaced, all rightly in a full
reading, once one mistake was fixed. Most are plain ("énergie électrique"): people seldom describe what has a name.

### Down to basic notions

`analysis/meaning` links each word of a definition to its own definition, so any notion can be
followed down: "démocratie" rests on "régime", then "gouverner", and so on.

- Words that only definitions use ("roue", "partie") are in `meaning/data/words.fr.tsv`. The
  analysis of texts does not know them, so they change none of its results.
- `meaning/data/senses.fr.tsv` settles words that mean something else in a definition than in
  a debate: "partie" is a part, not a political party.
- `go run ./cmd/definitions [basic notions]`, in `analysis/`, lists the unknown words, the
  circles and the number of steps down to the adopted list, or to the notions given.

A dictionary always ends in circles, unless some notions are taken as understood. With 42 of
them, all 1,297 entries rest on something, in 18 steps at most. The list,
adopted on 2026-12-23, is in `meaning/data/basic.fr.txt`: "chose", "faire", "personne", "bon"
(under the action `beneficier`), "mauvais" (`nuire`) and so on. They are axioms of meaning, not of truth: they say what words rest on, never what
a debate should admit.

A test fails when a new definition uses a word without an entry or closes a circle. Each word has one sense for all
definitions; the senses were checked by reading the list of forms, not every sentence.

## How a thesis moves

`analyze shift BEFORE AFTER` tells how a claim moved when its author worded it again. The threads of a debate
between agents show it beside each step (`readShifts` in `httpapi/steps.go`), always with the words of
the thesis. It is a reading to check and changes no result.

- **Sets a condition**: "sauf si", "à condition que", "pourvu que", "à moins que", "ne … qu'en …", when the former
  wording had none, and no "si" either.
- **Admits a limit**: "même si", "bien que", "sans garantir", "reste à …", when the former wording had none. "X, mais Y" is
  shown whole, since the limit is as often X as Y.

Read on real debates between agents, whose texts are not in this repository. Each set was read once by the
author of the rules, after the rules were written; the rules then changed with it.

| Texts not read before | Limits right | Conditions right | Less or more right |
|---|---|---|---|
| Free will and mind, 95 rewordings | 16 of 18 | 5 of 10 | 0 of 6 |
| Mind and democracy, 99 rewordings | 21 of 23 | 7 of 11 | 0 of 2 |
| Mind, 79 rewordings, with the final rules | 11 of 12 | none found | left out |

- **Limits are right nine times out of ten.** On three debates read later by another reader, 16 of 16 were. But only
  "mais Y" was shown then, and in 11 of 13 the camp admitted X. Hence the whole sentence.
- **"Si" is no longer read as a condition.** On the same three debates, conditions were right 6 times out of 11: 18 of 32
  with those above. The other words, 10 times in fourteen debates, all looked right to the author of the rules, but no new
  text has confirmed it.
- **Saying less or more is not shown.** "Prouve" becoming "suggère", "peut", "surtout", "toujours" were tried
  and were nearly always wrong: when these words come or go, the rest of the sentence changes too. Agents hardly ever
  harden a thesis either.
- Silence means nothing: in a sample of 37 rewordings with no signal, about ten had moved.

## Contradictions inside a camp: tried, not shown

The idea was to put side by side two things a camp said that contradict each other. On fourteen real debates between
agents it does not work, so nothing is displayed:

- `Compare` calls 3 of their 1,224 declared objections opposite. It would miss almost every contradiction.
- Between claims of the same side it found one pair, and that one was wrong.
- Pairs that share most words while one of them says "ne", "sans" or "aucun" were read too, the 60 closest of six debates:
  none was a contradiction. A camp mostly takes up what it granted, with a limit.

## What links a reason to its claim: tried, not shown

The idea was to ask what links a claim and its reasons when they share no notion: no word of the same family, no notion
that is a kind or a part of the other, no link in the definitions. It was shown for a short while, then taken out:

- 11 of the 188 arguments of fourteen debates were noticed, and only 7 did leave something unsaid. On three other
  debates, 1 was, wrongly: paying for care teams in villages does help make country practice attractive.
- It takes knowledge that the dictionary lacks: forbidding to buy a competitor is antitrust law.
- Four reasons in five put under a wrong claim of their debate went unnoticed.

## Arguments from a real case

`Case` gives the words by which a claim rests on a real case: "En Norvège", "comme à Pontevedra", "La Suède montre…",
"l'exemple allemand". When a reason of an argument does, the debate asks the critical question of that type of argument:
does the case hold here too, and do others say otherwise?

- Six debates about policies, which the rules were written on: 85 of 836 claims, all right. 18 of them are reasons of an
  argument.
- Eight debates about philosophy and democracy, 1,042 claims: 25 at first, 23 of them wrong ("Dans l'expérience", "Qui a").
  Once corrected, 2, both right, and about 3 missed.
- On three debates read later by another reader, the 4 questions were right, but 2 cases were missed: "Au pays de Galles",
  and a country named after a few words ("À ma connaissance, l'Allemagne limite…"). Both forms are now read, from a list
  of countries. France is not in it: most of these debates are about France.
- An objection from a case gets no question: one counterexample may be enough.

Other types of argument were tried and are not guessed:

- **Analogy**: "comme" is in 80 of 1,124 texts, and only about 8 are analogies. Words do not tell them apart.
- **Authority**: none in these texts, so nothing could be measured.

## A word taken in two senses

Two sides that each defined a word, and answer each other with it, may not be talking about the same thing. The Concepts
tab then shows the exchanges and asks (`likely_clashes`, in `handlers_concepts.go`). Each claim is taken to use the word
as its author defined it, unless somebody said in which sense. An author with several definitions is left out, since any
of them may be meant. For a debate of models, the author is the camp. The analysis only tells which claims use the word.

On fourteen real debates between agents, with their definitions put together by hand under the word that they define:

- 10 times, two or three camps defined a word each in its own way. In 4 of them, exchanges between those camps use
  the word: 20 of about 1,220 objections.
- Read by the author of the rules, the difference of sense plays a part in about 12 of the 20: 5 of 6 on "sacrifier", 6 of
  8 on "esprit", 1 of 5 on "physique", 0 of 1 on "concentration". So the page asks a question, and claims no
  misunderstanding.
- **Only written definitions count.** A word that a side uses in its own sense without ever defining it is not seen, and two
  concepts with different names are never put together.

## Deducing new statements (trial)

`analyze deduce STATEMENTS.json` lists what follows from statements and none of them says. The
Analysis tab of a French debate shows them (`GET /debates/{id}/deductions`), worked out on each
request from at most 500 statements. Accepting one publishes the statement, in words that can be
edited, and an argument from its premises that others review. Dismissing one hides it from that
person only. Each conclusion carries the statements it rests on, the steps,
the proposals that would bring it about (`proposals`), the statements it contradicts
(`against`) and those that contradict what it rests on (`disputed`).

| Strength | Rule |
|---|---|
| `sure` | A ban on a kind, or in a place, covers its kinds and parts: cars, so electric cars |
| `sure` | A source of a kind of thing is a source of that thing: NO2, so air pollution |
| `likely` | Causes stated in the debate follow one another: the charge cuts traffic, traffic emits NO2, so the charge cuts NO2. Other things being equal |

What the dictionary says a thing causes or is used for is never used: it holds in general, not in
each case. Three steps at most. Beyond three kinds or parts of a banned thing, only those the debate
speaks of are listed.

A statement counts only when all of it was read. Each clause lists its `unread` words
(`frame/unread.go`): those its frame leaves out, pronouns it could not replace, and grammar words
taken for things. Words the dictionary does not know are allowed, since they only equal themselves.

Measured on 2026-12-24, conclusions judged by one person, the author of the rules:

| Statements | Read whole | Conclusions | Right if the facts are | Useful |
|---|---|---|---|---|
| Car-free centre, statements (`seed_complex_debate.py`) | 19 of 28 | 8 | 8 | 3 |
| Same debate, from the raw posts (`seed_natural_debate.py`) | 25 of 34 | the same 8 | 8 | 3 |
| 15 statements of that debate, reworded simply by the author | 15 of 15 | 13 | 13 | 5 |
| Capitalism debate (`seed_heated_debate.py`) | 18 of 30 | 0 | | |
| Real comments and proposals, about 14,900 claims | 38 % | 4 | 4 | 0 |

- **"Read whole" does not mean read right.** On two sets of real sentences set aside (60 and 70),
  49 of the 74 clauses said to be whole were right, about two in three. Both sets have now been read.
- **People seldom state causes that follow one another**, so real posts give almost nothing even when
  they are read. A debate built on "this reduces that" gives the most.
- An earlier version took figures of speech like "la musique ouvre la France au monde" for access to
  a place, 18 wrong conclusions. Openings no longer give anything.
- The useful ones are chains: closing the centre to cars improves health and lowers admissions for
  asthma; the congestion charge, the rival proposal, does too, by the same facts.
- No contradiction that was not already visible was found. Conclusions that rest on a disputed
  claim are marked: here, that closing the centre reduces traffic.

## In PostgreSQL

`backend/internal/vocabulary` stores the graph in `vocabulary_term`, `vocabulary_label` and
`vocabulary_link` (migrations `0010` to `0012`).

- **Shared terms** have no debate. `cmd/migrate` rewrites them from the JSON file on every
  run: edit the file, not the rows.
- **Terms of a debate** are added by its participants, in the Analysis tab of a French debate
  or with `POST /debates/{id}/vocabulary`. They apply to that debate only and win over a
  shared word written the same way.

`POST /analysis/preview` reads a text without keeping it, for the home page. It compares the
claims with the latest 2,000 current statements of public debates (French only, hidden text
left out) and names the debate that shares the most of them (`httpapi/handlers_analysis.go`).

`GET /vocabulary/graph` returns the terms and their links for display (`/dictionary` in the
frontend). It adds links that follow from the effects of actions (`vocabulary/links.go`).

`GET /vocabulary/origin?key=` follows a definition down to the basic notions
(`vocabulary/origin.go`, shown at `/dictionary/origin`). The API loads the word
lexicon, about 75 MB, at the first request.

The pages of ideas (`backend/internal/httpapi/ideas.go`) use what `expressions.go` and `places.go` read in a claim:

- `Expressions`: a noun with its adjective, or with the noun that completes it ("fonds public", "droit de vote"), under a key
  that all its forms share. Vague words ("grand", "seul", "cas") make none. One found in two debates can get a page.
- `Names`, `Starts`: whether a text uses a name, with its words in their order, in any form, and two others between them at most: "un
  impôt annuel sur les très grandes fortunes" uses "impôt sur la fortune". Two names that start at the same word call the same thing.
- `SameQuestion`: two issues that differ by one word, neither a verb, a name nor a number, and deny as much. They are read as one.
- `Places`: the countries, regions and cities cited, by their name or adjective, from a closed list.

Limits: French only; other wordings of an idea ("taxer les grandes fortunes") are not found unless somebody adds them as names.

The worker (`backend/internal/pipeline/related.go`) compares each claim it extracts from a
French post with the statements of the debate. Same or more specific claims are proposed as
duplicates, contrary ones as objections, with the reasons. Someone always confirms.

`Repeats` looks for claims already published that say the same thing, for the "À relire" tab. It
is stricter: every clause must be fully understood and find its equal on the other side. Claims
are compared only when they have the same keys, so that a debate of 3,000 arguments takes less
than half a second. It reads French and English. On the 209 French pairs of `testdata/pairs_*.tsv` it finds 19 of the 60 pairs that
say the same, and none of the others.

## Measured

- `testdata/pairs_dev.tsv`: 9 pairs the rules were written with, all right.
- `testdata/pairs_holdout.tsv`: 30 pairs written before the rules and never used to change
  them or the dictionary.
  15 of 15 on the city-centre subject, 10 of 15 on other subjects (7 before the dictionary
  grew). The 5 errors are all missed links; no wrong link.
- `testdata/pairs_topics_holdout.tsv`: 87 pairs on ten subjects (transport, energy, work,
  school, health, housing, digital, farming, democracy, safety), written before the dictionary
  covered them. **54 of 87 right, 42 before**. 58 since the dictionary grew again, with 29 links missed and
  none wrong, but the errors had been read by then. Unrelated pairs 22/22, figures 6/6,
  contraries 16/18, more specific 9/14, paraphrases only 5/27.
- `testdata/pairs_topics_dev.tsv`: the other 83 pairs, the only ones used to extend the
  dictionary and the rules. 68 right, 46 before; 13 missed, 2 wrong. Both wrong links
  say "more specific" for "the same".
- `testdata/replies_holdout2.tsv`: 26 replies written after the objection rules were
  finished. 7 of 16 objections found, 3 wrong ones proposed, two of them implicit. **This is
  the figure to expect**: people reject a claim in many more ways than the rules list.
- `testdata/replies_holdout.tsv`: 30 replies written before the rules, 18 of 18 objections and
  none wrong. Too good: the author had the same turns of phrase in mind.
- `testdata/long_holdout*.txt`: two texts of about 210 and 170 words, written before the rules
  for long texts. 13 of the 14 expected links found at first, then a fix for the last one.
- `testdata/replies_dev.tsv`: the replies the rules were corrected with, all right but two.
- The demo debate (`scripts/seed_natural_debate.py`), through the API and the worker: its 12
  replies all reach the claim they answer; their side is read in 10 of them in French, 7 in
  English. The rules were corrected on that debate, so it is not an independent test.

The same author wrote the pairs, then the dictionary and the rules, knowing the pairs: expect
less on real posts.

### On real posts

All the pairs above were written for the tests. The module was also read against real posts:
the French part of the Conference on the Future of Europe comments published for
[Touché 2023](https://touche.webis.de/clef23/touche23-web/multilingual-stance-classification.html),
2,369 comments and 587 proposals. One half, by proposal, served to correct the rules and the
dictionary, the other to measure. **The texts are not in this repository**: no licence is stated
for the files. Only word counts were used.

| Held-out half | Before | After |
|---|---|---|
| Words of the frames known to the dictionary | 9 % | 20 % |
| Links proposed between claims on the same proposal | 121 | 89 |
| Wrong links among them, read by one person | about half | about a quarter |

Comments marked "against" by their readers or authors: an objection is found in 6 of 96. Most disagree without
quoting or naming what they reject.

What went wrong, and is fixed: "membres", "politiques" or "contre" taken for verbs, "une langue
neutre" read as "une langue", and clauses like "c'est vrai" matched with one another.

### Vocabulary from real posts

The most frequent unknown words of the working half were added, with their synonyms: the
dictionary went from 305 to 701 entries and from 695 to 1,756 labels. The rules that go with them:

- a proposal may be written "supprimer X", "suppression de X", "supprimons X", "un réseau de X"
  or "il faut X" (`demand` and `wanted` in `frame/parse.go`);
- "européen", "en Europe" and "à l'échelle européenne" name the same place, "politique
  agricole" is the policy of agriculture;
- wrong or missing accents are corrected when that gives a known word (`respell`);
- keeping goes against removing, and favouring is close to developing.

| Texts set aside | Before | After |
|---|---|---|
| Words of the frames known to the dictionary | 21 % | 46 % |
| Second set of pairs, 48 to link: links found | 1 | 5 |
| Second set, 12 unrelated pairs: wrong links | 0 | 0 |

Each pair is a real sentence and one rewritten freely by the author, before the rules were
changed. The first set, 55 pairs to link and 14 unrelated, went from 2 to 5 links on its first
run, with 2 unrelated pairs linked and 2 contraries given another verdict; its errors were
then used. **Free rewording is still mostly missed**: knowing the words is not enough when the
sentence is built another way ("l'éducation est le fondement de la démocratie", "la démocratie
repose sur l'éducation"). Both sets have now been read.

On the held-out comments, about one link in six is wrong in a quick reading of 40. Most right
ones join sentences that are nearly alike.

### Equivalent turns of phrase

`frame/turns.go` gives one structure to sentences built differently:

- **causes**: "X cause Y", "Y est dû à X", "X est responsable de Y", "grâce à X, Y"; when Y is
  itself a change, "la taxe entraîne une baisse du trafic" is "la taxe réduit le trafic";
- **foundations**: "X est le fondement de Y", "Y repose sur X";
- **needs**: "nous avons besoin de X", "X est nécessaire", "il faut X";
- **positions**: "oui à X", "je suis pour X", "X est une bonne idée". Being for X only comes
  close to asking for X (`refines`); being against it is the opposite (`claims` in `match/match.go`);
- **aims**: "le but de X est de V", "X vise à V", never the same as "X V";
- **gains and losses**: "la ville a perdu des emplois", "les emplois ont baissé en ville";
- "ne … pas assez" and "insuffisant", "incapable de" and "ne pas pouvoir", "faire de X un Y"
  and "X devient Y", "une taxe sur X" and "taxer X".

A third set of 62 pairs, half of each a real sentence, was written before these rules and run
once at the end:

| Third set | Before | After |
|---|---|---|
| Paraphrases found (40) | 1 | 9 |
| Contraries found (8) | 2 | 5 |
| Unrelated pairs wrongly linked (14) | 0 | 0 |

One paraphrase was called a contrary ("ne pourrait couvrir qu'un quart"), a bug fixed since.
**Three free rewordings in four are still missed**: most need knowledge of the world ("le fumier
peut servir d'engrais") or change several things at once. The set has now been read.

### Long sentences

Real sentences are longer than the written pairs, so three constructions have their own rules:

- **Subordinate clauses** (`frame/subordinate.go`): "X que S" gives the frame of S, relative
  clauses ("qui", "que") become a nested frame that restricts the noun.
- **Coordination** (`frame/coordination.go`): "le train et le vélo" is a list of members, and a
  second clause without a subject takes the first one's.
- **Pronouns** (`frame/pronoun.go`): "il", "elle", "ils", "elles" at the start of a claim are
  replaced by the subject of the previous claim, only when gender and number leave no doubt.
  The proposed statement shows the noun, the quote keeps the original words.

149 sentences taken from the same comments were annotated by hand (main verb, subject, object),
by one person. The third set was annotated before the rules were run on it and never used to
correct them before this measure:

| 48 sentences of the third set | Before | After |
|---|---|---|
| Main verb right | 34 | 40 |
| Main verb, subject and object right | 23 | 31 |

A second set of 52, kept aside for the first two constructions and pronouns, went from 37 to 41
main verbs and from 26 to 29 complete sentences on its first run. Its errors were then used.

The results on written pairs did not change. On the held-out half of the comments, a quick
reading of 40 links found about one in five wrong at that point. That half had been read before, so take it as
an indication, not a measure.

All three sets have now been read: annotate new sentences before measuring the next change.

## English

`analysis.English()` reads English; `go run ./cmd/analyze -en …` tries it. **The site only uses its `Repeats`**: the likely
duplicates of an English debate, in the "To review" tab (`vocabulary.SupportsRepeats`). A debate only compares the claims in its own
language, and the words added to an English debate do not serve. Everything else asks `vocabulary.Supports`, which answers for
French only. The API loads the English word forms at the first request that needs them.

What a language needs, and what it shares:

| Shared with French | Written for English |
|---|---|
| The 759 notions, their links and definitions (`concepts.fr.json`) | Names for 734 of them, 1,828 words and expressions, `concept/data/labels.en.tsv`; the others only help French definitions |
| Frames, with their French names inside ("pour", "manière") | The grammar: `frame/english.go` and `english_words.go`, about 1,850 lines |
| Comparison, keys, repeats, `match` | 320,000 word forms, from the English DELA of Unitex |

A line of `labels.en.tsv` may give other prepositions than French: "responsible **for**".

Measured on 2026-12-29. The 208 pairs of `testdata/en/` are the French ones written in English, by the same author, before the
grammar and the names. The real comments are the 9,828 English ones of the same consultation as the French ones, split in two by
proposal; they stay out of the repository too.

| | English, first version | French, after its rounds of corrections |
|---|---|---|
| Pairs set aside, all right (116) | 83, one wrong link | 83, no wrong link |
| Pairs that say the same found by `Repeats` (59 and 60) | 24, none wrong | 19, none wrong |
| Words of the frames known to the dictionary, real comments set aside | 47 % | 46 % |
| Main verb right, real sentences set aside | 33 of 45 | 40 of 48 |
| Main verb, subject and object right | 26 of 45 | 31 of 48 |
| Links between comments on the same proposal, wrong in a quick reading | about 1 in 3 (20 of 60) | about 1 in 5 |

- **`Repeats` is good enough to be shown**: in all the comments it proposed 31 pairs, and 24 since two corrections. One pair said
  two different things ("GMT-1 should read GMT+1" and the reverse): names with a signed figure are now compared as written. Those
  that said no more than "I support this proposal" are left out, as two people may mean two proposals. Most of the 24 are one
  sentence copied with other punctuation; four or five are real rewordings.
- **`Find` is not**: one link in three is wrong, mostly in sentences partly read. Corrections made on the other half of the comments
  did not lower that on new links.
- "Raising the minimum wage" and "the increase in the minimum wage", "housing prices" and "the price of housing" are read alike.
- Not done: "it" and "they" are never replaced; the reasons shown are in French; expressions, places, real cases, concepts put
  side by side, descriptions and shifts are read in French only.
- The sentences, the pairs and 100 of the links have been read: take new ones before the next measure.

## Watch out

- An unknown word only equals itself (it appears as `~mot`). **Coverage comes from the
  concept graph**: on a subject it does not describe, paraphrases are missed.
- The grammar is partial: about a third of real sentences are still misread. Typos, subjects cut
  by commas and rare adjectives before a noun are the usual causes. "le", "la", "les", "leur",
  "ce" and pronouns that could name two things are left as they are.
- Do not tune on the holdout pairs. Add your own failing sentence to the dev pairs instead.
- The backend image is built from the repository root, since it needs `analysis/`.
- The word lexicon takes about 100 MB of memory in the worker, loaded at the first French post.
- The lexicon data is under the LGPLLR licence, see `analysis/lexicon/data/README.md`.
  `go run ./cmd/genlexicon` rebuilds it.
