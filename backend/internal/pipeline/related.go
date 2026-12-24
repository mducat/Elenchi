package pipeline

import (
	"context"

	"elenchi/analysis"
	"elenchi/analysis/argument"
	"elenchi/analysis/match"
	"elenchi/internal/db"
	"elenchi/internal/extraction"
	"elenchi/internal/vocabulary"
)

// maxRead bounds how many statements of a debate are compared with a new claim.
const maxRead = 2000

// maxAnalysed bounds how many statements are proposed for one claim.
const maxAnalysed = 3

// debateReader compares claims with the statements of one debate, with its vocabulary.
// The zero value knows nothing and finds nothing.
type debateReader struct {
	analyzer *analysis.Analyzer
	index    *analysis.Index
	kinds    map[string]db.StatementKind
	links    map[string][]analysis.Link // by claim: each is searched once
}

// reader prepares the comparison for a post. The breakdown does not depend on it: on a
// failure, or in a language the module does not read, only lexical similarity remains.
func (e *Extractor) reader(ctx context.Context, c db.Contribution) debateReader {
	if !vocabulary.Supports(c.Language) {
		return debateReader{}
	}
	a, err := vocabulary.Analyzer(ctx, e.Store.Q, c.DebateID)
	if err != nil {
		e.Log.Error("text analysis unavailable", "debate_id", c.DebateID, "err", err)
		return debateReader{}
	}
	rows, err := e.Store.Q.ListDebateStatements(ctx, db.ListDebateStatementsParams{DebateID: c.DebateID, Limit: maxRead})
	if err != nil {
		e.Log.Error("text analysis unavailable", "debate_id", c.DebateID, "err", err)
		return debateReader{}
	}
	r := debateReader{analyzer: a, kinds: map[string]db.StatementKind{}, links: map[string][]analysis.Link{}}
	var statements []analysis.Statement
	for _, s := range rows {
		if !vocabulary.Supports(s.Language) || s.Status == db.EditorialStatusRETRACTED {
			continue
		}
		id := s.ID.String()
		statements = append(statements, analysis.Statement{ID: id, Text: s.Text})
		r.kinds[id] = s.Kind
	}
	r.index = a.Index(statements)
	return r
}

// same lists the statements that say the same thing as a claim, or that thing more or
// less precisely. Contraries and other figures are different claims.
func (r debateReader) same(claim string) []analysis.Link {
	return r.linked(claim, match.Same, match.Refines)
}

// contrary lists the statements a claim contradicts, or gives another figure for.
func (r debateReader) contrary(claim string) []analysis.Link {
	return r.linked(claim, match.Opposite, match.Quantity)
}

// rules break a post down with the dictionary, or are nil without one.
func (r debateReader) rules() extraction.Reader {
	if r.analyzer == nil {
		return nil
	}
	return r.analyzer
}

// answered tells which of some claims a post answers, from its words, or -1.
func (r debateReader) answered(c db.Contribution, claims []candidate) int {
	texts := make([]string, len(claims))
	for i, x := range claims {
		texts[i] = x.Text
	}
	if r.analyzer == nil {
		return argument.English().Answered(c.Text, texts, nil)
	}
	return r.analyzer.Answered(c.Text, texts)
}

// alike tells how much a claim read in a post looks like one it made before, from 0 to 2: above
// one half, it is likely the same in other words. The passages count as much as the claims, which
// the rules complete in the same way: "trop cher" and "dangereux" would share their subject.
func (r debateReader) alike(text, quote string, s extraction.Span) float64 {
	rules := argument.English()
	if r.analyzer != nil {
		rules = argument.French(nil)
	}
	score := (rules.Alike(text, s.CanonicalText) + rules.Alike(quote, s.Quote)) / 2
	if r.analyzer == nil {
		return score
	}
	switch r.analyzer.Compare(text, s.CanonicalText).Verdict {
	case match.Same, match.Refines:
		return 1 + score
	case match.Opposite:
		return 0
	}
	return score
}

func (r debateReader) linked(claim string, verdicts ...match.Verdict) []analysis.Link {
	if r.analyzer == nil {
		return nil
	}
	var out []analysis.Link
	seen := map[string]bool{}
	links, ok := r.links[claim]
	if !ok {
		links = r.index.Find(claim)
		r.links[claim] = links
	}
	for _, want := range verdicts {
		for _, l := range links {
			if l.Verdict == want && !seen[l.Statement.ID] && len(out) < maxAnalysed {
				seen[l.Statement.ID] = true
				out = append(out, l)
			}
		}
	}
	return out
}

// contradicts reports whether two texts that look alike state opposite things or other
// figures: similar letters, but not a duplicate.
func (r debateReader) contradicts(a, b string) bool {
	if r.analyzer == nil {
		return false
	}
	v := r.analyzer.Compare(a, b).Verdict
	return v == match.Opposite || v == match.Quantity
}
