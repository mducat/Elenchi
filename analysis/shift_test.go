package analysis

import (
	"slices"
	"strings"
	"testing"

	"elenchi/analysis/shift"
)

func TestShifts(t *testing.T) {
	a := analyzer(t)
	for _, c := range []struct{ before, after, want string }{
		// Moves, each with the start of the words that show it.
		{"Le péage urbain réduit le trafic du centre.", "Le péage urbain réduit le trafic du centre si les bus sont renforcés.", ""}, // half of these are no condition
		{"Le péage urbain réduit le trafic du centre.", "Le péage urbain réduit le trafic du centre, à condition que les bus soient renforcés.", "condition: à condition que les bus"},
		{"Le péage urbain réduit le trafic du centre.", "Le péage urbain réduit le trafic du centre s'il couvre toute la ville.", ""},
		{"Le péage urbain réduit le trafic du centre.", "Le péage urbain ne réduit le trafic du centre qu'en couvrant toute la ville.", "condition: en couvrant"},
		{"Le péage urbain réduit le trafic du centre.", "Le péage urbain réduit le trafic du centre, même s'il pèse sur les artisans.", "concession: même s'il pèse"},
		{"Le péage urbain réduit le trafic du centre.", "Le péage urbain réduit le trafic du centre, mais pas celui des boulevards.", "concession: Le péage urbain réduit le trafic du centre, mais pas celui des boulevards"},
		{"Le péage urbain réduit le trafic du centre si les bus sont renforcés.", "Le péage urbain réduit le trafic du centre.", ""}, // the condition may have gone elsewhere
		// Nothing to say.
		{"Le péage urbain réduit le trafic du centre.", "Le péage urbain peut réduire surtout le trafic du centre.", ""},
		{"Le péage urbain réduit le trafic du centre.", "Le péage urbain rend le centre si calme que le trafic y baisse.", ""},
		{"Le péage urbain réduit le trafic du centre.", "Le péage urbain réduit non le bruit, mais le trafic du centre.", ""},
		{"Le péage urbain réduit le trafic du centre.", "Un fonds alimenté peu à peu par le péage urbain réduit le trafic du centre.", ""},
		{"Le péage urbain réduit le trafic du centre.", "Le péage urbain réduit le trafic du centre : si les bus sont pleins, il ne sert à rien.", ""},
		{"Le péage urbain réduit le trafic du centre.", "Le trafic du centre serait le même si le péage urbain existait.", ""},
		{"Le péage urbain réduit le trafic du centre.", "Les cantines servent des repas chauds si la mairie paie.", ""},
		{"Le péage urbain réduit le trafic s'il est cher.", "Le péage urbain réduit le trafic à condition d'être cher.", ""},
		{"Personne ne sait si le péage réduit le trafic.", "Personne ne sait si le péage urbain réduit le trafic.", ""},
	} {
		var got []string
		for _, s := range a.Shifts(c.before, c.after) {
			got = append(got, string(s.Kind)+": "+s.Words)
		}
		if c.want == "" && len(got) > 0 || c.want != "" && (len(got) != 1 || !strings.HasPrefix(got[0], c.want)) {
			t.Errorf("%s\n%s\ngot %q, want %q", c.before, c.after, got, c.want)
		}
	}
	// Other apostrophes, and nothing at all.
	if got := a.Shifts("Le péage réduit le trafic du centre.", "Le péage réduit le trafic du centre, même s’il coûte cher."); !slices.ContainsFunc(got, func(s shift.Shift) bool { return s.Words == "même s’il coûte cher" }) {
		t.Errorf("curly apostrophe: %+v", got)
	}
	if got := a.Shifts("", ""); got != nil {
		t.Errorf("empty: %+v", got)
	}
}
