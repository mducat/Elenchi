# Word forms

`dela-fr.tsv.gz` (form, lemma, tag) is a **modified** version of the DELA dictionary of
French inflected forms, created by the LADL (Laboratoire d'Automatique Documentaire et
Linguistique) and packaged as [dict-fr-DELA](https://pypi.org/project/dict-fr-DELA)
2021.8.27. Modified for Elenchi on 2026-12-23: compounds, literary tenses and inflection
details were removed.

`dela-en.tsv.gz` is a **modified** version of the public English DELA packaged with
[Unitex/GramLab](https://github.com/UnitexGramLab/unitex-lingua) (`en/Dela/dela-en-public`).
Modified for Elenchi on 2026-12-29: compounds, proper names and inflection details were removed.

The originals and both files are covered by the Lesser General Public License For
Linguistic Resources (LGPLLR), see `LICENSE-LGPLLR`. They come without any warranty.
The licence applies to this data, not to the Go code that reads it.

Regenerate them with `go run ./cmd/genlexicon <dict-fr-DELA> lexicon/data/dela-fr.tsv.gz` and
`go run ./cmd/genlexicon <en.bin> <en.inf> lexicon/data/dela-en.tsv.gz`.
`Load` accepts any file in the same format, so the dictionary can be replaced.
