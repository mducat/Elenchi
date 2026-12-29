// Command genlexicon derives lexicon/data/dela-fr.tsv.gz from the DELA dictionary of
// French inflected forms (the UTF-8 file `dict-fr-DELA` of https://pypi.org/project/dict-fr-DELA),
// and lexicon/data/dela-en.tsv.gz from the English one (en/Dela/dela-en-public.bin and .inf of
// https://github.com/UnitexGramLab/unitex-lingua).
//
//	go run ./cmd/genlexicon path/to/dict-fr-DELA lexicon/data/dela-fr.tsv.gz
//	go run ./cmd/genlexicon path/to/dela-en-public.bin path/to/dela-en-public.inf lexicon/data/dela-en.tsv.gz
//
// Kept: single-word nouns, verbs, adjectives and adverbs. Dropped: compounds, inflection
// details the parser does not use, and forms that exist only in literary tenses.
package main

import (
	"bufio"
	"compress/gzip"
	"fmt"
	"log"
	"os"
	"regexp"
	"slices"
	"strings"
)

var entry = regexp.MustCompile(`^((?:\\.|[^,\\])+),((?:\\.|[^.\\])*)\.([A-Z]+)([^:]*)((?::[^:]+)*)$`)

func main() {
	set := map[string]bool{}
	read := func(line string) {
		m := entry.FindStringSubmatch(line)
		if m == nil {
			return
		}
		form, lemma := strings.ReplaceAll(m[1], `\`, ""), strings.ReplaceAll(m[2], `\`, "")
		if strings.ContainsAny(form, " -'") || strings.Contains(m[4], "+PR") { // compounds and names
			return
		}
		if lemma == "" {
			lemma = form
		}
		for _, t := range tags(m[3], m[5]) {
			set[strings.ToLower(form)+"\t"+strings.ToLower(lemma)+"\t"+t] = true
		}
	}
	switch len(os.Args) {
	case 3:
		in, err := os.Open(os.Args[1])
		if err != nil {
			log.Fatal(err)
		}
		defer in.Close()
		sc := bufio.NewScanner(in)
		for sc.Scan() {
			read(sc.Text())
		}
		if err := sc.Err(); err != nil {
			log.Fatal(err)
		}
	case 4:
		english(os.Args[1], os.Args[2], read)
	default:
		log.Fatal("usage: genlexicon <dict-fr-DELA> <output.tsv.gz>, or genlexicon <en.bin> <en.inf> <output.tsv.gz>")
	}
	lines := make([]string, 0, len(set))
	for l := range set {
		lines = append(lines, l)
	}
	slices.Sort(lines)
	out, err := os.Create(os.Args[len(os.Args)-1])
	if err != nil {
		log.Fatal(err)
	}
	zw, _ := gzip.NewWriterLevel(out, gzip.BestCompression)
	for _, l := range lines {
		fmt.Fprintln(zw, l)
	}
	if err := zw.Close(); err != nil {
		log.Fatal(err)
	}
	if err := out.Close(); err != nil {
		log.Fatal(err)
	}
	fmt.Println(len(lines), "entries")
}

// tags maps a DELA category and its inflection codes to the tags of package lexicon.
func tags(cat, codes string) []string {
	switch cat {
	case "N", "A":
		return []string{cat}
	case "ADV":
		return []string{"D"}
	case "V":
		seen := map[string]bool{}
		for _, c := range strings.Split(strings.TrimPrefix(codes, ":"), ":") {
			if c == "" {
				continue
			}
			switch c[0] {
			case 'W':
				seen["Vw"] = true
			case 'K':
				seen["Vk"] = true
			case 'G':
				seen["Vg"] = true
			case 'J', 'T': // passé simple, imperfect subjunctive
			default:
				seen["Vf"] = true
			}
		}
		var out []string
		for t := range seen {
			out = append(out, t)
		}
		return out
	}
	return nil
}
