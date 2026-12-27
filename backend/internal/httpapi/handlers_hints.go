package httpapi

import (
	"context"

	"github.com/google/uuid"

	api "elenchi/internal/apigen"
	"elenchi/internal/argumentation"
	"elenchi/internal/store"
	"elenchi/internal/vocabulary"
)

// maxHinted bounds how many arguments of a debate are read for hints.
const maxHinted = 500

// ListArgumentHints tells what rules notice in the arguments of a debate. Readers judge: nothing is computed from it.
func (s *Server) ListArgumentHints(ctx context.Context, req api.ListArgumentHintsRequestObject) (api.ListArgumentHintsResponseObject, error) {
	d, err := s.readableDebate(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	out := api.ListArgumentHints200JSONResponse{}
	if !vocabulary.Supports(d.Language) {
		return out, nil
	}
	snap, err := store.LoadSnapshot(ctx, s.Store.Q, d.ID)
	if err != nil {
		return nil, err
	}
	s.maskSnapshot(ctx, s.Store.Q, snap)
	a, err := vocabulary.Analyzer(ctx, s.Store.Q, d.ID)
	if err != nil {
		return nil, err
	}
	statements, find := snap.StatementByID(), argumentation.Finder(snap)
	for _, inf := range snap.Inferences[:min(len(snap.Inferences), maxHinted)] {
		if !kept(inf.Status) {
			continue
		}
		conclusion := find(inf.ConclusionID)
		var reasons []string
		hint := api.ArgumentHint{Argument: uuid.MustParse(inf.ID), Premises: []uuid.UUID{}}
		readable := statements[conclusion].Text != "" && statements[conclusion].Text != hiddenText(ctx)
		for _, p := range inf.Premises {
			id := find(p)
			text := statements[id].Text
			if readable = readable && text != "" && text != hiddenText(ctx); !readable {
				break
			}
			reasons = append(reasons, text)
			hint.Premises = append(hint.Premises, uuid.MustParse(id))
		}
		if !readable {
			continue
		}
		hint.Conclusion = uuid.MustParse(conclusion)
		if a.Unlinked(reasons, statements[conclusion].Text) {
			hint.Kind = api.NOLINK
			out = append(out, hint)
		}
		for _, r := range reasons {
			if words := a.Case(r); words != "" {
				hint.Kind, hint.Words = api.EXAMPLE, &words
				out = append(out, hint)
				break
			}
		}
	}
	return out, nil
}
