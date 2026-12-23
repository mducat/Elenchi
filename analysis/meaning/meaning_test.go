package meaning

import (
	"slices"
	"testing"

	"elenchi/analysis/concept"
	"elenchi/analysis/lexicon"
)

func build(t *testing.T, concepts []concept.Concept, extra, meant map[string]string) *Dictionary {
	t.Helper()
	lex, err := lexicon.French()
	if err != nil {
		t.Fatal(err)
	}
	g, err := concept.New(concept.Dictionary{Concepts: concepts})
	if err != nil {
		t.Fatal(err)
	}
	d, err := New(lex, g, extra, meant)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestCirclesAndDepths(t *testing.T) {
	d := build(t, []concept.Concept{
		{ID: "velo", Labels: []string{"vélo"}, Definition: "véhicule à pédales"},
		{ID: "vehicule", Labels: []string{"véhicule"}, Definition: "machine"},
		{ID: "taille", Labels: []string{"taille"}, Definition: "grandeur"},
		{ID: "grandeur", Labels: []string{"grandeur"}, Definition: "taille de la machine"},
	}, map[string]string{"pédale": "partie", "partie": "", "machine": ""}, nil)

	if got := d.Uses("velo"); !slices.Equal(got, []string{"vehicule", "~pédale"}) {
		t.Errorf("uses of velo: %v", got)
	}
	if got := d.Circles(nil); len(got) != 1 || !slices.Equal(got[0], []string{"grandeur", "taille"}) {
		t.Errorf("circles: %v", got)
	}
	if got := d.Circles([]string{"taille"}); len(got) != 0 {
		t.Errorf("a basic notion opens the circle, got %v", got)
	}
	depths := d.Depths([]string{"~machine", "~partie"})
	if depths["~machine"] != 0 || depths["vehicule"] != 1 || depths["velo"] != 2 {
		t.Errorf("depths: %v", depths)
	}
	if _, ok := depths["taille"]; ok {
		t.Error("a notion caught in a circle rests on nothing")
	}
}

func TestUnknownWordsAndSenses(t *testing.T) {
	d := build(t, []concept.Concept{
		{ID: "parti", Labels: []string{"parti"}, Definition: "groupe de Paris"},
		{ID: "roue", Labels: []string{"roue"}, Definition: "partie"},
	}, map[string]string{"part": "", "groupe": ""}, map[string]string{"partie": "~part"})
	if got := d.Uses("roue"); !slices.Equal(got, []string{"~part"}) {
		t.Errorf("uses of roue: %v", got)
	}
	if got := d.Unknown("parti"); len(got) != 0 {
		t.Errorf("a proper name needs no definition: %v", got)
	}
	d = build(t, []concept.Concept{{ID: "roue", Labels: []string{"roue"}, Definition: "disque"}}, nil, nil)
	if got := d.Unknown("roue"); !slices.Equal(got, []string{"disque"}) {
		t.Errorf("unknown words: %v", got)
	}
}

// Whoever adds a definition must define its words too, and not in a circle. The three
// notions named here and the words left without a definition are the proposed basic ones.
func TestShippedDefinitionsRestOnBasicNotions(t *testing.T) {
	d, err := French()
	if err != nil {
		t.Fatal(err)
	}
	basic := append(d.Open(), "personne", "beneficier", "nuire")
	for _, id := range d.IDs() {
		if u := d.Unknown(id); len(u) > 0 {
			t.Errorf("%s: words without an entry: %q", id, u)
		}
		if d.Entry(id).Definition == "" && id[0] != '~' {
			t.Errorf("%s: no definition", id)
		}
	}
	for _, c := range d.Circles(basic) {
		t.Errorf("circle: %v", c)
	}
	if n := len(d.Depths(basic)); n != len(d.IDs()) {
		t.Errorf("%d entries of %d rest on the basic notions", n, len(d.IDs()))
	}
	if len(basic) > 50 {
		t.Errorf("%d basic notions: define some", len(basic))
	}
}
