package httpapi

import (
	"context"

	"github.com/google/uuid"

	api "elenchi/internal/apigen"
	"elenchi/internal/db"
	"elenchi/internal/words"
)

// What somebody accepts: a claim, or an argument with the claims it links. It is theirs alone.
// Nobody else can read it, it changes nothing in the debate, and it is no review, which only says
// that an argument is well formed. An acceptance holds for the words that were accepted.

func (s *Server) AcceptStatement(ctx context.Context, req api.AcceptStatementRequestObject) (api.AcceptStatementResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	seen, err := s.Store.Q.GetStatement(ctx, req.StatementId)
	if err != nil {
		return nil, err
	}
	now, err := s.Store.Q.GetCurrentStatement(ctx, seen.ID)
	if err != nil {
		return nil, err
	}
	if now.Status == db.EditorialStatusRETRACTED {
		return nil, errClaimWithdrawn()
	}
	if !words.Same(seen.Text, now.Text) {
		return nil, errConflict("claim_reworded", "this claim was reworded: read it again first")
	}
	return api.AcceptStatement204Response{}, s.Store.Q.AcceptClaim(ctx, db.AcceptClaimParams{UserID: u.ID, CanonicalID: now.CanonicalID.UUID})
}

func (s *Server) UnacceptStatement(ctx context.Context, req api.UnacceptStatementRequestObject) (api.UnacceptStatementResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	return api.UnacceptStatement204Response{}, s.Store.Q.UnacceptClaim(ctx, db.UnacceptClaimParams{UserID: u.ID, StatementID: req.StatementId})
}

func (s *Server) AcceptInference(ctx context.Context, req api.AcceptInferenceRequestObject) (api.AcceptInferenceResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	inf, err := s.Store.Q.GetInference(ctx, req.InferenceId)
	if err != nil {
		return nil, err
	}
	out, err := s.Store.Q.ArgumentWithdrawn(ctx, inf.ID)
	if err != nil {
		return nil, err
	}
	if out || inf.ReviewStatus == db.ReviewStatusREJECTED {
		return nil, errConflict("argument_out", "this argument is not in the debate any more")
	}
	return api.AcceptInference204Response{}, s.Store.Q.AcceptArgument(ctx, db.AcceptArgumentParams{UserID: u.ID, InferenceID: inf.ID})
}

func (s *Server) UnacceptInference(ctx context.Context, req api.UnacceptInferenceRequestObject) (api.UnacceptInferenceResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	return api.UnacceptInference204Response{}, s.Store.Q.UnacceptArgument(ctx, db.UnacceptArgumentParams{UserID: u.ID, InferenceID: req.InferenceId})
}

func (s *Server) ListAcceptances(ctx context.Context, _ api.ListAcceptancesRequestObject) (api.ListAcceptancesResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	out, err := s.acceptedBy(ctx, u)
	if err != nil {
		return nil, err
	}
	return api.ListAcceptances200JSONResponse(out), nil
}

// acceptedBy lists what the caller accepts in the debates they can still read.
func (s *Server) acceptedBy(ctx context.Context, u db.AppUser) ([]api.AcceptedInDebate, error) {
	args, err := s.Store.Q.ListAcceptedArguments(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	claims, err := s.Store.Q.ListAcceptedClaims(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	var versions []uuid.UUID
	for _, a := range args {
		versions = append(versions, a.ID, a.FormerID)
	}
	for _, c := range claims {
		versions = append(versions, c.ID, c.FormerID)
	}
	hidden := s.hiddenSet(ctx, s.Store.Q, "statement", versions)
	claim := func(id, canonical uuid.UUID, text string, status db.EditorialStatus, former uuid.UUID, formerText string) api.AcceptedClaim {
		c := api.AcceptedClaim{Id: id, CanonicalId: canonical, Text: text, Withdrawn: status == db.EditorialStatusRETRACTED}
		if hidden[id] {
			c.Text = hiddenText(ctx)
		}
		if !words.Same(text, formerText) {
			if hidden[former] {
				formerText = hiddenText(ctx)
			}
			c.Former = &formerText
		}
		return c
	}

	out := []api.AcceptedInDebate{}
	at := map[uuid.UUID]int{} // by debate; -1 for one that the caller cannot read any more
	in := func(debate uuid.UUID, title string) (*api.AcceptedInDebate, error) {
		i, known := at[debate]
		if !known {
			a, err := s.accessTo(ctx, debate)
			if err != nil {
				return nil, err
			}
			if i = -1; a.visible {
				i = len(out)
				out = append(out, api.AcceptedInDebate{Debate: api.DebateRef{Id: debate, Title: title},
					Arguments: []api.AcceptedArgument{}, Claims: []api.AcceptedClaim{}})
			}
			at[debate] = i
		}
		if i < 0 {
			return nil, nil
		}
		return &out[i], nil
	}
	for _, a := range args {
		d, err := in(a.DebateID, a.DebateTitle)
		if err != nil {
			return nil, err
		}
		if d == nil {
			continue
		}
		if n := len(d.Arguments); n == 0 || d.Arguments[n-1].Id != a.InferenceID {
			d.Arguments = append(d.Arguments, api.AcceptedArgument{Id: a.InferenceID, Scheme: a.Scheme,
				ReviewStatus: api.ReviewStatus(a.ReviewStatus), Premises: []api.AcceptedClaim{}, AcceptedAt: ts(a.AcceptedAt)})
		}
		arg := &d.Arguments[len(d.Arguments)-1]
		c := claim(a.ID, a.CanonicalID, a.Text, a.Status, a.FormerID, a.FormerText)
		if a.Concludes {
			arg.Conclusion = c
			continue
		}
		if a.OwnScheme != "" {
			c.Scheme = &a.OwnScheme
		}
		arg.Premises = append(arg.Premises, c)
	}
	for _, c := range claims {
		d, err := in(c.DebateID, c.DebateTitle)
		if err != nil {
			return nil, err
		}
		if d != nil {
			d.Claims = append(d.Claims, claim(c.ID, c.CanonicalID, c.Text, c.Status, c.FormerID, c.FormerText))
		}
	}
	return out, nil
}
