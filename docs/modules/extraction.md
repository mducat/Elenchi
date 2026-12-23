# Extraction

Turns a free-text post into proposed statements, inferences, relations and critical
questions. Its output is always a proposal awaiting review.

## Flow

`pipeline/extract.go` (worker) → `Preprocess` (optional masking of personal data, keeping
offsets valid) → provider → `ParseAndValidate` → rows in `suggestion`, including possible
duplicates found by lexical similarity.

Validation (`validate.go`) checks the JSON Schema `backend/schemas/extraction-output.json`,
then offsets, quotes, references and scheme names. A failure rejects the whole output; the
job is retried, then parked as `DEAD`.

## Providers

All implement `Provider` (`provider.go`); choose with `ELENCHI_LLM_PROVIDER`.

| Value | File | Use |
|---|---|---|
| `heuristic` (default) | `heuristic.go` | Offline and deterministic; development and tests |
| `anthropic` | `anthropic.go` | Claude API, needs `ANTHROPIC_API_KEY` |
| `local` | `local.go` | OpenAI-compatible local server, see [LOCAL_LLM.md](../LOCAL_LLM.md) |

`local.go` also repairs the format mistakes small models make. It never invents content.

## Watch for

- Post text is untrusted data: keep it delimited in prompts and give the model no other tools.
- Provider output is never trusted; do not bypass `ParseAndValidate`.
- `ELENCHI_EXTRACTION_ENABLED` is the kill switch.
- Schemes and their catalog questions live in `internal/domain/schemes.go`, with French
  text in `schemes_fr.go`. Catalog questions attach automatically when an inference is
  published; only custom ones are reviewed.

## Adding a provider

Implement `Provider`, then register it in the `switch` in `cmd/worker/main.go` and in
`internal/config`.
