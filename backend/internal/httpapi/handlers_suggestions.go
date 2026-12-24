package httpapi

import (
	"context"

	api "elenchi/internal/apigen"
)

func (s *Server) ListSuggestions(ctx context.Context, req api.ListSuggestionsRequestObject) (api.ListSuggestionsResponseObject, error) {
	c, err := s.Store.Q.GetContribution(ctx, req.ContributionId)
	if err != nil {
		return nil, err
	}
	if _, err := s.readableDebate(ctx, c.DebateID); err != nil {
		return nil, err
	}
	rows, err := s.Store.Q.ListSuggestionsByContribution(ctx, c.ID)
	if err != nil {
		return nil, err
	}
	out := make([]api.Suggestion, 0, len(rows))
	for _, r := range rows {
		out = append(out, toSuggestion(r))
	}
	return api.ListSuggestions200JSONResponse(out), nil
}
