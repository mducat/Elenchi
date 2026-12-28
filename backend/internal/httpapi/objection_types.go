package httpapi

import (
	"context"
	"slices"
	"strings"

	"github.com/google/uuid"

	api "elenchi/internal/apigen"
	"elenchi/internal/db"
	"elenchi/internal/pg"
	"elenchi/internal/snapshot"
	"elenchi/internal/store"
)

// typesSaid is what was said of the type of an objection, oldest first.
type typesSaid []api.ObjectionTypeSaid

// now gives the type that counts, if any. Whoever wrote the target only disputes it.
func (said typesSaid) now() *api.ObjectionType {
	for _, x := range slices.Backward(said) {
		if x.SaidBy != api.SaidByTARGET {
			return &x.Type
		}
	}
	return nil
}

// knownType refuses what is no type of objection.
func knownType(kind api.ObjectionType) error {
	if kind != api.ObjectionCONTRADICTION && kind != api.ObjectionDOUBT && kind != api.ObjectionLIMIT {
		return errBadRequest("invalid_type", "an objection is a CONTRADICTION, a DOUBT or a LIMIT")
	}
	return nil
}

func (said typesSaid) decided() bool {
	return slices.ContainsFunc(said, func(x api.ObjectionTypeSaid) bool { return x.SaidBy == api.SaidByARBITER })
}

// disputed gives the limit that the author of the target recognises, as long as nobody answered.
func (said typesSaid) disputed() *string {
	if len(said) == 0 || said[len(said)-1].SaidBy != api.SaidByTARGET {
		return nil
	}
	return said[len(said)-1].Reason
}

// may refuses what a party cannot say of an objection after what was said.
func (said typesSaid) may(by api.ObjectionTypeSaidSaidBy, kind api.ObjectionType, reason string) error {
	now := said.now()
	limit := now != nil && *now == api.ObjectionLIMIT
	if err := knownType(kind); err != nil {
		return err
	}
	switch {
	case by != api.SaidByAUTHOR && len([]rune(reason)) < minReason:
		return errBadRequest("reason_required", "say why, in 10 characters at least")
	case by == api.SaidByAUTHOR && said.decided() && kind != api.ObjectionLIMIT:
		return errConflict("type_decided", "somebody else decided what this objection does: its author can only make it a LIMIT")
	case by == api.SaidByTARGET && kind != api.ObjectionLIMIT:
		return errForbidden("only_a_limit", "whoever wrote what an objection aims at can only recognise it as a LIMIT")
	case by == api.SaidByTARGET && (said.decided() || limit || said.disputed() != nil):
		return errConflict("type_settled", "this objection is a LIMIT already, or what it does was decided or waits to be")
	case by == api.SaidByARBITER && said.disputed() == nil:
		return errConflict("not_disputed", "nobody disputes what this objection does")
	}
	return nil
}

func typeOrNil(kind string) *api.ObjectionType {
	if kind == "" {
		return nil
	}
	t := api.ObjectionType(kind)
	return &t
}

// typesOf lists what was said of the type of each objection of a debate.
func (s *Server) typesOf(ctx context.Context, q *db.Queries, debate uuid.UUID) (map[string]typesSaid, error) {
	rows, err := q.ListObjectionTypes(ctx, debate)
	out := map[string]typesSaid{}
	for _, r := range rows {
		t := r.ObjectionType
		x := api.ObjectionTypeSaid{SaidBy: api.ObjectionTypeSaidSaidBy(t.SaidBy), Type: api.ObjectionType(t.Type), Reason: pg.StrPtr(t.Reason), Side: pg.StrPtr(t.Side), CreatedAt: ts(t.CreatedAt)}
		if !t.Side.Valid { // an agent speaks for its side, not for whoever answers for its key
			x.By = pg.StrPtr(r.Handle)
		}
		out[t.ConflictID.String()] = append(out[t.ConflictID.String()], x)
	}
	return out, err
}

// SayObjectionType lets the author of an objection say what it does, whoever wrote its target recognise it as a limit, and
// somebody else who can review decide between them.
func (s *Server) SayObjectionType(ctx context.Context, req api.SayObjectionTypeRequestObject) (api.SayObjectionTypeResponseObject, error) {
	return api.SayObjectionType204Response{}, s.change(ctx, lockConflict, req.ConflictId, func(p proposal, ctx context.Context, q *db.Queries, u db.AppUser) error {
		if p.withdrawn || !kept(string(p.status)) {
			return errConflict("not_in_debate", "this objection is no longer in the debate")
		}
		c, err := q.GetConflict(ctx, p.id)
		if err != nil {
			return err
		}
		aims, err := targetAuthor(ctx, q, c)
		if err != nil {
			return err
		}
		by := api.SaidByARBITER
		if p.author == pg.UUID(u.ID) {
			by = api.SaidByAUTHOR
		} else if aims == pg.UUID(u.ID) {
			by = api.SaidByTARGET
		} else if err := s.checkReview(ctx, q, u, p.author); err != nil {
			return err
		}
		reason := ""
		if req.Body.Reason != nil {
			reason = strings.TrimSpace(*req.Body.Reason)
		}
		said, err := s.typesOf(ctx, q, p.debate)
		if err != nil {
			return err
		}
		if err := said[p.id.String()].may(by, req.Body.Type, reason); err != nil {
			return err
		}
		return q.SayObjectionType(ctx, db.SayObjectionTypeParams{ID: uuid.New(), ConflictID: p.id, SaidBy: string(by), Type: string(req.Body.Type), Reason: pg.Text(reason), CreatedBy: pg.UUID(u.ID)})
	})
}

func targetAuthor(ctx context.Context, q *db.Queries, c db.Conflict) (uuid.NullUUID, error) {
	if c.TargetInferenceID.Valid {
		i, err := q.GetInference(ctx, c.TargetInferenceID.UUID)
		return i.CreatedBy, err
	}
	st, err := q.GetStatement(ctx, c.TargetStatementID.UUID)
	return st.CreatedBy, err
}

// sayTypes records what a side recognises as mere limits among the objections to what it wrote, or what the moderator
// decides of those.
func (s *Server) sayTypes(ctx context.Context, q *db.Queries, d db.Debate, t *turn, said []api.LLMObjectionTypeCreate, by uuid.NullUUID) error {
	snap, err := store.LoadSnapshot(ctx, q, d.ID)
	if err != nil {
		return err
	}
	before, err := s.typesOf(ctx, q, d.ID)
	if err != nil {
		return err
	}
	who := api.SaidByTARGET
	if t.next.Role == api.RoleModerator {
		who = api.SaidByARBITER
	}
	for _, x := range said {
		id, reason := x.Objection.String(), strings.TrimSpace(x.Reason)
		at := slices.IndexFunc(snap.Conflicts, func(c snapshot.Conflict) bool { return c.ID == id && kept(c.Status) })
		if at < 0 {
			return errBadRequest("not_an_objection", "tell of an objection of the debate")
		}
		if who == api.SaidByTARGET {
			if own, err := t.wrote(ctx, q, snap, snap.Conflicts[at].TargetStatementID); err != nil {
				return err
			} else if !own {
				return errForbidden("not_yours", "a side only tells of the objections to what it wrote")
			}
		}
		if err := before[id].may(who, x.Type, reason); err != nil {
			return err
		}
		if err := q.SayObjectionType(ctx, db.SayObjectionTypeParams{ID: uuid.New(), ConflictID: x.Objection, SaidBy: string(who), Type: string(x.Type), Reason: pg.Text(reason), Side: sideNow(t), CreatedBy: by}); err != nil {
			return err
		}
		before[id] = append(before[id], api.ObjectionTypeSaid{SaidBy: who, Type: x.Type, Reason: &reason})
	}
	return nil
}

// answer gives the one that the side whose turn it is defends, as it stands, if any.
func (t *turn) answer(snap *snapshot.Snapshot) string {
	if t.next.Role == api.RoleFor {
		return answerOf(t.exchange, snap)
	}
	for _, c := range t.camps {
		if t.next.Camp != nil && c.Name == *t.next.Camp {
			return claimNow(c.StatementID, snap)
		}
	}
	return ""
}

// wrote tells whether the side whose turn it is wrote a claim, or defends it as its answer.
func (t *turn) wrote(ctx context.Context, q *db.Queries, snap *snapshot.Snapshot, target string) (bool, error) {
	st, ok := snap.StatementByID()[target]
	if !ok {
		return false, nil
	}
	first := pg.UUID(uuid.MustParse(st.CanonicalID))
	now := claimNow(first, snap)
	if now != "" && now == t.answer(snap) {
		return true, nil
	}
	proposals, err := q.ListLLMProposals(ctx, db.ListLLMProposalsParams{DebateID: t.exchange.DebateID})
	return slices.ContainsFunc(proposals, func(p db.ListLLMProposalsRow) bool {
		return p.LlmProposal.StatementID == first && p.LlmProposal.Role == t.stored() && p.LlmProposal.Camp == t.camp()
	}), err
}
