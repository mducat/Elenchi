package httpapi

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	api "elenchi/internal/apigen"
	"elenchi/internal/argumentation"
	"elenchi/internal/auth"
	"elenchi/internal/db"
	"elenchi/internal/i18n"
	"elenchi/internal/pg"
	"elenchi/internal/snapshot"
	"elenchi/internal/store"
)

// An exchange has three agents debate in turn in a debate of models: one for an answer, one against
// it, and a moderator. They run outside, with scripts/agents.py, which wakes each when its turn comes.
// The server decides whose turn it is, what a role may write and when to stop, so that no agent can
// make it last. The three share one key, made for the exchange: the turn says which of them writes.

const (
	maxPerTurn      = 5  // claims
	turnsPerSummary = 4  // of the two sides, between two turns of the moderator
	longExchange    = 20 // turns: from there, each side has two turns to define the concepts, instead of one
)

// nextTurn tells who speaks after some turns, and whether that turn is the last. The moderator
// speaks first, to give directions. In a debate that defines its concepts first, so do the two sides, and these
// turns count like the others.
func nextTurn(turns []db.LlmTurn, limit int, defining bool) api.LLMNextTurn {
	next := api.LLMNextTurn{Number: len(turns) + 1, Role: api.RoleModerator, Phase: api.PhaseArgue}
	sides := 0 // since the moderator spoke
	for _, t := range turns {
		if sides++; api.LLMRole(t.Role) == api.RoleModerator {
			sides = 0
		}
	}
	left := limit - len(turns) // each side speaks as often as the other, then the moderator sums up
	switch {
	case len(turns) == 0:
	case sides >= turnsPerSummary:
		next.Last = left < 4 || silent(turns)
	case sides%2 == 0 && (left < 3 || silent(turns)):
		next.Last = true
	case sides%2 == 0:
		next.Role = api.RoleFor
	default:
		next.Role = api.RoleAgainst
	}
	if defining && next.Role != api.RoleModerator {
		next.Phase = api.PhaseDefine
	}
	return next
}

// defined tells whether the two sides have said what the concepts mean, and can argue.
func defined(turns []db.LlmTurn, limit int) bool {
	turns = slices.DeleteFunc(slices.Clone(turns), func(t db.LlmTurn) bool { return !t.Defining })
	n, most := len(turns), 2
	if limit >= longExchange {
		most = 4
	}
	return n > 0 && n%2 == 0 && (n >= most || turns[n-1].Written+turns[n-2].Written == 0)
}

// silent tells whether neither side had anything to add when they last argued.
func silent(turns []db.LlmTurn) bool {
	n := len(turns)
	return n >= 2 && !slices.ContainsFunc(turns[n-2:], func(t db.LlmTurn) bool {
		return t.Written > 0 || t.Defining || api.LLMRole(t.Role) == api.RoleModerator
	})
}

// answerOf finds the answer that an exchange is about, or "" while there is none.
func answerOf(x db.LlmExchange, snap *snapshot.Snapshot) string {
	for _, st := range snap.Statements {
		if x.StatementID.Valid && st.CanonicalID == x.StatementID.UUID.String() {
			return argumentation.Finder(snap)(st.ID)
		}
	}
	return ""
}

func turnsOf(ctx context.Context, q *db.Queries, x db.LlmExchange) ([]db.LlmTurn, error) {
	all, err := q.ListDebateTurns(ctx, x.DebateID)
	return slices.DeleteFunc(all, func(t db.LlmTurn) bool { return t.ExchangeID != x.ID }), err
}

// turn is the one in progress in the exchange that a key was made for.
type turn struct {
	exchange db.LlmExchange
	next     api.LLMNextTurn
	turns    []db.LlmTurn
	silent   bool // both sides were, before it
	written  int
}

// turnOf is nil for a key that was not made for an exchange.
func turnOf(ctx context.Context, q *db.Queries, key db.LlmKey, d db.Debate) (*turn, error) {
	x, err := q.ExchangeOfKey(ctx, key.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if x.DebateID != d.ID {
		return nil, errForbidden("exchange_elsewhere", "this key was made for an exchange in another debate")
	}
	if x.EndedAt.Valid {
		return nil, errConflict("exchange_over", "the exchange that this key was made for is over")
	}
	turns, err := turnsOf(ctx, q, x)
	if err != nil {
		return nil, err
	}
	written, err := q.CountWrittenSinceTurn(ctx, db.CountWrittenSinceTurnParams{KeyID: key.ID, ExchangeID: x.ID})
	return &turn{x, nextTurn(turns, int(x.MaxTurns), debateSettings(d).Defining), turns, silent(turns), int(written)}, err
}

// may refuses what the role whose turn it is does not write.
func (t *turn) may(kind api.LLMGapKind, target uuid.NullUUID, snap *snapshot.Snapshot) error {
	if t == nil {
		return nil
	}
	if t.written >= maxPerTurn {
		return errConflict("turn_full", "enough was written in this turn: end it")
	}
	about := target.Valid && target.UUID.String() == answerOf(t.exchange, snap)
	var ok bool
	switch t.next.Role {
	case api.RoleFor:
		ok = kind != api.LLMGapKindANSWER && !(about && kind == api.LLMGapKindOBJECTION)
	case api.RoleAgainst:
		ok = kind != api.LLMGapKindANSWER && !(about && kind == api.LLMGapKindREASON)
	case api.RoleModerator:
		ok = kind == api.LLMGapKindANSWER && t.written == 0 && !t.next.Last
	}
	if !ok {
		return errForbidden("not_your_role", "it is the turn of "+string(t.next.Role)+", which does not write this")
	}
	return nil
}

func (t *turn) stored() pgtype.Text {
	if t == nil {
		return pgtype.Text{}
	}
	return pg.Text(string(t.next.Role))
}

// inRole names a model with the part it played, in the language of the reader.
func inRole(ctx context.Context, model, role string) string {
	names := map[string][2]string{"FOR": {"for", "pour"}, "AGAINST": {"against", "contre"}, "MODERATOR": {"moderator", "modérateur"}}
	name, ok := names[role]
	if !ok || model == "" {
		return model
	}
	if i18n.FromContext(ctx) == i18n.FR {
		return model + " (" + name[1] + ")"
	}
	return model + " (" + name[0] + ")"
}

// exchangesOf reads the exchanges of a debate, the latest first.
func (s *Server) exchangesOf(ctx context.Context, q *db.Queries, d db.Debate) ([]api.LLMExchange, error) {
	out := []api.LLMExchange{}
	rows, err := q.ListExchanges(ctx, d.ID)
	if err != nil || len(rows) == 0 {
		return out, err
	}
	turns, err := q.ListDebateTurns(ctx, d.ID)
	if err != nil {
		return nil, err
	}
	snap, err := store.LoadSnapshot(ctx, q, d.ID)
	if err != nil {
		return nil, err
	}
	s.maskSnapshot(ctx, snap)
	u, signedIn := currentUser(ctx)
	runs := s.debateView(ctx, d).CanSet
	for _, r := range rows {
		x := r.LlmExchange
		v := api.LLMExchange{Id: x.ID, DebateId: d.ID, Model: r.Model, Answer: claimRef(snap.StatementByID(), answerOf(x, snap)), MaxTurns: int(x.MaxTurns),
			Turns: []api.LLMTurn{}, CreatedAt: ts(x.CreatedAt), EndedAt: pg.TimePtr(x.EndedAt)}
		if !r.OwnerDeletedAt.Valid {
			v.By = &r.Handle
		}
		var his []db.LlmTurn
		for _, t := range turns {
			if t.ExchangeID == x.ID {
				his = append(his, t)
				granted := []api.ClaimRef{}
				for _, id := range t.Granted {
					if _, ok := snap.StatementByID()[id.String()]; ok {
						granted = append(granted, *claimRef(snap.StatementByID(), id.String()))
					}
				}
				v.Turns = append(v.Turns, api.LLMTurn{Number: int(t.Number), Role: api.LLMRole(t.Role), Written: int(t.Written), Note: pg.StrPtr(t.Note), Directions: t.Directions, Granted: granted, CreatedAt: ts(t.CreatedAt)})
			}
		}
		if x.EndedAt.Valid {
			reason := api.LLMExchangeEndReason(x.EndReason.String)
			v.EndReason = &reason
		} else {
			next := nextTurn(his, int(x.MaxTurns), debateSettings(d).Defining)
			v.Next, v.CanStop = &next, signedIn && (runs || r.UserID == u.ID)
		}
		out = append(out, v)
	}
	return out, nil
}

func (s *Server) ListExchanges(ctx context.Context, req api.ListExchangesRequestObject) (api.ListExchangesResponseObject, error) {
	d, err := s.readableDebate(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	out, err := s.exchangesOf(ctx, s.Store.Q, d)
	return api.ListExchanges200JSONResponse(out), err
}

func (s *Server) StartExchange(ctx context.Context, req api.StartExchangeRequestObject) (api.StartExchangeResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	d, err := s.unconcluded(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	model := strings.TrimSpace(req.Body.Model)
	if model == "" {
		return nil, errBadRequest("name_required", "name the model")
	}
	secret := llmKeyPrefix + auth.RandomToken()
	var out api.StartExchange201JSONResponse
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		if d, err = q.LockDebate(ctx, d.ID); err != nil {
			return err
		}
		if d.ConcludedAt.Valid { // meanwhile
			return errDebateConcluded()
		}
		if !modelsOnly(d) {
			return errConflict("not_among_models", "agents take turns in a debate of language models only")
		}
		before, err := q.ListExchanges(ctx, d.ID)
		if err != nil {
			return err
		}
		if len(before) > 0 && !before[0].LlmExchange.EndedAt.Valid {
			return errConflict("exchange_running", "agents already debate here: stop them first")
		}
		snap, err := store.LoadSnapshot(ctx, q, d.ID)
		if err != nil {
			return err
		}
		answers, answer := argumentation.AnswerIDs(snap), uuid.NullUUID{}
		chosen := ""
		if len(answers) > 0 {
			chosen = answers[0]
		}
		if req.Body.Answer != nil {
			if chosen = req.Body.Answer.String(); !slices.Contains(answers, chosen) {
				return errBadRequest("not_an_answer", "choose one of the possible answers of the debate")
			}
		}
		if chosen != "" {
			answer = pg.UUID(uuid.MustParse(snap.StatementByID()[chosen].CanonicalID))
		}
		k, err := q.CreateLLMKey(ctx, db.CreateLLMKeyParams{ID: uuid.New(), UserID: u.ID, Model: model, KeyHash: auth.HashToken(secret)})
		if err != nil {
			return err
		}
		if _, err := q.CreateExchange(ctx, db.CreateExchangeParams{ID: uuid.New(), DebateID: d.ID, KeyID: k.ID, StatementID: answer, MaxTurns: int32(req.Body.MaxTurns)}); err != nil {
			return err
		}
		all, err := s.exchangesOf(ctx, q, d)
		if err != nil {
			return err
		}
		out = api.StartExchange201JSONResponse{Exchange: all[0], Secret: secret}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Server) StopExchange(ctx context.Context, req api.StopExchangeRequestObject) (api.StopExchangeResponseObject, error) {
	if _, err := requireUser(ctx); err != nil {
		return nil, err
	}
	d, err := s.unconcluded(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	all, err := s.exchangesOf(ctx, s.Store.Q, d)
	if err != nil {
		return nil, err
	}
	at := slices.IndexFunc(all, func(x api.LLMExchange) bool { return x.Id == req.ExchangeId })
	if at < 0 {
		return nil, errNotFound("exchange")
	}
	if all[at].EndedAt == nil {
		if !all[at].CanStop {
			return nil, errForbidden("cannot_stop", "only whoever started this exchange or runs the debate can stop it")
		}
		if _, err := s.Store.Q.EndExchange(ctx, db.EndExchangeParams{ID: req.ExchangeId, EndReason: pg.Text(string(api.ExchangeStopped))}); err != nil {
			return nil, err
		}
	}
	return api.StopExchange204Response{}, nil
}

// ---- routes of the agents ------------------------------------------------------------------

// myExchange reads the exchange that a key was made for, over or not.
func (s *Server) myExchange(ctx context.Context) (api.LLMExchange, error) {
	key, ok := currentLLM(ctx)
	if !ok {
		return api.LLMExchange{}, errUnauthenticated()
	}
	x, err := s.Store.Q.ExchangeOfKey(ctx, key.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return api.LLMExchange{}, errNotFound("exchange")
	}
	if err != nil {
		return api.LLMExchange{}, err
	}
	d, err := s.readableDebate(ctx, x.DebateID)
	if err != nil {
		return api.LLMExchange{}, err
	}
	all, err := s.exchangesOf(ctx, s.Store.Q, d)
	if err != nil {
		return api.LLMExchange{}, err
	}
	at := slices.IndexFunc(all, func(v api.LLMExchange) bool { return v.Id == x.ID })
	return all[at], nil
}

func (s *Server) GetMyExchange(ctx context.Context, _ api.GetMyExchangeRequestObject) (api.GetMyExchangeResponseObject, error) {
	x, err := s.myExchange(ctx)
	if err != nil {
		return nil, err
	}
	return api.GetMyExchange200JSONResponse(x), nil
}

func (s *Server) EndTurn(ctx context.Context, req api.EndTurnRequestObject) (api.EndTurnResponseObject, error) {
	x, err := s.myExchange(ctx)
	if err != nil {
		return nil, err
	}
	key, _ := currentLLM(ctx)
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		d, err := q.LockDebate(ctx, x.DebateId)
		if err != nil {
			return err
		}
		t, err := turnOf(ctx, q, key, d)
		if err != nil {
			return err
		}
		if req.Body.Number != t.next.Number {
			return errConflict("turn_over", "this is not the turn in progress")
		}
		moderates := t.next.Role == api.RoleModerator
		note, done := pgtype.Text{}, moderates && req.Body.Done != nil && *req.Body.Done
		if moderates && req.Body.Note != nil {
			note = pg.Text(strings.TrimSpace(*req.Body.Note))
		}
		directions := []string{}
		if moderates && req.Body.Directions != nil {
			directions = *req.Body.Directions
		}
		granted := []uuid.UUID{}
		if !moderates && req.Body.Granted != nil {
			other := api.RoleFor
			if t.next.Role == api.RoleFor {
				other = api.RoleAgainst
			}
			for _, id := range *req.Body.Granted {
				if !slices.Contains(granted, id) {
					granted = append(granted, id)
				}
			}
			theirs, err := q.CountWrittenAs(ctx, db.CountWrittenAsParams{KeyID: key.ID, Role: pg.Text(string(other)), Claims: granted})
			if err != nil {
				return err
			}
			if int(theirs) != len(granted) {
				return errBadRequest("not_theirs", "a side only grants what the other wrote")
			}
		}
		if moderates && req.Body.Wordings != nil {
			snap, err := store.LoadSnapshot(ctx, q, d.ID)
			if err != nil {
				return err
			}
			for _, w := range *req.Body.Wordings {
				if err := proposeWording(ctx, q, d, snap, w, key.UserID, pg.UUID(t.exchange.ID)); err != nil {
					return err
				}
			}
		}
		over := db.LlmTurn{ExchangeID: t.exchange.ID, DebateID: d.ID, Number: int32(t.next.Number),
			Role: string(t.next.Role), Written: int32(t.written), Note: note, Defining: t.next.Phase == api.PhaseDefine}
		if err := q.AddTurn(ctx, db.AddTurnParams{ExchangeID: over.ExchangeID, DebateID: over.DebateID, Number: over.Number,
			Role: over.Role, Written: over.Written, Note: over.Note, Defining: over.Defining, Directions: directions, Granted: granted}); err != nil {
			return err
		}
		if over.Defining && defined(append(t.turns, over), int(t.exchange.MaxTurns)) {
			if _, err := startArguing(ctx, q, d, key.UserID); err != nil {
				return err
			}
		}
		reason := api.ExchangeDone
		switch {
		case t.next.Last && !t.silent:
			reason = api.ExchangeLimit
		case t.next.Last, done, moderates && !t.exchange.StatementID.Valid: // it found nothing to argue about
		default:
			return nil
		}
		_, err = q.EndExchange(ctx, db.EndExchangeParams{ID: t.exchange.ID, EndReason: pg.Text(string(reason))})
		return err
	})
	if err != nil {
		return nil, err
	}
	if x, err = s.myExchange(ctx); err != nil {
		return nil, err
	}
	return api.EndTurn200JSONResponse(x), nil
}
