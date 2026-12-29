// Package lexicon gives the base forms and categories of French and English words. It is a plain
// dictionary lookup: no statistics, no model.
package lexicon

import (
	"bufio"
	"bytes"
	"compress/gzip"
	_ "embed"
	"fmt"
	"io"
	"strings"
	"sync"
)

// Tag is a grammatical category; verbs also say which form it is.
type Tag uint8

const (
	Noun Tag = iota
	Adjective
	Adverb
	Infinitive
	Participle
	Gerund
	Finite
)

// IsVerb reports whether t is any verb form.
func (t Tag) IsVerb() bool { return t >= Infinitive }

var tagNames = map[string]Tag{"N": Noun, "A": Adjective, "D": Adverb,
	"Vw": Infinitive, "Vk": Participle, "Vg": Gerund, "Vf": Finite}

// Reading is one way to analyse a word form.
type Reading struct {
	Lemma string
	Tag   Tag
}

// Lexicon maps lower-case word forms to their readings.
type Lexicon struct{ forms map[string][]Reading }

// Lookup returns the readings of a lower-case form, or nil when it is unknown.
func (l *Lexicon) Lookup(form string) []Reading { return l.forms[form] }

// Load reads "form<TAB>lemma<TAB>tag" lines.
func Load(r io.Reader) (*Lexicon, error) {
	l := &Lexicon{forms: make(map[string][]Reading, 1<<19)}
	lemmas := map[string]string{} // share the lemma strings between forms
	sc := bufio.NewScanner(r)
	for n := 1; sc.Scan(); n++ {
		f := strings.Split(sc.Text(), "\t")
		if len(f) != 3 {
			return nil, fmt.Errorf("lexicon line %d: want 3 fields, got %d", n, len(f))
		}
		tag, ok := tagNames[f[2]]
		if !ok {
			return nil, fmt.Errorf("lexicon line %d: unknown tag %q", n, f[2])
		}
		lemma, ok := lemmas[f[1]]
		if !ok {
			lemma = f[1]
			lemmas[lemma] = lemma
		}
		l.forms[f[0]] = append(l.forms[f[0]], Reading{Lemma: lemma, Tag: tag})
	}
	return l, sc.Err()
}

//go:embed data/dela-fr.tsv.gz
var delaFR []byte

//go:embed data/dela-en.tsv.gz
var delaEN []byte

// French and English return the embedded dictionaries, loaded on first use.
var (
	French  = sync.OnceValues(func() (*Lexicon, error) { return unzip(delaFR) })
	English = sync.OnceValues(func() (*Lexicon, error) { return unzip(delaEN) })
)

func unzip(b []byte) (*Lexicon, error) {
	zr, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	return Load(zr)
}
