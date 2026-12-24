# Extraction

Breaks a free-text post down into proposed statements and inferences, with rules only.
Its output is always a proposal awaiting review.

## Flow

`pipeline/extract.go` (worker) → `Preprocess` (optional masking of personal data, keeping
offsets valid) → the claim the post answers → `Heuristic.Extract` → `ParseAndValidate` → rows in
`suggestion`, including possible duplicates: claims the [text analysis](analysis.md) recognises
in other words (French only), then lexical similarity. Those of private debates stay out.

Validation (`validate.go`) checks the JSON Schema `backend/schemas/extraction-output.json`,
then offsets, quotes, references and scheme names. A failure parks the job as `DEAD`.

## What a post answers

`pipeline/answered.go` finds the claim a post is about, in this order:

1. the claim its author picked ("Reply" on a claim);
2. a claim of the post it replies to: the one it quotes, repeats or shares most words with, or
   else what that post argues for;
3. an answer to the debate's question: the only one, or the one its words designate.

That claim is the span `s0`, marked `answered`, and what the post says is linked to it when its
words tell their side. `s0` is implicit unless the post says the claim too: its author then
decides on that passage like on any other.

## Publishing

`POST /contributions/{id}/breakdown` (`httpapi/handlers_breakdown.go`) decides on everything at
once: the claims listed are published, reworded or matched with one of the debate, with the links
between them; the rest is rejected. Links then await the review of others.

A post can answer one whose author has not checked its breakdown yet. The claim answered is then
published in that author's name and words. They still reword it, and the reply follows, or leave
it out, which withdraws it.

## When a post is edited

Its new text is read by another job, and `pipeline/reread.go` compares what it says with what the
post said before:

- **the same claim**, case and punctuation aside, keeps what was decided, even left out: nobody is
  asked again;
- **other words** for a claim (`Alike`) are proposed as its new wording (`REWORDED`);
- **a claim that the text does not say any more** is proposed to be withdrawn (`GONE`), unless
  something else in the debate rests on it: it then stays without a question;
- **a claim said again** after it was withdrawn is proposed to come back (`BACK`);
- the rest is new, and links between claims that did not change keep what was decided too.

The payload has the former claim in `former`. The debate does not change before the author decides,
except that a post is not a source any more for what it does not say. A link that they made between
two claims stays when the new text says nothing else about these two.

A post that may not be read keeps the claims that its new text still quotes; the others stay in the
debate without it. One that is a single claim, such as the answer to a critical question, gives it
its new words.

## What the rules do

The [analysis module](analysis.md) (`argument`) finds the claims, reasons and objections.
`heuristic.go` turns them into the output contract and types each claim from marker words
("doit" → `NORM`). A claim quoted from somebody else is marked `reported`.

An objection is a `RELATION` suggestion of kind `REBUT`. Its target is a claim of the same
post (`to_ref`), or a statement already in the debate (`to_statement_id`). It can be accepted
once the claims it links are.

At most 120 claims are proposed for a post.

## Watch for

- Post text is untrusted data. Do not bypass `ParseAndValidate`.
- `ELENCHI_EXTRACTION_ENABLED` is the kill switch.
- Schemes and their catalog questions live in `internal/domain/schemes.go`, with French
  text in `schemes_fr.go`. Catalog questions attach automatically when an inference is
  published; only custom ones are reviewed.
