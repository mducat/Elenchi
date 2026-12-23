# Extraction

Breaks a free-text post down into proposed statements and inferences, with rules only.
Its output is always a proposal awaiting review.

## Flow

`pipeline/extract.go` (worker) → `Preprocess` (optional masking of personal data, keeping
offsets valid) → `Heuristic.Extract` → `ParseAndValidate` → rows in `suggestion`, including
possible duplicates: claims the [text analysis](analysis.md) recognises in other words (French
only), then lexical similarity.

Validation (`validate.go`) checks the JSON Schema `backend/schemas/extraction-output.json`,
then offsets, quotes, references and scheme names. A failure parks the job as `DEAD`.

## What the rules do

`heuristic.go` cuts a post into sentences and clauses, types each one from marker words
("doit" → `NORM`), and links the claims before "donc" or "cela montre que" to the one after.
It does not propose objections: people add them by hand.

## Watch for

- Post text is untrusted data. Do not bypass `ParseAndValidate`.
- `ELENCHI_EXTRACTION_ENABLED` is the kill switch.
- Schemes and their catalog questions live in `internal/domain/schemes.go`, with French
  text in `schemes_fr.go`. Catalog questions attach automatically when an inference is
  published; only custom ones are reviewed.
