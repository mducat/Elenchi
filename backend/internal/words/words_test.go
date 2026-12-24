package words

import "testing"

func TestSame(t *testing.T) {
	for _, c := range []struct {
		a, b string
		same bool
	}{
		{"Il faut fermer le centre.", "il faut fermer  le centre", true},
		{"« Il faut » fermer, le centre !", "Il faut fermer le centre", true},
		{"L’air est pollué", "L'air est pollué", true},
		{"Le tram coûte 1,5 million", "Le tram coûte 1.5 million", true},
		{"Le tram coûte 1,5 million", "Le tram coûte 15 millions", false},
		{"Le tram coûte 1,5 million", "Le tram coûte 1 5 million", false},
		{"Il fait -5 degrés", "Il fait 5 degrés", false},
		{"Le centre-ville", "Le centre ville", true},
		{"10 % des trajets", "10 € des trajets", false},
		{"Il faut fermer le centre", "Il ne faut pas fermer le centre", false},
	} {
		if got := Same(c.a, c.b); got != c.same {
			t.Errorf("Same(%q, %q) = %v", c.a, c.b, got)
		}
	}
}

func TestFind(t *testing.T) {
	text := "Déjà vu : « Il faut fermer, le centre » ! Il faut fermer le parking."
	for _, c := range []struct{ said, want string }{
		{"Il faut fermer le centre", "Il faut fermer, le centre"},
		{"il faut fermer le parking.", "Il faut fermer le parking"},
		{"déjà", "Déjà"},
		{"Il faut fermer la rue", ""},
		{" … ", ""},
	} {
		start, end, ok := Find(text, c.said)
		if got := string([]rune(text)[start:end]); got != c.want || ok != (c.want != "") {
			t.Errorf("Find(%q) = %q, %v, want %q", c.said, got, ok, c.want)
		}
	}
}
