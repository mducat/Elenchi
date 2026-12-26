package httpapi

import (
	"context"

	"github.com/google/uuid"

	api "elenchi/internal/apigen"
	"elenchi/internal/db"
)

// awaits reports whether a proposal is still to decide on.
func awaits(sg db.Suggestion) bool {
	return sg.Status == db.SuggestionStatusPENDING || sg.Status == db.SuggestionStatusDEFERRED
}

func (s *Server) ListSuggestions(ctx context.Context, req api.ListSuggestionsRequestObject) (api.ListSuggestionsResponseObject, error) {
	c, err := s.Store.Q.GetContribution(ctx, req.ContributionId)
	if err != nil {
		return nil, err
	}
	if _, err := s.readableDebate(ctx, c.DebateID); err != nil {
		return nil, err
	}
	// They quote the post: nobody reads them once it is gone, and few when it is hidden.
	u, ok := currentUser(ctx)
	theirs := ok && (c.AuthorID == u.ID || isReviewer(u))
	if c.WithdrawnAt.Valid || c.RedactedAt.Valid || !theirs && s.hiddenSet(ctx, s.Store.Q, "contribution", []uuid.UUID{c.ID})[c.ID] {
		return api.ListSuggestions200JSONResponse{}, nil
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
