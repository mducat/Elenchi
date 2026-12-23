package analysis

import (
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
