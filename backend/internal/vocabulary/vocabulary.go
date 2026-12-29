// Package vocabulary stores the dictionary of meanings of the analysis module in
// PostgreSQL: a graph shared by all debates, over which each debate adds its own words.
package vocabulary

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/google/uuid"

	"elenchi/analysis"
	"elenchi/analysis/concept"
	"elenchi/analysis/lexicon"
	"elenchi/internal/db"
	"elenchi/internal/pg"
	"elenchi/internal/store"
)

const (
	KindConcept = "CONCEPT"
	KindAction  = "ACTION"

	LinkBroader = "BROADER"
	LinkPartOf  = "PART_OF"
)

// Attributes is the JSON stored with a term: what neither labels nor links say.
type Attributes struct {
	Place     bool              `json:"place,omitempty"`
	Measures  string            `json:"measures,omitempty"`
	Process   string            `json:"process,omitempty"`
	Direction int               `json:"direction,omitempty"`
	Binary    bool              `json:"binary,omitempty"`
	Scalar    bool              `json:"scalar,omitempty"`
	Roles     map[string]string `json:"roles,omitempty"`
	Needs     string            `json:"needs,omitempty"`
	Phrase    bool              `json:"phrase,omitempty"`
}

// Supports reports whether texts in a language can be analysed.
func Supports(language string) bool { return Base(language) == "fr" }

// SupportsRepeats reports whether claims of a language that say the same can be found. Nothing
// else is read well enough in English.
func SupportsRepeats(language string) bool { return Supports(language) || Base(language) == "en" }

// Base is the language of a tag without its region: "fr" for "fr-CA".
func Base(tag string) string {
	base, _, _ := strings.Cut(tag, "-")
	return base
}

// Sync writes the dictionary shipped with the module as the shared terms. The file is the
// reference: shared terms it no longer holds are removed. Debates keep their words.
func Sync(ctx context.Context, st *store.Store) error {
	g, err := concept.French()
	if err != nil {
		return err
	}
	d := g.Dictionary()
	return st.InTx(ctx, func(q *db.Queries) error {
		if err := q.LockSharedVocabulary(ctx); err != nil {
			return err
		}
		var keys []string
		put := func(key, kind, definition string, a Attributes, labels []string, links map[string][]string) error {
			keys = append(keys, key)
			raw, err := json.Marshal(a)
			if err != nil {
				return err
			}
			t, err := q.UpsertVocabularyTerm(ctx, db.UpsertVocabularyTermParams{Key: key, Kind: kind, Definition: definition, Attributes: raw})
			if err != nil {
				return err
			}
			if err := q.ClearVocabularyLabels(ctx, t.ID); err != nil {
				return err
			}
			if err := q.ClearVocabularyLinks(ctx, t.ID); err != nil {
				return err
			}
			for i, l := range labels {
				if _, err := q.AddVocabularyLabel(ctx, db.AddVocabularyLabelParams{TermID: t.ID, Label: l, Position: int32(i)}); err != nil {
					return fmt.Errorf("%s: label %q: %w", key, l, err)
				}
			}
			for k, targets := range links {
				for _, target := range targets {
					if err := q.AddVocabularyLink(ctx, db.AddVocabularyLinkParams{TermID: t.ID, Kind: k, TargetKey: target}); err != nil {
						return err
					}
				}
			}
			return nil
		}
		for _, c := range d.Concepts {
			links := map[string][]string{LinkBroader: c.Broader, LinkPartOf: c.PartOf}
			for k, targets := range c.Links {
				links[string(k)] = targets
			}
			if err := put(c.ID, KindConcept, c.Definition, Attributes{Place: c.Kind == "place", Measures: c.Measures}, c.Labels, links); err != nil {
				return err
			}
		}
		for _, a := range d.Actions {
			if err := put(a.ID, KindAction, a.Definition, Attributes{Process: a.Process, Direction: a.Direction, Binary: a.Binary,
				Scalar: a.Scalar, Roles: a.Roles, Needs: a.Needs, Phrase: a.Phrase}, a.Labels, nil); err != nil {
				return err
			}
		}
		return q.DeleteSharedVocabularyExcept(ctx, keys)
	})
}

// Term is a stored term with its labels and links.
type Term struct {
	db.VocabularyTerm
	Labels  []db.ListVocabularyLabelsRow
	Broader []string
	PartOf  []string
	Links   map[concept.Link][]string // from the definition
}

// Shared reports whether the term belongs to the common dictionary.
func (t Term) Shared() bool { return !t.DebateID.Valid }

// List returns the shared terms, then those of the debate.
func List(ctx context.Context, q *db.Queries, debate uuid.UUID) ([]Term, error) {
	id := pg.UUID(debate)
	rows, err := q.ListVocabularyTerms(ctx, id)
	if err != nil {
		return nil, err
	}
	labels, err := q.ListVocabularyLabels(ctx, id)
	if err != nil {
		return nil, err
	}
	links, err := q.ListVocabularyLinks(ctx, id)
	if err != nil {
		return nil, err
	}
	out := make([]Term, len(rows))
	at := map[uuid.UUID]*Term{}
	for i, r := range rows {
		out[i].VocabularyTerm = r
		at[r.ID] = &out[i]
	}
	for _, l := range labels {
		at[l.TermID].Labels = append(at[l.TermID].Labels, l)
	}
	for _, k := range links {
		t := at[k.TermID]
		switch k.Kind {
		case LinkBroader:
			t.Broader = append(t.Broader, k.TargetKey)
		case LinkPartOf:
			t.PartOf = append(t.PartOf, k.TargetKey)
		default:
			if t.Links == nil {
				t.Links = map[concept.Link][]string{}
			}
			t.Links[concept.Link(k.Kind)] = append(t.Links[concept.Link(k.Kind)], k.TargetKey)
		}
	}
	return out, nil
}

// Graph builds the concept graph of a list of terms. The words of a debate outlive the
// common dictionary they point to, so a link to a missing term is ignored, and so is an
// action that nothing defines any more.
func Graph(terms []Term) (*concept.Graph, error) {
	known := map[string]string{}
	for _, t := range terms {
		known[t.Key] = t.Kind
	}
	present := func(keys []string) []string {
		return slices.DeleteFunc(slices.Clone(keys), func(k string) bool { return known[k] != KindConcept })
	}
	var shared, debate concept.Dictionary
	defined := map[string]bool{}
	for _, t := range terms {
		var a Attributes
		if err := json.Unmarshal(t.Attributes, &a); err != nil {
			return nil, fmt.Errorf("vocabulary term %q: %w", t.Key, err)
		}
		d := &shared
		if !t.Shared() {
			d = &debate
		}
		var labels []string
		for _, l := range t.Labels {
			labels = append(labels, l.Label)
		}
		switch {
		case t.Kind == KindConcept && known[t.Key] == KindConcept:
			c := concept.Concept{ID: t.Key, Labels: labels, Broader: present(t.Broader), PartOf: present(t.PartOf), Measures: a.Measures, Definition: t.Definition}
			for k, targets := range t.Links {
				targets = slices.DeleteFunc(slices.Clone(targets), func(key string) bool { return known[key] == "" })
				if len(targets) == 0 {
					continue
				}
				if c.Links == nil {
					c.Links = map[concept.Link][]string{}
				}
				c.Links[k] = targets
			}
			if a.Place {
				c.Kind = "place"
			}
			d.Concepts = append(d.Concepts, c)
		case t.Kind == KindAction && (a.Process != "" || defined[t.Key]):
			defined[t.Key] = true
			d.Actions = append(d.Actions, concept.Action{ID: t.Key, Labels: labels, Definition: t.Definition, Process: a.Process, Direction: a.Direction,
				Binary: a.Binary, Scalar: a.Scalar, Roles: a.Roles, Needs: a.Needs, Phrase: a.Phrase})
		}
	}
	g, err := concept.New(shared)
	if err != nil {
		return nil, err
	}
	return g.With(debate)
}

var english = sync.OnceValues(func() (*analysis.Analyzer, error) { return analysis.English() })

// RepeatsAnalyzer finds the claims of a debate that say the same, in its language. The words that
// a debate adds only serve in French.
func RepeatsAnalyzer(ctx context.Context, q *db.Queries, debate uuid.UUID, language string) (*analysis.Analyzer, error) {
	if Base(language) == "en" {
		return english()
	}
	return Analyzer(ctx, q, debate)
}

// Analyzer reads texts with the vocabulary of a debate.
func Analyzer(ctx context.Context, q *db.Queries, debate uuid.UUID) (*analysis.Analyzer, error) {
	terms, err := List(ctx, q, debate)
	if err != nil {
		return nil, err
	}
	g, err := Graph(terms)
	if err != nil {
		return nil, err
	}
	lex, err := lexicon.French()
	if err != nil {
		return nil, err
	}
	return analysis.New(lex, g), nil
}
