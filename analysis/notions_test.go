package analysis

import (
	"strings"
	"testing"
)

func TestNotions(t *testing.T) {
	a := analyzer(t)
	for q, want := range map[string]string{
		"Une démocratie a-t-elle le droit de sacrifier la liberté des vivants pour protéger ceux qui ne sont pas encore nés ?": "démocratie droit liberté vivant",
		"Faut-il interdire les voitures en centre-ville ?":                                                                     "voiture",
		"Le capitalisme est-il préférable au communisme ?":                                                                     "capitalisme communisme",
		"L’art doit-il être moral ?":                                                                                           "art",
		"La liberté de l'un gêne-t-elle la liberté des autres ?":                                                               "liberté",
		"": "",
	} {
		var got []string
		for _, n := range a.Notions(q) {
			got = append(got, n.Name)
		}
		if s := strings.Join(got, " "); s != want {
			t.Errorf("%q: got %q, want %q", q, s, want)
		}
	}
	if n := a.Notions("La liberté et la mort"); len(n) != 2 || n[0].Definition != "possibilité d'agir sans contrainte" || n[1].Definition != "" {
		t.Errorf("definitions: %+v", n)
	}
}

func TestMentions(t *testing.T) {
	a := analyzer(t)
	for _, c := range []struct {
		text, name string
		want       bool
	}{
		{"Les libertés de chacun s'arrêtent là", "liberté", true},
		{"Une taxe réduit la pollution", "liberté", false},
		{"Le bonheur des vivants passe avant tout", "Vivant", true},
		{"Le bien commun prime", "bien commun", true},
		{"Le bien est rare", "bien commun", false},
		{"Rien", "le", false},
	} {
		if got := a.Mentions(c.text)(c.name); got != c.want {
			t.Errorf("%q in %q: %v", c.name, c.text, got)
		}
	}
}
