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

The [analysis module](analysis.md) (`argument`) finds the claims, reasons and objections.
`heuristic.go` turns them into the output contract and types each claim from marker words
("doit" → `NORM`). A claim quoted from somebody else is marked `reported`.

An objection is a `RELATION` suggestion of kind `REBUT`. Its target is a claim of the same
post (`to_ref`), or a statement already in the debate (`to_statement_id`). It can be accepted
once the claims it links are.

At most 120 claims are proposed for a post. Beyond eight, the review panel shows the
arguments and objections first, each one accepted with its claims in one click, and folds the
rest.

## Watch for

- Post text is untrusted data. Do not bypass `ParseAndValidate`.
- `ELENCHI_EXTRACTION_ENABLED` is the kill switch.
- Schemes and their catalog questions live in `internal/domain/schemes.go`, with French
  text in `schemes_fr.go`. Catalog questions attach automatically when an inference is
  published; only custom ones are reviewed.
