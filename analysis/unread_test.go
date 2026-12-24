package analysis

import (
	"slices"
	"testing"
)

// TestUnread checks that a clause says what its frame leaves out.
func TestUnread(t *testing.T) {
	a := analyzer(t)
	for text, want := range map[string][]string{
		"Fermer le centre aux voitures supprime l’essentiel de ce trafic":              nil,
		"Une baisse du NO2 améliore la santé des habitants":                            nil,
		"Le trafic routier est la principale source de dioxyde d’azote dans le centre": nil,
		"Les études montrent que 15 à 25 % du trafic disparaît":                        nil,
		"Elle réduit le bruit": {"Elle"},
		"Cela réduit le bruit": {"Cela"},
	} {
		cs := a.Parse(text)
		if len(cs) != 1 || cs[0].Frame == nil {
			t.Errorf("%q: %d clauses", text, len(cs))
		} else if !slices.Equal(cs[0].Unread, want) {
			t.Errorf("%q: unread %q, want %q\n%s", text, cs[0].Unread, want, cs[0].Frame)
		}
	}
}

func TestReading(t *testing.T) {
	a := analyzer(t)
	for text, want := range map[string]string{
		"Là où le bruit a baissé, la santé des habitants a progressé": "etat-de-sante+ objet=habitant cause=[quantite− objet=bruit]",
		"15 à 25 % du trafic disparaît":                               "quantite− objet=trafic (15 % à 25 %)",
		"Il n'y a pas de train":                                       "NON ~exister+ objet=train",
		"Il faut des trains afin de réduire la pollution":             "norme: quantite+ objet=train pour=[quantite− objet=pollution]",
		"La culture ne peut que renforcer l'Europe":                   "possible: promotion+ objet=union-europeenne cause=culture",
		"Ces emballages sont à recycler":                              "norme: ~recycler+ objet=emballage",
	} {
		if cs := a.Parse(text); len(cs) != 1 || cs[0].Frame.String() != want {
			t.Errorf("%q: %v, want %s", text, cs[0].Frame, want)
		}
	}
	// "Cela" and "le" stand for what the clause before says.
	cs := a.Parse("Fermer le centre ne fait que déplacer le trafic vers le périphérique ; cela ne le réduit pas.")
	if want := "NON quantite− objet=trafic cause=[acces− lieu=centre-ville]"; len(cs) != 2 || cs[1].Frame.String() != want || len(cs[1].Unread) > 0 {
		t.Errorf("got %+v, want %s", cs, want)
	}
	// "la ville ne la réduit pas": "la" cannot be "le trafic".
	cs = a.Parse("Fermer le centre déplace le trafic ; cela ne la réduit pas.")
	if len(cs) != 2 || cs[1].Frame.Theme != nil {
		t.Errorf("wrong gender accepted: %+v", cs)
	}
}
