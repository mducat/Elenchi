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
| `support.go` | What each answer rests on: the reviewed links that lead to it, and the smallest groups of claims (two at most) that change its fate once refuted. What a reason takes for granted (`Inference.Assumed`) is a premise like the others, and is only named apart |
| `snapshot.Conflict.Answered` | An objection that a step of its target answered: it is no attack any more, and is read as defeated |
| `threads.go` | Reads the exchanges from some claims on: what is said for and against each, and of that in turn; each claim is told once |
| `crucial.go` | Ranks open questions by what an unfavourable answer would change |
| `whatif.go` | Smallest sets of moves that change a statement's status |

`Build` rules: each validated inference is an argument; a statement that no validated
inference concludes is a premise; confirmed duplicates are merged, also those of a claim that
only another debate has; validated conflicts become attacks.

The link between a claim and an answer is not stored: it is read in the inferences and
conflicts, so a claim linked to another one follows it.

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
