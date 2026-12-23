# Argumentation engine

Computes what stands in a debate. The code is deterministic and works on a
`snapshot.Snapshot`; it does not touch the database.

## `internal/argumentation`

| File | Content |
|---|---|
| `framework.go` | Abstract framework: grounded, preferred and stable semantics, h-categorizer |
| `evaluate.go` | `Build` maps the debate to a framework; `Evaluate` runs the full computation |
| `vaf.go` | Value profiles: which attacks succeed under a value ordering |
| `crucial.go` | Ranks open questions by what an unfavourable answer would change |
| `whatif.go` | Smallest sets of moves that change a statement's status |

`Build` rules: each validated inference is an argument; a statement that no validated
inference concludes is a premise; confirmed duplicates are merged; validated conflicts
become attacks.

## Related packages

- `snapshot`: the immutable input. Normalised and hashed, so equal graphs share a hash.
- `trust`: combines a statement's sources with subjective logic. Dependent sources are
  averaged, independent ones fused.
- `summary`: the plain-language overview, built from templates and quotations.

## Watch for

- Preferred semantics is exponential, so work is bounded by a `Budget`; running out gives a
  `PARTIAL` result. Finding no pivot or what-if is not proof of robustness.
- An attack does not propagate through a premise with several derivations; the result notes it.
- There is deliberately no overall score and no vote count (ADR-004).
- `EngineVersion` is stored with each evaluation: bump it when results can change.
