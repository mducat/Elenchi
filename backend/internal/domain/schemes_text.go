package domain

// The catalog in the other languages of the site (same ids, same versions: a translation does not
// change what a scheme or question means, so it does not bump CatalogVersion).
// Custom questions proposed by the extractor are stored as written and not translated.

type schemeText struct{ Name, Description string }

var (
	schemeTexts   = map[string]map[string]schemeText{"fr": schemesFR, "es": schemesES, "de": schemesDE, "it": schemesIT, "pt": schemesPT}
	questionTexts = map[string]map[string]string{"fr": questionsFR, "es": questionsES, "de": questionsDE, "it": questionsIT, "pt": questionsPT}
)

// LocalizedScheme returns the scheme with its name, description and question
// prompts in lang (English, the canonical wording, when no translation exists).
func LocalizedScheme(sc Scheme, lang string) Scheme {
	tr, ok := schemeTexts[lang][sc.ID]
	if !ok {
		return sc
	}
	sc.Name, sc.Description = tr.Name, tr.Description
	qs := make([]CriticalQuestionTemplate, len(sc.Questions))
	for i, q := range sc.Questions {
		q.Prompt = CQPrompt(q.ID, lang, q.Prompt)
		qs[i] = q
	}
	sc.Questions = qs
	return sc
}

// CQPrompt translates a catalog critical question by its catalog id; custom
// questions (no catalog id) and unknown languages keep the stored prompt.
func CQPrompt(catalogID, lang, stored string) string {
	if p, ok := questionTexts[lang][catalogID]; ok {
		return p
	}
	// Catalog questions follow the catalog's current wording (stored rows keep the
	// wording of their time); custom questions keep their own text.
	if p, ok := catalogPrompt(catalogID); ok {
		return p
	}
	return stored
}

func catalogPrompt(id string) (string, bool) {
	if id == "" {
		return "", false
	}
	for _, sc := range Catalog {
		for _, q := range sc.Questions {
			if q.ID == id {
				return q.Prompt, true
			}
		}
	}
	return "", false
}
