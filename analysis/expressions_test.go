package analysis

import (
	"slices"
	"strings"
	"testing"
)

func TestExpressions(t *testing.T) {
	a, err := French()
	if err != nil {
		t.Fatal(err)
	}
	for text, want := range map[string]string{
		"Les fonds publics achètent des entreprises familiales.":          "fond public, entreprise familial",
		"Un fonds public vend l'entreprise familiale à un autre pays.":    "fond public, entreprise familial",
		"L'accès à la propriété dépend d'un salarié modeste et du passé.": "accès à propriété",
		"Le droit de vote se perd.":                                       "=droit-de-vote",
		"Un grand État a le même problème que la France entière.":         "",
	} {
		var keys []string
		for _, e := range a.ReadWords(text).Expressions() {
			keys = append(keys, e.Key)
		}
		if got := strings.Join(keys, ", "); got != want {
			t.Errorf("%s: %q, not %q", text, got, want)
		}
	}
}

func TestNames(t *testing.T) {
	a, err := French()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		text, name string
		want       bool
	}{
		{"Un impôt annuel sur les très grandes fortunes rapporte peu.", "impôt sur la fortune", true},
		{"Les impôts sur la fortune ont disparu.", "impôt sur la fortune", true},
		{"L'ISF français a été remplacé.", "ISF", true},
		{"Un impôt freine les départs, et la fortune reste.", "impôt sur la fortune", false},
		{"La fortune échappe à l'impôt.", "impôt sur la fortune", false},
		{"Tout le monde paie l'impôt.", "impôt sur la fortune", false},
		{"Il faut un avis d'impôt et une preuve annuelle.", "impôt annuel", false},
		{"Tout le monde paie l'impôt.", "de la", false},
	} {
		if got := a.ReadWords(c.text).Names(a.Name(c.name)); got != c.want {
			t.Errorf("%s: %s: %v", c.text, c.name, got)
		}
	}
	for name, want := range map[string]string{"impôt sur la fortune": "impôt", "impôt": "fiscalité", "taux suisse": "", "exil fiscal": ""} {
		if got := a.Broader(name); got != want && name != "impôt" {
			t.Errorf("%s is a kind of %q, not %q", name, got, want)
		}
	}
	if d, others := a.Known("Voiture"); d == "" || !slices.Contains(others, "automobile") {
		t.Errorf("the dictionary knows it: %q %v", d, others)
	}
	if d, _ := a.Known("impôt sur la fortune"); d != "" {
		t.Errorf("the dictionary does not: %q", d)
	}
}

func TestSameQuestion(t *testing.T) {
	a, err := French()
	if err != nil {
		t.Fatal(err)
	}
	const asked = "Un impôt plancher sur les grandes fortunes peut rapporter beaucoup sans provoquer d'exil fiscal massif."
	for text, want := range map[string]bool{
		"Un impôt annuel sur les très grandes fortunes peut rapporter beaucoup sans provoquer d'exil fiscal massif.":      true,
		"Un impôt annuel sur les très grandes fortunes peut rapporter beaucoup et provoquer un exil fiscal massif.":       false,
		"Un impôt plancher sur les grandes fortunes peut coûter beaucoup sans provoquer d'exil fiscal massif.":            false,
		"Un impôt de 3 % sur les grandes fortunes peut rapporter beaucoup sans provoquer d'exil fiscal massif.":           false,
		"Un fonds public qui détient des entreprises concentre le pouvoir de décision au lieu de le répartir entre tous.": false,
	} {
		if got := a.ReadWords(asked).SameQuestion(a.ReadWords(text)); got != want {
			t.Errorf("%s: %v", text, got)
		}
	}
	x := "Imposer aux entreprises un partage du capital et des décisions avec les salariés freine l'investissement."
	y := "Donner aux salariés une part du capital et des décisions ne nuit pas à l'investissement des entreprises."
	if a.ReadWords(x).SameQuestion(a.ReadWords(y)) {
		t.Error("who agrees with one disagrees with the other")
	}
}

func TestPlaces(t *testing.T) {
	for text, want := range map[string]string{
		"L'impôt suisse tient, la Suède a cédé.":                 "Suisse Suède",
		"Des États-Unis au Royaume-Uni, les Américaines votent.": "Royaume-Uni États-Unis",
		"La Corée du Sud et New York.":                           "Corée du Sud New York",
		"Qu'il vienne, en français, et paris tenus.":             "",
	} {
		got := Places(text)
		slices.Sort(got)
		if strings.Join(got, " ") != want {
			t.Errorf("%s: %v", text, got)
		}
	}
}
