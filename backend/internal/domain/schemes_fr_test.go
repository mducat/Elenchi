package domain

import (
	"strings"
	"testing"
)

// Every catalog scheme and question has a French wording, so a catalog change
// cannot silently ship half-translated.
func TestFrenchCatalogComplete(t *testing.T) {
	for id, sc := range Catalog {
		if _, ok := schemesFR[id]; !ok {
			t.Errorf("scheme %s has no French name", id)
		}
		for _, q := range sc.Questions {
			if _, ok := questionsFR[q.ID]; !ok {
				t.Errorf("question %s has no French prompt", q.ID)
			}
		}
	}
	fr := LocalizedScheme(Catalog["causal_reasoning"], "fr")
	if fr.Name == Catalog["causal_reasoning"].Name || fr.Questions[0].Prompt == Catalog["causal_reasoning"].Questions[0].Prompt {
		t.Error("French scheme not localized")
	}
	if Catalog["causal_reasoning"].Questions[0].Prompt != "What would the outcome have been without the cause (counterfactual)?" {
		t.Error("localizing must not mutate the catalog")
	}
	if CQPrompt("", "fr", "custom?") != "custom?" || CQPrompt("", "en", "custom?") != "custom?" {
		t.Error("custom questions keep their own text")
	}
	// Catalog questions follow the catalog's current wording, whatever was stored.
	if CQPrompt("ex_field", "en", "Is E an expert in the field that A is in?") != "Is the expert competent in the field of this claim?" {
		t.Error("catalog wording not applied in English")
	}
	for _, sc := range Catalog {
		for _, q := range sc.Questions {
			for _, p := range []string{q.Prompt, questionsFR[q.ID]} {
				for _, letter := range []string{" E ", " A ", " B ", " E'", " D "} {
					if strings.Contains(" "+p+" ", letter) {
						t.Errorf("question %s still uses a placeholder letter: %q", q.ID, p)
					}
				}
			}
		}
	}
}
