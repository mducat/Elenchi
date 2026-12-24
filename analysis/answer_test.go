package analysis

import (
	"strings"
	"testing"

	"elenchi/analysis/argument"
)

// answer checks what a reply says of the claim it answers, against the sides expected ("for",
// "against", "follows", "?" when no word tells, "-" when it claims nothing) and the first
// words of their claims.
func answer(b argument.Breakdown, sides, claims string) (found bool, wrong int) {
	want, first := strings.Split(sides, " / "), strings.Split(claims, " / ")
	hits := 0
	for _, l := range b.Links {
		side, claim := "", l.From[0]
		switch {
		case l.To == 0 && l.Kind == argument.Objection:
			side = "against"
		case l.To == 0:
			side = "for"
		case l.From[0] == 0:
			side, claim = "follows", l.To
		default:
			continue // between two claims of the reply
		}
		hit := false
		for i, w := range want {
			hit = hit || w == side && strings.Contains(b.Claims[claim].Text, upTo(first[i]))
		}
		if hit {
			hits++
		} else {
			wrong++
		}
	}
	return hits >= len(want) || (sides == "?" || sides == "-") && wrong == 0, wrong
}

func TestDevAnswers(t *testing.T) {
	a := analyzer(t)
	for _, r := range rows(t, "testdata/answers_dev.tsv") {
		if ok, wrong := answer(a.Reply(r[1], r[0]), r[2], r[3]); !ok || wrong > 0 {
			t.Errorf("%s\n  %s\n  want %s %s, got %+v", r[0], r[1], r[2], r[3], a.Reply(r[1], r[0]))
		}
	}
}

// TestHoldoutAnswers reports how often the side of a reply is found, in replies written before
// the rules. It fails only on wrong links beyond the number known today.
func TestHoldoutAnswers(t *testing.T) {
	a := analyzer(t)
	found, sided, silent, wrong := 0, 0, 0, 0
	for _, r := range rows(t, "testdata/answers_holdout.tsv") {
		b := a.Reply(r[1], r[0])
		ok, n := answer(b, r[2], r[3])
		wrong += n
		switch {
		case r[2] == "?" || r[2] == "-":
			silent++
		case ok:
			sided, found = sided+1, found+1
		default:
			sided++
		}
		if !ok || n > 0 {
			t.Logf("%s\n  %s\n  want %s %s, got %+v", r[0], r[1], r[2], r[3], b)
		}
	}
	t.Logf("sides found %d/%d, wrong %d; %d replies do not say theirs", found, sided, wrong, silent)
	if wrong > knownWrongAnswers {
		t.Errorf("%d wrong sides, at most %d known", wrong, knownWrongAnswers)
	}
}

const knownWrongAnswers = 1

func TestAnswered(t *testing.T) {
	a := analyzer(t)
	post := []string{
		"Il faut fermer le centre aux voitures",
		"La pollution dépasse les seuils depuis dix ans",
		"Les bus sont assez nombreux",
	}
	for text, want := range map[string]int{
		"« Les bus sont assez nombreux » : pas le matin.":                              2,
		"Tu dis que la pollution dépasse les seuils, mais l’appareil était mal réglé.": 1,
		"Les bus ne sont pas assez nombreux.":                                          2,
		"Fermer le centre aux voitures tuerait le marché.":                             0,
		"Je ne suis pas d’accord.":                                                     -1,
		"Le tram coûte cher.":                                                          -1,
	} {
		if got := a.Answered(text, post); got != want {
			t.Errorf("%s: got %d, want %d", text, got, want)
		}
	}
	if got := argument.English().Answered("You say that buses are full in the morning, but nobody counted.", []string{"The centre must be closed to cars", "Buses are full in the morning"}, nil); got != 1 {
		t.Errorf("english: got %d", got)
	}
}

// A reply that says the claim it answers has a place for it; quoting it is not saying it.
func TestSaysTheClaimAnswered(t *testing.T) {
	a := analyzer(t)
	for text, want := range map[string]string{
		"Les bus suffisent. Il faut fermer le centre aux voitures !":                                 "Il faut fermer le centre aux voitures",
		"Oui, la pollution dépasse les seuils.":                                                      "",
		"Il faut fermer le centre aux voitures. Je ne suis pas d'accord, les bus sont pleins.":       "",
		"Il faut fermer le centre aux voitures. C'est faux, les bus sont pleins.":                    "",
		"Il ne faut pas fermer le centre aux voitures.":                                              "",
		"Tu dis qu’il faut fermer le centre aux voitures, mais les bus sont pleins tous les matins.": "",
	} {
		c := a.Reply(text, "Il faut fermer le centre aux voitures").Claims[0]
		if got := string([]rune(text)[c.Start:c.End]); got != want {
			t.Errorf("%s: said %q, want %q", text, got, want)
		}
	}
}

// Without a dictionary, the words of the claims tell.
func TestEnglishReplies(t *testing.T) {
	claim := "Our centre should be closed to private cars"
	for text, want := range map[string]argument.Kind{
		"I think the centre should be closed to private cars. Buses are full.":                               argument.Support,
		"The centre should not be closed to private cars.":                                                   argument.Objection,
		"Paul writes that \"the centre should be closed to private cars\". I don't buy it: shops need them.": argument.Objection,
		"You say that the centre should be closed. But shops need their customers.":                          argument.Objection,
	} {
		b := argument.English().Reply(text, claim)
		if len(b.Claims) != 2 || len(b.Links) != 1 || b.Links[0].Kind != want || b.Links[0].To != 0 {
			t.Errorf("%s: %+v", text, b)
		}
	}
}

func FuzzReply(f *testing.F) {
	a := analyzer(f)
	for _, r := range [][2]string{
		{"Il faut fermer le centre.", "Non, mais c’est vrai que l’air est mauvais. Donc je suis contre."},
		{"", "Oui"},
		{"X", "> X\nFaux, car Y. Alors réduisons le bruit."},
		{"Il faut", "Ça ne coûte rien. C’est trop cher !"},
	} {
		f.Add(r[0], r[1])
	}
	english := argument.English()
	f.Fuzz(func(t *testing.T, answered, text string) {
		n := len([]rune(text))
		for _, b := range []argument.Breakdown{a.Reply(text, answered), english.Reply(text, answered)} {
			if len(b.Claims) == 0 || !b.Claims[0].Answered {
				t.Fatal("the claim answered is not the first one")
			}
			for _, c := range b.Claims {
				if c.Start < 0 || c.End < c.Start || c.End > n {
					t.Fatalf("span %d:%d outside a text of %d code points", c.Start, c.End, n)
				}
			}
			for _, l := range b.Links {
				if l.To < 0 || l.To >= len(b.Claims) || len(l.From) == 0 {
					t.Fatalf("link %+v among %d claims", l, len(b.Claims))
				}
				for _, i := range l.From {
					if i < 0 || i >= len(b.Claims) || i == l.To {
						t.Fatalf("link %+v among %d claims", l, len(b.Claims))
					}
				}
			}
		}
	})
}
