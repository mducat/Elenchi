package analysis

import "testing"

func TestCase(t *testing.T) {
	a := analyzer(t)
	for claim, want := range map[string]string{
		"En Norvège, le péage a réduit le trafic.":                             "En Norvège",
		"À New York, le péage a réduit le trafic.":                             "À New York",
		"Un péage réduit le trafic, comme à Stockholm.":                        "comme à Stockholm",
		"La Suède a réduit le trafic par un péage.":                            "La Suède",
		"Le trafic peut baisser : la preuve, L'exemple allemand.":              "L'exemple allemand",
		"Le péage norvégien a réduit le trafic.":                               "Le péage norvégien",
		"Le trafic baisse ; le Royaume-Uni montre qu'un péage peut suffire.":   "", // a name is only sure after a capital
		"Au pays de Galles, le péage a réduit le trafic.":                      "Au pays de Galles",
		"D'après ce que j'ai lu, la Norvège limite le trafic par un péage.":    "la Norvège",
		"Pour réduire le trafic, la France doit créer un péage.":               "",
		"Au pays des merveilles, le trafic baisse.":                            "",
		"L'État a réduit le trafic par un péage.":                              "",
		"Qui a vu le trafic baisser sait que le péage sert.":                   "",
		"Dans l'expérience de chacun, le trafic use.":                          "",
		"Un péage réduit le trafic comme une taxe réduit la consommation.":     "",
		"La TVA a augmenté le prix des trajets.":                               "",
		"Personne n'a le droit de fermer une rue, pas même un maire bien élu.": "",
	} {
		if got := a.Case(claim); got != want {
			t.Errorf("%q: %q, want %q", claim, got, want)
		}
	}
}
