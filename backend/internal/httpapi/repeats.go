package httpapi

import (
	"cmp"
	"context"
	"encoding/json"
	"math"
	"slices"

	"github.com/google/uuid"

	"elenchi/analysis"
	api "elenchi/internal/apigen"
	"elenchi/internal/db"
	"elenchi/internal/events"
	"elenchi/internal/notify"
	"elenchi/internal/pg"
	"elenchi/internal/vocabulary"
)

// Two claims of a debate can say the same thing in other words. Once this is confirmed they count
// as one, in what is computed as on the pages, until somebody separates them.

const (
	maxCompared = 5000 // claims of a debate that the rules compare
	maxLikely   = 50   // pairs shown at once
)

// sameness is which claims of a debate say the same thing. It names each by its first version.
type sameness struct {
	language string                     // of the debate: only the claims in it are compared
	claims   map[uuid.UUID]db.Statement // as they are now, without those withdrawn
	order    []uuid.UUID                // the oldest first
	authors  map[uuid.UUID]uuid.NullUUID
	answers  map[uuid.UUID]bool
	said     []db.ListDebateRepeatsRow
	into     map[uuid.UUID]uuid.UUID // confirmed: the claim that stands for each one replaced
	argued   []db.ListArguedPairsRow
	rule     api.DebateSettingsRepeats // what it takes to confirm it
}

func loadSameness(ctx context.Context, q *db.Queries, d db.Debate) (*sameness, error) {
	debate := d.ID
	x := &sameness{language: d.Language, claims: map[uuid.UUID]db.Statement{}, authors: map[uuid.UUID]uuid.NullUUID{}, answers: map[uuid.UUID]bool{}, into: map[uuid.UUID]uuid.UUID{}}
	rows, err := q.ListDebateStatements(ctx, db.ListDebateStatementsParams{DebateID: debate, Limit: math.MaxInt32})
	if err != nil {
		return nil, err
	}
	withdrawn := map[uuid.UUID]bool{}
	for _, st := range rows {
		if st.Status == db.EditorialStatusRETRACTED {
			withdrawn[st.CanonicalID.UUID] = true
		} else {
			x.claims[st.CanonicalID.UUID] = st
		}
	}
	authors, err := q.ListClaimAuthors(ctx, debate)
	if err != nil {
		return nil, err
	}
	slices.SortFunc(authors, func(a, b db.ListClaimAuthorsRow) int {
		return cmp.Or(a.CreatedAt.Time.Compare(b.CreatedAt.Time), cmp.Compare(a.CanonicalID.String(), b.CanonicalID.String()))
	})
	for _, a := range authors {
		x.authors[a.CanonicalID] = a.CreatedBy
		if _, ok := x.claims[a.CanonicalID]; ok {
			x.order = append(x.order, a.CanonicalID)
		}
	}
	answers, err := q.ListDebateAnswers(ctx, debate)
	if err != nil {
		return nil, err
	}
	for _, a := range answers {
		x.answers[a.StatementID] = true
	}
	if x.said, err = q.ListDebateRepeats(ctx, debate); err != nil {
		return nil, err
	}
	for _, r := range x.said {
		if r.ReviewStatus == db.ReviewStatusVALIDATED && !withdrawn[r.FromClaim] && !withdrawn[r.ToClaim] {
			x.into[r.FromClaim] = r.ToClaim
		}
	}
	x.argued, err = q.ListArguedPairs(ctx, debate)
	return x, err
}

// head follows what was confirmed, up to the claim that stands for the others.
func (x *sameness) head(claim uuid.UUID) uuid.UUID {
	for range x.into {
		next, ok := x.into[claim]
		if !ok {
			break
		}
		claim = next
	}
	return claim
}

// here is the head of a claim among those of this debate: it can repeat one that only another has.
func (x *sameness) here(claim uuid.UUID) uuid.UUID {
	for range x.into {
		next, ok := x.into[claim]
		if _, known := x.claims[next]; !ok || !known {
			break
		}
		claim = next
	}
	return claim
}

// between tells whether two claims, or others confirmed the same, are the ends of a pair.
func (x *sameness) between(a, b, one, other uuid.UUID) bool {
	one, other = x.head(one), x.head(other)
	a, b = x.head(a), x.head(b)
	return a == one && b == other || a == other && b == one
}

func (x *sameness) isArgued(a, b uuid.UUID) bool {
	return slices.ContainsFunc(x.argued, func(p db.ListArguedPairsRow) bool { return x.between(a, b, p.One, p.Other) })
}

// about lists what was said of two claims being the same, but for refusals in other words.
func (x *sameness) about(a, b uuid.UUID) []db.ListDebateRepeatsRow {
	var out []db.ListDebateRepeatsRow
	for _, r := range x.said {
		if x.between(a, b, r.FromClaim, r.ToClaim) && !(r.ReviewStatus == db.ReviewStatusREJECTED && r.Outdated) {
			out = append(out, r)
		}
	}
	return out
}

// pair tells which of two claims would stand for the other: one that repeats a claim of another
// debate already, or else an answer to the question, or else the oldest.
func (x *sameness) pair(a, b uuid.UUID) (from, to uuid.UUID, err error) {
	a, b = x.here(a), x.here(b)
	if x.head(a) == x.head(b) {
		return a, b, errConflict("already_same", "these claims are the same already")
	}
	if x.isArgued(a, b) {
		return a, b, errUnprocessable("argued", "one of these claims is a reason for or against the other")
	}
	rank := func(c uuid.UUID) int {
		_, elsewhere := x.into[c]
		switch {
		case elsewhere:
			return 0
		case x.answers[c]:
			return 1
		}
		return 2
	}
	if rank(a) == 0 && rank(b) == 0 {
		return a, b, errUnprocessable("same_elsewhere", "both repeat claims of other debates already")
	}
	if cmp.Or(rank(a)-rank(b), slices.Index(x.order, a)-slices.Index(x.order, b)) < 0 {
		a, b = b, a
	}
	return a, b, nil
}

// likely lists the claims that the rules read as saying the same, among some given by age. The one
// to be replaced comes first, and a claim comes with one other at most.
func (x *sameness) likely(a *analysis.Analyzer, claims []uuid.UUID) []likelyRepeat {
	var statements []analysis.Statement
	for _, c := range claims {
		if st := x.claims[c]; vocabulary.Base(st.Language) == vocabulary.Base(x.language) && len(statements) < maxCompared {
			statements = append(statements, analysis.Statement{ID: c.String(), Text: st.Text})
		}
	}
	var out []likelyRepeat
	group := map[uuid.UUID]uuid.UUID{} // the first claim that each one is likely the same as
	first := func(c uuid.UUID) uuid.UUID {
		if f, ok := group[c]; ok {
			return f
		}
		return c
	}
	for _, r := range a.Repeats(statements) {
		of, by := uuid.MustParse(r.Of.ID), uuid.MustParse(r.By.ID)
		if first(of) == first(by) || len(x.about(of, by)) > 0 {
			continue
		}
		from, to, err := x.pair(of, by)
		if err != nil {
			continue
		}
		into, was := first(of), first(by)
		group[was] = into
		for c, f := range group {
			if f == was {
				group[c] = into
			}
		}
		if out = append(out, likelyRepeat{from, to, r.Reasons}); len(out) == maxLikely {
			break
		}
	}
	return out
}

type likelyRepeat struct {
	from, to uuid.UUID
	reasons  []string
}

func (s *Server) ListLikelyRepeats(ctx context.Context, req api.ListLikelyRepeatsRequestObject) (api.ListLikelyRepeatsResponseObject, error) {
	if _, err := requireUser(ctx); err != nil {
		return nil, err
	}
	d, err := s.readableDebate(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	x, err := loadSameness(ctx, s.Store.Q, d)
	if err != nil {
		return nil, err
	}
	if !vocabulary.SupportsRepeats(d.Language) {
		return api.ListLikelyRepeats200JSONResponse{}, nil
	}
	a, err := vocabulary.RepeatsAnalyzer(ctx, s.Store.Q, d.ID, d.Language)
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, 0, len(x.claims))
	for _, st := range x.claims {
		ids = append(ids, st.ID)
	}
	hidden := s.hiddenSet(ctx, s.Store.Q, "statement", ids)
	var heads []uuid.UUID
	for _, c := range x.order {
		if x.here(c) == c && !hidden[x.claims[c].ID] {
			heads = append(heads, c)
		}
	}
	ref := func(c uuid.UUID) api.ClaimRef { return api.ClaimRef{Id: x.claims[c].ID, Text: x.claims[c].Text} }
	out := api.ListLikelyRepeats200JSONResponse{}
	for _, r := range x.likely(a, heads) {
		out = append(out, api.LikelyRepeat{Claim: ref(r.from), Of: ref(r.to), Reasons: append([]string{}, r.reasons...)})
	}
	return out, nil
}

// changeSameness changes which claims of an open debate are the same, one person at a time.
func (s *Server) changeSameness(ctx context.Context, debate uuid.UUID, do func(*db.Queries, db.AppUser, *sameness) error) error {
	u, err := requireUser(ctx)
	if err != nil {
		return err
	}
	if _, err := s.openDebate(ctx, debate); err != nil {
		return err
	}
	return s.Store.InTx(ctx, func(q *db.Queries) error {
		d, err := q.LockDebate(ctx, debate)
		if err != nil {
			return err
		}
		x, err := loadSameness(ctx, q, d)
		if err != nil {
			return err
		}
		x.rule = debateSettings(d).Repeats
		return do(q, u, x)
	})
}

func (s *Server) CompareClaims(ctx context.Context, req api.CompareClaimsRequestObject) (api.CompareClaimsResponseObject, error) {
	var out api.Repeat
	err := s.changeSameness(ctx, req.DebateId, func(q *db.Queries, u db.AppUser, x *sameness) error {
		var ends [2]uuid.UUID
		for i, id := range []uuid.UUID{req.Body.StatementId, req.Body.OtherId} {
			st, err := q.GetCurrentStatement(ctx, id)
			if err != nil {
				return err
			}
			ends[i] = st.CanonicalID.UUID
			if _, ok := x.authors[ends[i]]; !ok {
				return errNotFound("statement") // in this debate
			}
			if _, ok := x.claims[ends[i]]; !ok {
				return errClaimWithdrawn()
			}
			if err := notHidden(ctx, q, "statement", st.ID); err != nil {
				return err
			}
		}
		from, to, err := x.pair(ends[0], ends[1])
		if err != nil {
			return err
		}
		refused := false
		for _, r := range x.about(from, to) {
			switch {
			case r.ReviewStatus == db.ReviewStatusPROPOSED:
				return errConflict("already_proposed", "somebody said so already, and it awaits a review")
			case r.ReviewStatus == db.ReviewStatusREJECTED && r.CreatedBy == pg.UUID(u.ID):
				return errConflict("found_different", "somebody else found that these claims are not the same")
			case r.ReviewStatus == db.ReviewStatusREJECTED:
				refused = true
			}
		}
		can, why, err := s.canReview(ctx, s.Store.Q, u)
		if err != nil {
			return err
		}
		said := db.CreateRepeatParams{ID: uuid.New(), FromID: x.claims[from].ID, ToID: x.claims[to].ID, ReviewStatus: db.ReviewStatusPROPOSED,
			Evidence: json.RawMessage("{}"), CreatedBy: pg.UUID(u.ID)}
		event := events.RepeatProposed
		if req.Body.Same {
			// The rules proposed it, so that a reviewer who agrees is somebody else already.
			var found []likelyRepeat
			if vocabulary.SupportsRepeats(x.language) {
				a, err := vocabulary.RepeatsAnalyzer(ctx, q, req.DebateId, x.language)
				if err != nil {
					return err
				}
				found = x.likely(a, []uuid.UUID{from, to})
			}
			if len(found) > 0 {
				said.Evidence, _ = json.Marshal(map[string]any{"rules": found[0].reasons})
			}
			mine := x.authors[from] == pg.UUID(u.ID)
			if mine { // unless others rest on it
				held, err := q.ClaimHeld(ctx, db.ClaimHeldParams{Claim: from, Author: u.ID})
				if err != nil {
					return err
				}
				mine = !held
			}
			alone := can && !refused && (len(found) > 0 || x.rule == api.ONE)
			if x.rule != api.TWO && (mine || alone) {
				said.ReviewStatus, said.DecidedBy, event = db.ReviewStatusVALIDATED, pg.UUID(u.ID), events.StatementMerged
			}
		} else {
			if !can {
				return errForbidden("review_not_allowed", why)
			}
			said.ReviewStatus, said.DecidedBy, event = db.ReviewStatusREJECTED, pg.UUID(u.ID), events.RepeatRejected
		}
		r, err := q.CreateRepeat(ctx, said)
		if err != nil {
			return err
		}
		out = api.Repeat{Id: r.ID, ClaimId: r.FromID, OfId: r.ToID, Status: api.ReviewStatus(r.ReviewStatus)}
		if event == events.StatementMerged {
			if err := x.tellReplaced(ctx, q, req.DebateId, from, u); err != nil {
				return err
			}
		}
		return recordRepeat(ctx, q, event, r.ID, r.FromID, r.ToID, u)
	})
	if err != nil {
		return nil, err
	}
	return api.CompareClaims200JSONResponse(out), nil
}

// tellReplaced tells the author of a claim that another one stands for it now.
func (x *sameness) tellReplaced(ctx context.Context, q *db.Queries, debate, claim uuid.UUID, by db.AppUser) error {
	return notify.Send(ctx, q, notify.Notification{To: x.authors[claim], Type: notify.ClaimRepeats, DebateID: debate,
		SubjectType: "statement", SubjectID: x.claims[claim].ID, Actor: pg.UUID(by.ID)})
}

func recordRepeat(ctx context.Context, q *db.Queries, event string, id, from, to uuid.UUID, by db.AppUser) error {
	return events.Append(ctx, q, service, events.Event{Type: event, AggregateType: "statement", AggregateID: from,
		Actor: pg.UUID(by.ID), Payload: map[string]any{"duplicate_of": to, "relation_id": id}})
}

func (x *sameness) find(id uuid.UUID) (db.ListDebateRepeatsRow, error) {
	i := slices.IndexFunc(x.said, func(r db.ListDebateRepeatsRow) bool { return r.ID == id })
	if i < 0 {
		return db.ListDebateRepeatsRow{}, errNotFound("repeat")
	}
	return x.said[i], nil
}

func (s *Server) ReviewRepeat(ctx context.Context, req api.ReviewRepeatRequestObject) (api.ReviewRepeatResponseObject, error) {
	return api.ReviewRepeat204Response{}, s.changeSameness(ctx, req.DebateId, func(q *db.Queries, u db.AppUser, x *sameness) error {
		r, err := x.find(req.RepeatId)
		if err != nil {
			return err
		}
		if err := s.checkReview(ctx, s.Store.Q, u, r.CreatedBy); err != nil {
			return err
		}
		again := r.ReviewStatus == db.ReviewStatusVALIDATED && r.Outdated
		if r.ReviewStatus != db.ReviewStatusPROPOSED && !again {
			return errConflict("already_reviewed", "this proposal does not await a review any more")
		}
		d := db.DecideRepeatParams{ID: r.ID, FromID: r.FromID, ToID: r.ToID, ReviewStatus: db.ReviewStatusREJECTED, DecidedBy: pg.UUID(u.ID)}
		event, outcome := events.RepeatRejected, notify.ProposalRejected
		if req.Body.Same {
			d.ReviewStatus, event, outcome = db.ReviewStatusVALIDATED, events.StatementMerged, notify.ProposalValidated
			for _, c := range []uuid.UUID{r.FromClaim, r.ToClaim} {
				if _, ok := x.claims[c]; !ok {
					return errClaimWithdrawn()
				}
			}
			switch {
			case again:
			case x.head(r.FromClaim) == x.head(r.ToClaim): // through other claims, since it was proposed
				d.ReviewStatus, event = db.ReviewStatusRETRACTED, events.RepeatWithdrawn
			default:
				from, to, err := x.pair(r.FromClaim, r.ToClaim)
				if err != nil {
					return err
				}
				d.FromID, d.ToID = x.claims[from].ID, x.claims[to].ID
				if err := x.tellReplaced(ctx, q, req.DebateId, from, u); err != nil {
					return err
				}
			}
		} else if again {
			event = events.StatementSeparated
		}
		if err := q.DecideRepeat(ctx, d); err != nil {
			return err
		}
		if !again {
			if err := notify.Send(ctx, q, notify.Notification{To: r.CreatedBy, Type: outcome, DebateID: req.DebateId,
				SubjectType: "statement", SubjectID: r.FromID, Actor: pg.UUID(u.ID)}); err != nil {
				return err
			}
		}
		return recordRepeat(ctx, q, event, r.ID, d.FromID, d.ToID, u)
	})
}

func (s *Server) SeparateClaims(ctx context.Context, req api.SeparateClaimsRequestObject) (api.SeparateClaimsResponseObject, error) {
	return api.SeparateClaims204Response{}, s.changeSameness(ctx, req.DebateId, func(q *db.Queries, u db.AppUser, x *sameness) error {
		r, err := x.find(req.RepeatId)
		if err != nil {
			return err
		}
		me := pg.UUID(u.ID)
		event := events.StatementSeparated
		switch r.ReviewStatus {
		case db.ReviewStatusPROPOSED:
			if r.CreatedBy != me {
				return errForbidden("not_author", "only who proposed this can take it back")
			}
			event = events.RepeatWithdrawn
		case db.ReviewStatusVALIDATED:
			if !slices.Contains([]uuid.NullUUID{r.CreatedBy, r.DecidedBy, x.authors[r.FromClaim], x.authors[r.ToClaim]}, me) {
				if can, why, err := s.canReview(ctx, s.Store.Q, u); err != nil {
					return err
				} else if !can {
					return errForbidden("review_not_allowed", why)
				}
			}
		default:
			return nil
		}
		if err := q.DecideRepeat(ctx, db.DecideRepeatParams{ID: r.ID, FromID: r.FromID, ToID: r.ToID, ReviewStatus: db.ReviewStatusRETRACTED, DecidedBy: me}); err != nil {
			return err
		}
		return recordRepeat(ctx, q, event, r.ID, r.FromID, r.ToID, u)
	})
}
