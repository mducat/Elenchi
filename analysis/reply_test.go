package analysis

import (
	"os"
	"slices"
	"strings"
	"testing"

	"elenchi/analysis/argument"
)

// objections checks the objections read in a reply against the one expected: "-" for none.
func objections(b argument.Breakdown, from, to string) (found bool, wrong int) {
	for _, l := range b.Links {
		if l.Kind != argument.Objection {
			continue
		}
		if to != "-" && strings.Contains(b.Claims[l.To].Text, upTo(to)) &&
			slices.ContainsFunc(l.From, func(i int) bool { return strings.Contains(b.Claims[i].Text, upTo(from)) }) {
			found = true
		} else {
			wrong++
		}
	}
	return found || to == "-" && wrong == 0, wrong
}

// upTo drops the first word, whose capital letter changes when it opens the claim.
func upTo(s string) string {
	if _, rest, ok := strings.Cut(s, " "); ok {
		return rest
	}
	return s
}

func TestDevReplies(t *testing.T) {
	a := analyzer(t)
	for _, r := range rows(t, "testdata/replies_dev.tsv") {
		if ok, wrong := objections(a.Read(r[0]), r[1], r[2]); !ok || wrong > 0 {
			t.Errorf("%s\n%+v", r[0], a.Read(r[0]))
		}
	}
}

// TestHoldoutReplies reports how many objections are found in replies written before the
// rules. It fails only on wrong objections beyond the number known today.
func TestHoldoutReplies(t *testing.T) {
	a := analyzer(t)
	wrong := 0
	for _, set := range []string{"replies_holdout", "replies_holdout2"} {
		found, objecting, silent, bad := 0, 0, 0, 0
		for _, r := range rows(t, "testdata/"+set+".tsv") {
			b := a.Read(r[0])
			ok, n := objections(b, r[1], r[2])
			bad += n
			switch {
			case r[2] == "-":
				silent++
			case ok:
				objecting, found = objecting+1, found+1
			default:
				objecting++
			}
			if !ok || n > 0 {
				t.Logf("%s\n  want %s → %s, got %+v", r[0], r[1], r[2], b)
			}
		}
		t.Logf("%s: objections found %d/%d, wrong %d; %d replies hold none", set, found, objecting, bad, silent)
		wrong += bad
	}
	if wrong > knownWrongObjections {
		t.Errorf("%d wrong objections, at most %d known", wrong, knownWrongObjections)
	}
}

const knownWrongObjections = 3

// TestLongTexts reports the links found in two texts written before the rules for long
// texts, and checks what those rules are for.
func TestLongTexts(t *testing.T) {
	a := analyzer(t)
	found, total := 0, 0
	for _, name := range []string{"long_holdout1", "long_holdout2"} {
		text, err := os.ReadFile("testdata/" + name + ".txt")
		if err != nil {
			t.Fatal(err)
		}
		b := a.Read(string(text))
		for _, r := range rows(t, "testdata/"+name+".tsv") {
			total++
			if slices.ContainsFunc(b.Links, func(l argument.Link) bool {
				return string(l.Kind) == r[0] && strings.Contains(b.Claims[l.To].Text, upTo(r[2])) &&
					slices.ContainsFunc(l.From, func(i int) bool { return strings.Contains(b.Claims[i].Text, upTo(r[1])) })
			}) {
				found++
			} else {
				t.Errorf("%s: no %s from %q to %q", name, r[0], r[1], r[2])
			}
		}
		for _, c := range b.Claims {
			if strings.ContainsAny(c.Text, "#>") || c.Text == "Le coût" {
				t.Errorf("%s: a mark or a title is read as a claim: %q", name, c.Text)
			}
		}
	}
	t.Logf("links found: %d/%d", found, total)
}

// A claim made twice is proposed once, with the links of both.
func TestRepeatedClaims(t *testing.T) {
	b := analyzer(t).Read("Il faut interdire les voitures en ville, car le trafic pollue. Le bruit fatigue les habitants. Il faut donc interdire les autos en ville.")
	if len(b.Claims) != 3 || len(b.Links) != 2 || b.Links[0].To != 0 || b.Links[1].To != 0 {
		t.Errorf("%+v", b)
	}
}

func TestReadKeepsOffsets(t *testing.T) {
	a := analyzer(t)
	for _, name := range []string{"long_holdout1.txt", "long_holdout2.txt"} {
		raw, _ := os.ReadFile("testdata/" + name)
		text := []rune(string(raw))
		for _, c := range a.Read(string(raw)).Claims {
			if got := string(text[c.Start:c.End]); !strings.Contains(strings.ToLower(got), strings.ToLower(lastWords(c.Text))) {
				t.Errorf("%s: %q is not in %q", name, c.Text, got)
			}
		}
	}
	seed := uint32(7)
	words := strings.Split("Martin dit que|« |» |, |. |\n|\n\n|- |> |# |donc |car |mais |c’est faux |le trafic baisse |la ville est belle |? |: |pour trois raisons |\"|1. |É", "|")
	for range 20000 {
		var s strings.Builder
		for range seed % 14 {
			seed = seed*1664525 + 1013904223
			s.WriteString(words[int(seed>>8)%len(words)])
		}
		seed = seed*1664525 + 1013904223
		n := len([]rune(s.String()))
		for _, r := range []*argument.Reader{argument.French(nil), argument.English()} {
			b := r.Read(s.String())
			for _, c := range b.Claims {
				if c.Start < 0 || c.End > n || c.Start >= c.End || c.Text == "" {
					t.Fatalf("%q: %+v", s.String(), c)
				}
			}
			for _, l := range b.Links {
				if len(l.From) == 0 || slices.Contains(l.From, l.To) {
					t.Fatalf("%q: %+v", s.String(), l)
				}
			}
		}
	}
}

func lastWords(s string) string {
	f := strings.Fields(s)
	return strings.Join(f[max(0, len(f)-2):], " ")
}

// A claim that takes the place of another one: more than half of it is the same when it only
// changes its words.
func TestAlike(t *testing.T) {
	fr, en := argument.French(nil), argument.English()
	for _, c := range []struct {
		r    *argument.Reader
		a, b string
		same bool
	}{
		{fr, "La polution tue", "La pollution tue", true},
		{fr, "Le tram est chere", "Le tram est cher", true},
		{fr, "La pollution dépasse les seuils", "La pollution dépasse les seuils de l’OMS chaque hiver", true},
		{fr, "Il faut interdire les voitures dans le centre", "Il faut fermer le centre aux voitures", true},
		{fr, "Le tram coûte 1,5 million", "Le tram coûte 2 millions", true},
		{fr, "Les bus sont gratuits", "Les bus sont pleins", false},
		{fr, "Le tramway est trop cher", "Le péage est trop injuste", false},
		{fr, "Les bus sont assez nombreux", "Les bus ne sont pas assez nombreux", false},
		{fr, "Il faut plus de bus", "Il faut moins de bus", false},
		{en, "Buses are full", "Buses are full every morning", true},
		{en, "Buses are full", "Buses are not full", false},
		{en, "We need more buses", "We need fewer buses", false},
		{en, "", "", false},
	} {
		if got := c.r.Alike(c.a, c.b); (got > 0.5) != c.same || got != c.r.Alike(c.b, c.a) {
			t.Errorf("Alike(%q, %q) = %.2f", c.a, c.b, got)
		}
	}
}
