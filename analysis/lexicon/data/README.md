# French word forms

`dela-fr.tsv.gz` (form, lemma, tag) is a **modified** version of the DELA dictionary of
French inflected forms, created by the LADL (Laboratoire d'Automatique Documentaire et
Linguistique) and packaged as [dict-fr-DELA](https://pypi.org/project/dict-fr-DELA)
2021.8.27. Modified for Elenchi on 2026-12-23: compounds, literary tenses and inflection
details were removed.

Both the original and this file are covered by the Lesser General Public License For
Linguistic Resources (LGPLLR), see `LICENSE-LGPLLR`. They come without any warranty.
The licence applies to this data, not to the Go code that reads it.

Regenerate it with `go run ./cmd/genlexicon <dict-fr-DELA> lexicon/data/dela-fr.tsv.gz`.
`Load` accepts any file in the same format, so the dictionary can be replaced.
