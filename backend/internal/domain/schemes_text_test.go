package domain

import (
	"strings"
	"testing"

	"elenchi/internal/i18n"
)

// Every catalog scheme and question is worded in each language of the site, so a catalog change
// cannot silently ship half-translated.
func TestCatalogCompleteInEachLanguage(t *testing.T) {
	for _, lang := range i18n.Supported[1:] {
		for id, sc := range Catalog {
			if schemeTexts[lang][id].Name == "" || schemeTexts[lang][id].Description == "" {
				t.Errorf("scheme %s has no name in %s", id, lang)
			}
			for _, q := range sc.Questions {
				if questionTexts[lang][q.ID] == "" {
					t.Errorf("question %s has no prompt in %s", q.ID, lang)
				}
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
			for lang, texts := range questionTexts {
				for _, p := range []string{q.Prompt, texts[q.ID]} {
					for _, letter := range []string{" E ", " A ", " B ", " E'", " D "} {
						// A sentence can start with the article "A" in Portuguese, and with "E" in Italian and Portuguese.
						if strings.Contains(p+" ", letter) {
							t.Errorf("question %s still uses a placeholder letter in %s: %q", q.ID, lang, p)
						}
					}
				}
			}
		}
	}
}
