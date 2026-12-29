// Package recheck opens again a page that a debate cites and tells whether it still says the same. It goes by rules and calls
// no language model: it looks for figures, so it can tell that a page changed, never that a fact is wrong.
package recheck

import (
	"context"
	"errors"
	"slices"
	"strings"

	"elenchi/internal/documents"
	"elenchi/internal/doi"
	"elenchi/internal/webpage"
)

type Outcome string

const (
	Same         Outcome = "SAME"
	There        Outcome = "THERE"   // with no figure to look for
	Missing      Outcome = "MISSING" // figures that it gave before
	Unverifiable Outcome = "UNVERIFIABLE"
	Retracted    Outcome = "RETRACTED"
)

// Trouble says why nothing can be said of a page.
type Trouble string

const (
	Gone       Trouble = "GONE"
	Silent     Trouble = "SILENT"     // the site does not answer, or refuses
	Unreadable Trouble = "UNREADABLE" // a scan, or a page that its scripts write
	NotFound   Trouble = "NOT_FOUND"  // the page never gave the figures to this program
)

// Pages copies a page of the web; Publications knows which ones were retracted.
type Pages interface {
	Copy(ctx context.Context, address string) (webpage.Page, error)
}
type Publications interface {
	Find(ctx context.Context, doi string) (doi.Work, error)
}

type Reader struct {
	Pages        Pages        // nil when this server opens no page
	Publications Publications // nil when it asks nothing about them
}

// Watch is what to look for. Before gives the figures that the first reading found, if there was one.
type Watch struct {
	Measure  string
	URL      string
	SpareURL string
	Before   []string
}

type Reading struct {
	Outcome Outcome
	Trouble Trouble
	Figures []string // those found
	Missing []string
	Passage string
	URL     string // the one that was read
}

const maxPassage = 400 // runes

// Read never fails: what goes wrong is what there is to say.
func (r Reader) Read(ctx context.Context, w Watch) Reading {
	if id := doi.In(w.URL); id != "" && r.Publications != nil {
		if p, err := r.Publications.Find(ctx, id); err == nil && p.Retracted {
			return Reading{Outcome: Retracted, URL: w.URL}
		}
	}
	at, passages, trouble := r.either(ctx, w)
	if trouble != "" {
		return Reading{Outcome: Unverifiable, Trouble: trouble, URL: at}
	}
	wanted, first := w.Before, len(w.Before) == 0
	if first {
		wanted = Figures(w.Measure)
	}
	if len(wanted) == 0 {
		return Reading{Outcome: There, URL: at}
	}
	out := Reading{Outcome: Same, URL: at}
	there, best := map[string]bool{}, 0
	for _, p := range passages {
		n := 0
		for _, f := range Figures(p) {
			there[f] = true
			if slices.Contains(wanted, f) {
				n++
			}
		}
		if n > best {
			best, out.Passage = n, around(p, wanted)
		}
	}
	for _, f := range wanted {
		if there[f] {
			out.Figures = append(out.Figures, f)
		} else if !first {
			out.Missing = append(out.Missing, f)
		}
	}
	switch {
	case first && len(out.Figures) == 0: // no way to tell whether the page changed since or is read otherwise here
		return Reading{Outcome: Unverifiable, Trouble: NotFound, URL: at}
	case len(out.Missing) > 0:
		out.Outcome = Missing
	}
	return out
}

// either opens the first page, or the other one when it cannot be read.
func (r Reader) either(ctx context.Context, w Watch) (string, []string, Trouble) {
	passages, trouble := r.open(ctx, w.URL)
	if trouble != "" && w.SpareURL != "" {
		if found, bad := r.open(ctx, w.SpareURL); bad == "" {
			return w.SpareURL, found, ""
		}
	}
	return w.URL, passages, trouble
}

func (r Reader) open(ctx context.Context, at string) ([]string, Trouble) {
	if r.Pages == nil {
		return nil, Silent
	}
	p, err := r.Pages.Copy(ctx, at)
	switch {
	case errors.Is(err, webpage.ErrGone):
		return nil, Gone
	case errors.Is(err, webpage.ErrKind), errors.Is(err, webpage.ErrTooBig):
		return nil, Unreadable
	case err != nil:
		return nil, Silent
	}
	var d documents.Document
	if p.PDF {
		d, err = documents.Read(ctx, "page.pdf", p.Data)
	} else {
		d, _, err = documents.ReadPage(ctx, p.ContentType, p.Data)
	}
	if err != nil {
		return nil, Unreadable
	}
	out := make([]string, len(d.Passages))
	for i, s := range d.Passages {
		out[i] = s.Text
	}
	return out, ""
}

// around cuts a long passage to the words that surround the first figure looked for.
func around(p string, wanted []string) string {
	p = strings.Join(strings.Fields(p), " ")
	r := []rune(p)
	if len(r) <= maxPassage {
		return p
	}
	at := 0
	for _, m := range number.FindAllStringIndex(spaced.Replace(p), -1) {
		if slices.ContainsFunc(Figures(spaced.Replace(p)[m[0]:m[1]]), func(f string) bool { return slices.Contains(wanted, f) }) {
			at = len([]rune(spaced.Replace(p)[:m[0]]))
			break
		}
	}
	from := max(0, min(at-maxPassage/3, len(r)-maxPassage))
	cut := string(r[from : from+maxPassage])
	if from > 0 {
		_, cut, _ = strings.Cut(cut, " ")
		cut = "… " + cut
	}
	if from+maxPassage < len(r) {
		cut = cut[:strings.LastIndex(cut, " ")] + " …"
	}
	return cut
}
