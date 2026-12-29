package httpapi

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"

	api "elenchi/internal/apigen"
	"elenchi/internal/db"
	"elenchi/internal/events"
	"elenchi/internal/pg"
)

// The rules that can change from one debate to another, and those that can change from one person to
// another. The first hold for everybody in the debate, the second for that person alone. What was
// never changed has the defaults below, which can then evolve. Rules that decide what a synthesis
// means or what stays private are no settings: they are the same everywhere.

var allGaps = []api.LLMGapKind{api.LLMGapKindANSWER, api.LLMGapKindREASON, api.LLMGapKindOBJECTION, api.LLMGapKindREPLY, api.LLMGapKindQUESTION,
	api.LLMGapKindMEANING, api.LLMGapKindIMPLICATION}

func debateSettings(d db.Debate) api.DebateSettings {
	out := api.DebateSettings{Participants: api.BOTH, Conclude: api.RUNNERS, Reopen: api.ANYONE, Themes: api.RUNNERS, Reword: api.RUNNERS, Repeats: api.RULES}
	_ = json.Unmarshal(d.Settings, &out) // written below
	if out.LlmGaps == nil {
		out.LlmGaps = append([]api.LLMGapKind{}, allGaps...)
	}
	if out.FactChecks == nil {
		n := defaultChecks
		out.FactChecks = &n
	}
	if out.StartingFacts == nil { // whoever wanted nothing looked up online did not hear of this
		looks := *out.FactChecks > 0
		out.StartingFacts = &looks
	}
	if out.Calculation == nil {
		yes := true
		out.Calculation = &yes
	}
	return out
}

// modelsOnly tells whether people cannot write in a debate, for now.
func modelsOnly(d db.Debate) bool { return debateSettings(d).Participants == api.MODELS }

// checkParticipants refuses a debate in which nobody could write.
func checkParticipants(s api.DebateSettings) error {
	if s.Participants == api.MODELS && len(s.LlmGaps) == 0 {
		return errBadRequest("nobody_writes", "a debate of models lets them write something")
	}
	return nil
}

func userSettings(u db.AppUser) api.UserSettings {
	out := api.UserSettings{LlmProposals: true, TellConclusions: true, TellRepeats: true, ListOrder: api.DEVELOPED, ListLength: 8}
	_ = json.Unmarshal(u.Settings, &out)
	return out
}

func (s *Server) SetDebateSettings(ctx context.Context, req api.SetDebateSettingsRequestObject) (api.SetDebateSettingsResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	d, err := s.unconcluded(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	if !s.debateView(ctx, d).CanSet {
		return nil, errForbidden("cannot_set", "only whoever opened the debate, a reviewer or a moderator of its group can change its rules")
	}
	if err := checkParticipants(*req.Body); err != nil {
		return nil, err
	}
	settings, err := json.Marshal(req.Body)
	if err != nil {
		return nil, err
	}
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		if d, err = q.LockDebate(ctx, d.ID); err != nil {
			return err
		}
		if d.ConcludedAt.Valid { // meanwhile
			return errDebateConcluded()
		}
		if d, err = q.SetDebateSettings(ctx, db.SetDebateSettingsParams{ID: d.ID, Settings: settings}); err != nil {
			return err
		}
		if !modelsOnly(d) {
			if err = stopExchanges(ctx, q, d); err != nil {
				return err
			}
		}
		return events.Append(ctx, q, service, events.Event{Type: events.DebateSettingsChanged, AggregateType: "debate",
			AggregateID: d.ID, Actor: pg.UUID(u.ID), Payload: map[string]any{"settings": req.Body}})
	})
	if err != nil {
		return nil, err
	}
	return api.SetDebateSettings200JSONResponse(s.debateView(ctx, d)), nil
}

func (s *Server) SetMySettings(ctx context.Context, req api.SetMySettingsRequestObject) (api.SetMySettingsResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	settings, err := json.Marshal(req.Body)
	if err != nil {
		return nil, err
	}
	if u, err = s.Store.Q.SetUserSettings(ctx, db.SetUserSettingsParams{ID: u.ID, Settings: settings}); err != nil {
		return nil, err
	}
	return api.SetMySettings200JSONResponse(s.userView(ctx, u)), nil
}

// acceptOwnClaim accepts a claim for who just wrote it, if they asked for that. What they only took up,
// from a language model or from a deduction, is not what they wrote, nor is a possible answer that
// they list. Must run in a tx.
func acceptOwnClaim(ctx context.Context, q *db.Queries, u db.AppUser, st db.Statement) error {
	if !userSettings(u).AcceptOwn {
		return nil
	}
	return q.AcceptClaim(ctx, db.AcceptClaimParams{UserID: u.ID, CanonicalID: st.CanonicalID.UUID})
}

// acceptOwnArgument does it for an argument, with its claims.
func acceptOwnArgument(ctx context.Context, q *db.Queries, u db.AppUser, inference uuid.UUID) error {
	if !userSettings(u).AcceptOwn {
		return nil
	}
	return q.AcceptArgument(ctx, db.AcceptArgumentParams{UserID: u.ID, InferenceID: inference})
}
