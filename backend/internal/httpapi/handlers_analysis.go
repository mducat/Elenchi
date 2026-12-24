package httpapi

import (
	"context"
	"slices"
	"strings"
	"sync"

	"github.com/google/uuid"

	"elenchi/analysis"
	"elenchi/analysis/argument"
	"elenchi/analysis/match"
	api "elenchi/internal/apigen"
	"elenchi/internal/db"
	"elenchi/internal/vocabulary"
)

// maxPreviewed bounds how many public statements a previewed text is compared with.
const maxPreviewed = 2000

// frenchAnalyzer reads with the common dictionary: a preview belongs to no debate.
var frenchAnalyzer = sync.OnceValues(func() (*analysis.Analyzer, error) { return analysis.French() })

// publicIndex keeps the public statements analysed, as long as they stay the same.
type publicIndex struct {
	mu    sync.Mutex
	rows  []db.ListPublicStatementsRow
	index *analysis.Index
}

func (p *publicIndex) of(a *analysis.Analyzer, rows []db.ListPublicStatementsRow) *analysis.Index {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.index != nil && slices.Equal(p.rows, rows) {
		return p.index
	}
	var statements []analysis.Statement
	seen := map[uuid.UUID]bool{}
	for _, r := range rows {
		if !seen[r.ID] {
			seen[r.ID] = true
			statements = append(statements, analysis.Statement{ID: r.ID.String(), Text: r.Text})
		}
	}
	p.rows, p.index = rows, a.Index(statements)
	return p.index
}

// PreviewAnalysis shows what the rules read in a text, without keeping anything.
func (s *Server) PreviewAnalysis(ctx context.Context, req api.PreviewAnalysisRequestObject) (api.PreviewAnalysisResponseObject, error) {
	text := req.Body.Text
	language := "fr"
	if req.Body.Language != nil {
		language = strings.ToLower(*req.Body.Language)
	}
	out := api.PreviewAnalysis200JSONResponse{Claims: []api.AnalysisClaim{}, Links: []api.AnalysisLink{}, Matches: []api.AnalysisMatch{}}
	french := vocabulary.Supports(language)
	var a *analysis.Analyzer
	read := argument.English().Read
	if french {
		var err error
		if a, err = frenchAnalyzer(); err != nil {
			return nil, err
		}
		read = a.Read
	}
	b := read(text)
	for _, c := range b.Claims {
		out.Claims = append(out.Claims, api.AnalysisClaim{Start: c.Start, End: c.End, Text: c.Text})
	}
	for _, l := range b.Links {
		out.Links = append(out.Links, api.AnalysisLink{Kind: api.AnalysisLinkKind(l.Kind), From: l.From, To: l.To, Cue: l.Cue})
	}
	if !french || len(b.Claims) == 0 {
		return out, nil
	}
	rows, err := s.Store.Q.ListPublicStatements(ctx, db.ListPublicStatementsParams{Language: "fr", MaxResults: maxPreviewed})
	if err != nil {
		return nil, err
	}
	out.Debate, out.Matches = closestDebate(b.Claims, s.public.of(a, rows), rows)
	return out, nil
}

// previewVerdicts are what a preview reports, the most telling first.
var previewVerdicts = []match.Verdict{match.Same, match.Opposite, match.Quantity, match.Refines}

// closestDebate picks the debate that shares the most claims with the text, the one with the
// latest statement when several do, and the closest statement it holds for each claim.
func closestDebate(claims []argument.Claim, index *analysis.Index, rows []db.ListPublicStatementsRow) (*api.AnalysisDebate, []api.AnalysisMatch) {
	debates := map[string][]uuid.UUID{} // by statement
	titles := map[uuid.UUID]string{}
	var order []uuid.UUID
	for _, r := range rows {
		debates[r.ID.String()] = append(debates[r.ID.String()], r.DebateID)
		if _, ok := titles[r.DebateID]; !ok {
			titles[r.DebateID] = r.DebateTitle
			order = append(order, r.DebateID)
		}
	}
	found := map[uuid.UUID][]api.AnalysisMatch{}
	for i, c := range claims {
		links := index.Find(c.Text)
		done := map[uuid.UUID]bool{}
		for _, v := range previewVerdicts {
			for _, l := range links {
				if l.Verdict != v {
					continue
				}
				for _, d := range debates[l.Statement.ID] {
					if !done[d] {
						done[d] = true
						found[d] = append(found[d], api.AnalysisMatch{Claim: i, StatementId: uuid.MustParse(l.Statement.ID), Text: l.Statement.Text, Verdict: api.AnalysisMatchVerdict(v)})
					}
				}
			}
		}
	}
	var best uuid.UUID
	for _, d := range order {
		if len(found[d]) > len(found[best]) {
			best = d
		}
	}
	if best == uuid.Nil {
		return nil, []api.AnalysisMatch{}
	}
	return &api.AnalysisDebate{Id: best, Title: titles[best]}, found[best]
}
