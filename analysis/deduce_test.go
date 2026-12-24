package analysis

import (
	"slices"
	"strings"
	"testing"

	"elenchi/analysis/deduce"
)

func deduced(t *testing.T, texts ...string) map[string]*deduce.Conclusion {
	t.Helper()
	var st []Statement
	for i, s := range texts {
		st = append(st, Statement{ID: string(rune('a' + i)), Text: s})
	}
	out := map[string]*deduce.Conclusion{}
	for _, c := range analyzer(t).Deduce(st) {
		out[c.Key] = c
	}
	return out
}

func TestDeduceKind(t *testing.T) {
	got := deduced(t, "Il faut fermer le centre-ville aux voitures", "Il faut ouvrir le centre-ville aux voitures électriques")
	c := got["norme: acces− objet=voiture-electrique lieu=centre-ville"]
	if len(got) != 1 || c == nil || c.Strength != deduce.Sure {
		t.Fatalf("got %v", got)
	}
	if len(c.Against) != 1 || c.Against[0].ID != "b" {
		t.Errorf("hidden contradiction not found: %v", c.Against)
	}
}

func TestDeduceChain(t *testing.T) {
	got := deduced(t,
		"Le péage urbain réduit le trafic routier de 30 %",
		"Le trafic routier est la principale source de NO2 dans le centre-ville",
		"Une baisse du NO2 améliore la santé des habitants",
		"Il faut un péage urbain dans le centre-ville",
		"Le péage urbain ne réduit pas le trafic routier")
	c := got["etat-de-sante+ objet=habitant lieu=centre-ville cause=peage-urbain"]
	if c == nil {
		t.Fatalf("got %v", got)
	}
	if want := "Le péage urbain améliore la santé des habitants"; !strings.HasPrefix(c.Text, want) {
		t.Errorf("wording: %q, want %q", c.Text, want)
	}
	if c.Strength != deduce.Likely || !slices.Equal(c.From, []string{"a", "b", "c"}) || len(c.Steps) != 2 {
		t.Errorf("reasoning: %+v", c)
	}
	if !slices.Equal(c.Proposals, []string{"d"}) {
		t.Errorf("proposals: %v", c.Proposals)
	}
	if len(c.Disputed) != 1 || c.Disputed[0].ID != "e" {
		t.Errorf("disputed: %v", c.Disputed)
	}
}

// TestDeduceNothing covers what must not be concluded.
func TestDeduceNothing(t *testing.T) {
	for _, texts := range [][]string{
		{"La musique ouvre l'Europe au monde"},                                              // an opening may have exceptions
		{"Il ne faut pas interdire les voitures en ville"},                                  // a negation
		{"Fermer le centre-ville aux voitures réduit le bruit", "Le tabac cause le cancer"}, // nothing in common
		{"Les voitures sont dangereuses"},                                                   // "voiture CAUSES pollution" is not used
		{"Le péage urbain réduit le trafic routier en France", "Le trafic routier est une source de bruit en Allemagne"},
		{"Il faut interdire les voitures polluantes"}, // electric cars may be spared
	} {
		for _, c := range deduced(t, texts...) {
			if len(c.From) > 1 || len(texts) == 1 { // one fact may give its broader kinds
				t.Errorf("%q: concluded %q", texts, c.Text)
			}
		}
	}
}

// TestDeduceStated checks that a stated conclusion is not proposed again.
func TestDeduceStated(t *testing.T) {
	got := deduced(t, "Il faut interdire les voitures en ville", "Il faut interdire les voitures en centre-ville",
		"Il faut interdire les voitures électriques en ville")
	for _, key := range []string{"norme: acces− objet=voiture lieu=centre-ville", "norme: acces− objet=voiture-electrique lieu=ville"} {
		if got[key] != nil {
			t.Errorf("%q is already stated", key)
		}
	}
}

func TestDeduceUnknownWords(t *testing.T) {
	got := deduced(t, "Fermer le centre-ville aux voitures réduit le NO2", "Là où le NO2 a baissé, les hospitalisations pour asthme ont baissé aussi")
	if got["quantite− objet=~hospitalisation+pour:asthme cause=[acces− objet=voiture lieu=centre-ville]"] == nil {
		t.Errorf("got %v", got)
	}
}
