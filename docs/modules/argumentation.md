# Argumentation engine

Computes what stands in a debate. The code is deterministic and works on a
`snapshot.Snapshot`; it does not touch the database.

## `internal/argumentation`

| File | Content |
|---|---|
| `framework.go` | Abstract framework: grounded semantics, h-categorizer |
| `extensions.go` | Preferred and stable semantics, searched one independent clash at a time |
| `evaluate.go` | `Build` maps the debate to a framework; `Evaluate` runs the full computation |
| `vaf.go` | Value profiles: which attacks succeed under a value ordering |
| `answers.go` | Reads a debate from the possible answers to its question: what is said of each, and the claims linked to none |
| `../store/admitted.go` | The rule about a side that admits an objection which contradicts its own answer: its replies do not defend the answer any more, until it is worded again |
| `falls.go` | The possible answers that do not hold as things stand, and the objections that bring each down, for the agents of a debate |
| `support.go` | What each answer rests on: the reviewed links that lead to it, and the smallest groups of claims (two at most) that change its fate once refuted. What a reason takes for granted (`Inference.Assumed`) is a premise like the others, and is only named apart |
| `ownview.go` | Where a person stands from what they answered: the fate of each answer for them, what to ask next, and what would change the result. What they did not answer stays open, and an objection they agree with only fells what they say it fells |
| `snapshot.Conflict.Answered` | An objection that a step of its target answered: it is no attack any more, and is read as defeated |
| `threads.go` | Reads the exchanges from some claims on: what is said for and against each, and of that in turn; each claim is told once |
| `crucial.go` | Ranks open questions by what an unfavourable answer would change |
| `whatif.go` | Smallest sets of moves that change a statement's status |

`Build` rules: each validated inference is an argument; a statement that no validated
inference concludes is a premise; confirmed duplicates are merged, also those of a claim that
only another debate has; validated conflicts become attacks.

An objection can have a type, `Conflict.Type`: `CONTRADICTION` and `DOUBT` are attacks, like an objection without a
type, and `LIMIT` leaves its target standing. A `LIMIT` that replies to an objection still holds it off, unless that
objection is also an answer or a premise: the objection then only counts as a limit (`MoveState` `LIMITS`). `attacks`
is the one place that says so.

The link between a claim and an answer is not stored: it is read in the inferences and
conflicts, so a claim linked to another one follows it.

## `internal/calc`

The calculation that a debate can argue about, apart from the graph: no status comes from it, and it changes none.

- `calc.go`: a `Model` has values (a decision, sourced, estimated or assumed, with a range but for decisions), lines (a formula) and stocks (a start, then a change every year). An answer to the question is a list of `Change`s to the model that all share. `Check` works out every year and refuses what cannot be read; `Weights` tells which values move the outcome the most.
- `formula.go`: the language of the formulas. Numbers, ids, `year`, `+ - * / **`, comparisons, `min`, `max`, `when` and `delay`. They come from visitors and from agents, so they are parsed here and never run as code; length, depth, nodes, years and the number of parts are bounded, and loops are found.
- `testdata/cases.json`: results that the browser has to find as well (`frontend/src/lib/calc.ts`, `e2e/calc.spec.ts`). A change to the language changes both, and the cases.

## Related packages

- `snapshot`: the immutable input. Normalised and hashed, so equal graphs share a hash.
- `trust`: combines a statement's sources with subjective logic. Dependent sources are
  averaged, independent ones fused.
- `summary`: the plain-language overview, built from templates and quotations.
- `synthesis`: what a debate comes to, for its article. When the debate lists no answers, the
  positions are its main claims (`Positions`). Identifiers and states only; the words are the
  caller's to look up.

## Watch for

- A premise stands by default. For an answer that would read as a result, so an answer nobody
  has backed nor disputed is `UNARGUED` (`NOT_EVALUATED` in `GroundedStatuses`).
- Preferred semantics is exponential within a clash, so work is bounded by a `Budget`; running
  out gives a `PARTIAL` result, without pivots. Independent clashes multiply the extensions: only
  the first are listed, but the statuses take them all into account.
- A snapshot holds at most 20,000 claims, arguments and objections each (`MaxSnapshotRows`).
- Finding no pivot or what-if is not proof of robustness.
- An attack does not propagate through a premise with several derivations; the result notes it.
- `Supports` goes further than that when it supposes a claim refuted: every argument that uses the
  claim falls, even if the claim had several reasons. The status of the debate as it stands is the
  same as everywhere else.
- There is deliberately no overall score and no vote count (ADR-004).
- `EngineVersion` is stored with each evaluation: bump it when results can change.
