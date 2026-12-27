package recheck

import (
	"context"
	"regexp"
	"slices"
	"strings"
)

var word = regexp.MustCompile(`20\d\d|\p{L}{4,}`)

// Find opens a page where a figure is awaited, and gives the passage that says the most of the words of its measure beside a
// figure, if one says half of them. It does not tell which figure is the right one, nor even that it is there.
func (r Reader) Find(ctx context.Context, w Watch) Reading {
	at, passages, trouble := r.either(ctx, w)
	if trouble != "" {
		return Reading{Outcome: Unverifiable, Trouble: trouble, URL: at}
	}
	out := Reading{Outcome: There, URL: at}
	wanted, best := words(w.Measure), 0
	for _, p := range passages {
		figures := slices.DeleteFunc(Figures(p), isYear)
		if len(figures) == 0 {
			continue
		}
		n := 0
		for _, said := range words(p) {
			if slices.Contains(wanted, said) {
				n++
			}
		}
		if n > best && 2*n >= len(wanted) {
			best, out.Passage = n, around(p, figures)
		}
	}
	return out
}

// words gives the longer words of a text and its years, each once.
func words(text string) []string {
	out := word.FindAllString(strings.ToLower(text), -1)
	slices.Sort(out)
	return slices.Compact(out)
}
