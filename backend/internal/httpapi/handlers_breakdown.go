package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	api "elenchi/internal/apigen"
	"elenchi/internal/argumentation"
	"elenchi/internal/db"
	"elenchi/internal/events"
	"elenchi/internal/extraction"
	"elenchi/internal/i18n"
	"elenchi/internal/pg"
	"elenchi/internal/pipeline"
	"elenchi/internal/snapshot"
	"elenchi/internal/store"
)

// readClaim is a claim read in a post, as the worker stores it.
type readClaim struct {
	extraction.Span
	pipeline.Origin // of the claim the post answers
}

func (r readClaim) passage(post uuid.UUID) *occurrenceRef {
	if r.Implicit || r.Start == nil || r.End == nil {
		return nil
	}
	return &occurrenceRef{post, *r.Start, *r.End}
}

// PublishBreakdown publishes what was read in a post as its author leaves it, in one
// transaction: the claims they keep, the links between them, and nothing of the rest.
func (s *Server) PublishBreakdown(ctx context.Context, req api.PublishBreakdownRequestObject) (api.PublishBreakdownResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	var out api.BreakdownResult
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		c, err := q.LockContribution(ctx, req.ContributionId) // one decision at a time
		if err != nil {
			return err
		}
		if c.AuthorID != u.ID && !isReviewer(u) {
			return errForbidden("not_author", "only the contribution author or a reviewer can review its suggestions")
		}
		p, err := newPublication(ctx, q, c, u)
		if err != nil {
			return err
		}
		if len(p.waiting) == 0 {
			return errConflict("already_reviewed", "nothing read in this post awaits a decision")
		}
		for _, b := range req.Body.Claims {
			if err := p.claim(ctx, b); err != nil {
				return err
			}
		}
		for _, l := range req.Body.Links {
			if err := p.link(ctx, l); err != nil {
				return err
			}
		}
		out = p.out
		return p.close(ctx)
	})
	if err != nil {
		return nil, err
	}
	return api.PublishBreakdown200JSONResponse(out), nil
}

// publication is a breakdown being published.
type publication struct {
	q       *db.Queries
	post    db.Contribution
	actor   db.AppUser
	all     []db.Suggestion
	waiting map[uuid.UUID]bool // proposals still to decide on
	debate  *snapshot.Snapshot // with the links published here, to make none twice
	find    func(string) string
	out     api.BreakdownResult
}

func newPublication(ctx context.Context, q *db.Queries, c db.Contribution, u db.AppUser) (*publication, error) {
	p := &publication{q: q, post: c, actor: u, waiting: map[uuid.UUID]bool{},
		out: api.BreakdownResult{Claims: map[string]uuid.UUID{}, Inferences: []uuid.UUID{}, Conflicts: []uuid.UUID{}}}
	var err error
	if p.all, err = q.ListSuggestionsByContribution(ctx, c.ID); err != nil {
		return nil, err
	}
	for _, sg := range p.all {
		if sg.Status == db.SuggestionStatusPENDING || sg.Status == db.SuggestionStatusDEFERRED {
			p.waiting[sg.ID] = true
		}
	}
	if p.debate, err = store.LoadSnapshot(ctx, q, c.DebateID); err != nil {
		return nil, err
	}
	p.find = argumentation.Finder(p.debate)
	return p, nil
}

// same reports whether two ids stand for one claim.
func (p *publication) same(a, b string) bool {
	x := p.find(a)
	return a == b || x != "" && x == p.find(b)
}

func (p *publication) read(ref string) (db.Suggestion, bool) {
	i := slices.IndexFunc(p.all, func(sg db.Suggestion) bool { return sg.Kind == db.SuggestionKindSPAN && sg.Ref == ref })
	if i < 0 {
		return db.Suggestion{}, false
	}
	return p.all[i], true
}

func (p *publication) decide(ctx context.Context, sg db.Suggestion, status db.SuggestionStatus, result uuid.NullUUID) error {
	if !p.waiting[sg.ID] {
		return nil
	}
	delete(p.waiting, sg.ID)
	if _, err := p.q.ReviewSuggestion(ctx, db.ReviewSuggestionParams{ID: sg.ID, Status: status, ResultID: result, ReviewedBy: pg.UUID(p.actor.ID)}); err != nil {
		return err
	}
	return events.Append(ctx, p.q, service, events.Event{Type: events.ExtractionProposalReviewed, AggregateType: "suggestion",
		AggregateID: sg.ID, Actor: pg.UUID(p.actor.ID), Payload: map[string]any{"decision": status, "kind": sg.Kind, "result_id": pg.UUIDOrNil(result)}})
}

// close rejects what the author left out. A claim somebody answered meanwhile is withdrawn.
func (p *publication) close(ctx context.Context) error {
	for _, sg := range p.all {
		if p.waiting[sg.ID] && sg.ResultID.Valid {
			st, err := p.q.GetDebateStatement(ctx, db.GetDebateStatementParams{StatementID: sg.ResultID.UUID, DebateID: p.post.DebateID})
			if err != nil {
				return err
			}
			if _, err := revise(ctx, p.q, st, p.actor.ID, decided(p.post.Language, "withdrawn"), func(n *db.CreateStatementParams) {
				n.Status = db.EditorialStatusRETRACTED
			}); err != nil {
				return err
			}
		}
		if err := p.decide(ctx, sg, db.SuggestionStatusREJECTED, uuid.NullUUID{}); err != nil {
			return err
		}
	}
	return nil
}

// claim publishes a claim of the post: a new statement, or one of the debate that says it.
func (p *publication) claim(ctx context.Context, b api.BreakdownClaim) error {
	sg, ok := p.read(b.Ref)
	if !ok {
		return errUnprocessable("unknown_ref", "no claim "+b.Ref+" was read in this post")
	}
	var r readClaim
	if err := json.Unmarshal(sg.Payload, &r); err != nil {
		return err
	}
	changed := b.Text != nil || b.Kind != nil || b.StatementId != nil
	if r.Answered && r.Implicit && changed {
		return errUnprocessable("not_yours", "the claim answered belongs to its author: the post only answers it")
	}
	if !p.waiting[sg.ID] {
		if !sg.ResultID.Valid {
			return errConflict("already_reviewed", "claim "+b.Ref+" was rejected before")
		}
		p.out.Claims[b.Ref] = sg.ResultID.UUID // published before
		return nil
	}
	if r.Answered && !changed {
		id, err := p.answered(ctx, sg, r)
		if where := r.passage(p.post.ID); err == nil && where != nil { // the post says it too
			err = linkOccurrence(ctx, p.q, p.post.DebateID, id, *where, p.actor.ID)
		}
		return err
	}
	text, kind, status := r.CanonicalText, r.Kind, db.SuggestionStatusACCEPTED
	if b.Text != nil && *b.Text != text {
		text, status = strings.TrimSpace(*b.Text), db.SuggestionStatusEDITED
	}
	if b.Kind != nil && string(*b.Kind) != kind {
		kind, status = string(*b.Kind), db.SuggestionStatusEDITED
		r.Structured = nil // typed for the kind proposed
	}
	st, known, err := p.known(ctx, sg, b, text)
	if err != nil {
		return err
	}
	if sg.ResultID.Valid { // someone answered it before its author came to it
		was, err := p.q.GetDebateStatement(ctx, db.GetDebateStatementParams{StatementID: sg.ResultID.UUID, DebateID: p.post.DebateID})
		if err != nil {
			return err
		}
		switch {
		case !known && was.Text == text && string(was.Kind) == kind:
			st, known = was, true
		case !known:
			st, err = revise(ctx, p.q, was, p.actor.ID, decided(p.post.Language, "reworded"), func(n *db.CreateStatementParams) {
				n.Text, n.Kind, n.Structured = text, db.StatementKind(kind), r.Structured
			})
			known = true
		case st.CanonicalID != was.CanonicalID:
			err = p.merge(ctx, sg, was.ID, st.ID)
		}
		if err != nil {
			return err
		}
	}
	where := r.passage(p.post.ID)
	if !known {
		st, err = createStatement(ctx, p.q, newStatement{DebateID: p.post.DebateID, Text: text, Kind: kind, Language: p.post.Language,
			Structured: r.Structured, Actor: p.actor.ID, Author: p.post.AuthorID, Occurrence: where, Trace: map[string]any{"suggestion_id": sg.ID, "job_id": sg.JobID}})
	} else if where != nil {
		err = linkOccurrence(ctx, p.q, p.post.DebateID, st.ID, *where, p.actor.ID)
	}
	if err != nil {
		return err
	}
	p.out.Claims[b.Ref] = st.ID
	return p.decide(ctx, sg, status, pg.UUID(st.ID))
}

// answered gives the claim the post answers, and publishes it if it is not yet.
func (p *publication) answered(ctx context.Context, sg db.Suggestion, r readClaim) (uuid.UUID, error) {
	id := r.Statement.UUID
	if !r.Statement.Valid {
		st, err := p.publishAnswered(ctx, sg, r)
		if err != nil {
			return uuid.Nil, err
		}
		id = st.ID
	}
	p.out.Claims[sg.Ref] = id
	return id, p.decide(ctx, sg, db.SuggestionStatusACCEPTED, pg.UUID(id))
}

// publishAnswered publishes the claim the post answers, which another post makes and whose
// author has not decided on it yet. It stays theirs: their words, under their name, to keep,
// reword or withdraw when they come to it.
func (p *publication) publishAnswered(ctx context.Context, sg db.Suggestion, r readClaim) (db.Statement, error) {
	var none db.Statement
	c, err := p.q.LockContribution(ctx, r.Source.ContributionID)
	if err != nil {
		return none, err
	}
	if err := answerable(ctx, p.q, c); err != nil {
		return none, err
	}
	own, err := p.q.GetSuggestion(ctx, r.Source.SuggestionID)
	if err != nil {
		return none, err
	}
	if own.ResultID.Valid {
		return p.q.GetDebateStatement(ctx, db.GetDebateStatementParams{StatementID: own.ResultID.UUID, DebateID: c.DebateID})
	}
	ns := newStatement{DebateID: c.DebateID, Text: r.CanonicalText, Kind: r.Kind, Language: c.Language, Structured: r.Structured,
		Actor: p.actor.ID, Trace: map[string]any{"suggestion_id": sg.ID, "job_id": sg.JobID}}
	said := own.Status != db.SuggestionStatusREJECTED // or else its author does not say that
	if said {
		var there readClaim
		if err := json.Unmarshal(own.Payload, &there); err != nil {
			return none, err
		}
		ns.Author, ns.Occurrence = c.AuthorID, there.passage(c.ID)
	}
	st, err := p.q.FindDebateStatementByText(ctx, db.FindDebateStatementByTextParams{DebateID: c.DebateID, Text: ns.Text})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		st, err = createStatement(ctx, p.q, ns)
	case err == nil && ns.Occurrence != nil:
		err = linkOccurrence(ctx, p.q, c.DebateID, st.ID, *ns.Occurrence, p.actor.ID)
	}
	if err != nil || !said {
		return st, err
	}
	return st, p.q.SetSuggestionResult(ctx, db.SetSuggestionResultParams{ID: own.ID, ResultID: pg.UUID(st.ID)})
}

// merge records that a claim is the same as another one of the debate.
func (p *publication) merge(ctx context.Context, sg db.Suggestion, from, to uuid.UUID) error {
	ev, _ := json.Marshal(map[string]any{"suggestion_id": sg.ID})
	rel, err := p.q.CreateStatementRelation(ctx, db.CreateStatementRelationParams{ID: uuid.New(), Kind: db.StatementRelKindDUPLICATEOF,
		FromID: from, ToID: to, ReviewStatus: db.ReviewStatusVALIDATED, Evidence: ev, CreatedBy: pg.UUID(p.actor.ID)})
	if err != nil {
		return err
	}
	return events.Append(ctx, p.q, service, events.Event{Type: events.StatementMerged, AggregateType: "statement", AggregateID: from,
		Actor: pg.UUID(p.actor.ID), Payload: map[string]any{"duplicate_of": to, "relation_id": rel.ID}})
}

// decided is why a claim that was answered early changes once its author comes to it, for its
// history: in the language of the post, like the claim.
func decided(language, what string) string {
	fr := map[string]string{"reworded": "Corrigée par son auteur en relisant son message", "withdrawn": "Écartée par son auteur en relisant son message"}
	en := map[string]string{"reworded": "Corrected by its author when reviewing the post", "withdrawn": "Left out by its author when reviewing the post"}
	if i18n.Parse(language) == i18n.FR {
		return fr[what]
	}
	return en[what]
}

// known finds the statement that already says a claim: the one the author names, which may be
// a claim proposed from another debate, or one worded the same way.
func (p *publication) known(ctx context.Context, sg db.Suggestion, b api.BreakdownClaim, text string) (db.Statement, bool, error) {
	if b.StatementId == nil {
		st, err := p.q.FindDebateStatementByText(ctx, db.FindDebateStatementByTextParams{DebateID: p.post.DebateID, Text: text})
		if errors.Is(err, pgx.ErrNoRows) {
			return st, false, nil
		}
		return st, err == nil, err
	}
	for _, d := range p.all {
		var twin struct {
			SpanRef string    `json:"span_ref"`
			ID      uuid.UUID `json:"candidate_statement_id"`
		}
		if d.Kind != db.SuggestionKindDUPLICATE || d.JobID != sg.JobID || json.Unmarshal(d.Payload, &twin) != nil || twin.SpanRef != b.Ref || twin.ID != *b.StatementId {
			continue
		}
		if err := p.q.AddDebateStatement(ctx, db.AddDebateStatementParams{DebateID: p.post.DebateID, StatementID: twin.ID}); err != nil {
			return db.Statement{}, false, err
		}
		if err := p.decide(ctx, d, db.SuggestionStatusACCEPTED, pg.UUID(twin.ID)); err != nil {
			return db.Statement{}, false, err
		}
	}
	st, err := p.q.GetDebateStatement(ctx, db.GetDebateStatementParams{StatementID: *b.StatementId, DebateID: p.post.DebateID})
	if errors.Is(err, pgx.ErrNoRows) {
		err = errUnprocessable("not_in_debate", "this claim does not belong to the debate")
	}
	return st, err == nil, err
}

// end gives the claim at one end of a link.
func (p *publication) end(ctx context.Context, x string) (uuid.UUID, error) {
	if id, ok := p.out.Claims[x]; ok {
		return id, nil
	}
	if sg, ok := p.read(x); ok {
		if sg.ResultID.Valid {
			return sg.ResultID.UUID, nil
		}
		if x != extraction.AnsweredRef {
			return uuid.Nil, errUnprocessable("claim_left_out", "a link needs claim "+x+", which is not among those kept")
		}
		var r readClaim
		if err := json.Unmarshal(sg.Payload, &r); err != nil {
			return uuid.Nil, err
		}
		return p.answered(ctx, sg, r)
	}
	id, err := uuid.Parse(x)
	if err != nil {
		return uuid.Nil, errUnprocessable("unknown_ref", "no claim "+x+" was read in this post")
	}
	st, err := p.q.GetDebateStatement(ctx, db.GetDebateStatementParams{StatementID: id, DebateID: p.post.DebateID})
	if errors.Is(err, pgx.ErrNoRows) {
		err = errUnprocessable("not_in_debate", "this claim does not belong to the debate")
	}
	return st.ID, err
}

// link publishes an argument or objections, unless the debate has them already.
func (p *publication) link(ctx context.Context, l api.BreakdownLink) error {
	to, err := p.end(ctx, l.To)
	if err != nil {
		return err
	}
	var from []uuid.UUID
	var refs []string // of each claim in from
	for _, x := range l.From {
		id, err := p.end(ctx, x)
		if err != nil {
			return err
		}
		// Two claims can turn out to be the same one.
		if id != to && !slices.Contains(from, id) {
			from, refs = append(from, id), append(refs, x)
		}
	}
	if len(from) == 0 {
		return nil
	}
	if l.Side == api.FOR {
		return p.support(ctx, l, from, to)
	}
	for i, id := range from {
		if err := p.objection(ctx, refs[i], l.To, id, to); err != nil {
			return err
		}
	}
	return nil
}

func (p *publication) support(ctx context.Context, l api.BreakdownLink, from []uuid.UUID, to uuid.UUID) error {
	// The proposal it comes from, if any: the same reasons for the same claim, or some of them.
	var proposal *db.Suggestion
	var read extraction.Inference
	for i, sg := range p.all {
		if sg.Kind != db.SuggestionKindINFERENCE || !p.waiting[sg.ID] {
			continue
		}
		var inf extraction.Inference
		if err := json.Unmarshal(sg.Payload, &inf); err != nil {
			return err
		}
		if inf.ConclusionRef == l.To && !slices.ContainsFunc(l.From, func(x string) bool { return !slices.Contains(inf.PremiseRefs, x) }) {
			proposal, read = &p.all[i], inf
			break
		}
	}
	reasons := make([]string, len(from))
	for i, x := range from {
		reasons[i] = x.String()
	}
	i := slices.IndexFunc(p.debate.Inferences, func(x snapshot.Inference) bool {
		return kept(x.Status) && p.same(x.ConclusionID, to.String()) && len(x.Premises) == len(reasons) &&
			!slices.ContainsFunc(reasons, func(r string) bool {
				return !slices.ContainsFunc(x.Premises, func(y string) bool { return p.same(y, r) })
			})
	})
	var id uuid.UUID
	if i >= 0 {
		id = uuid.MustParse(p.debate.Inferences[i].ID)
	} else {
		conclusion, err := p.q.GetStatement(ctx, to)
		if err != nil {
			return err
		}
		ni := newInference{DebateID: p.post.DebateID, Scheme: extraction.SchemeFor(string(conclusion.Kind), conclusion.Text), Premises: from, Conclusion: to, Actor: p.actor.ID}
		if proposal != nil {
			ni.Scheme, ni.Trace = read.Scheme, proposedBy(*proposal, read)
		}
		if l.Scheme != nil {
			ni.Scheme = *l.Scheme
		}
		inf, _, err := createInference(ctx, p.q, ni)
		if err != nil {
			return err
		}
		id = inf.ID
		p.debate.Inferences = append(p.debate.Inferences, snapshot.Inference{ID: id.String(), Premises: reasons, ConclusionID: to.String()})
	}
	p.out.Inferences = append(p.out.Inferences, id)
	if proposal == nil {
		return nil
	}
	status := db.SuggestionStatusACCEPTED
	if len(l.From) != len(read.PremiseRefs) || l.Scheme != nil && *l.Scheme != read.Scheme {
		status = db.SuggestionStatusEDITED
	}
	return p.decide(ctx, *proposal, status, pg.UUID(id))
}

// proposedBy is the provenance of an argument read in a post (F-13).
func proposedBy(sg db.Suggestion, inf extraction.Inference) json.RawMessage {
	prov := map[string]any{}
	_ = json.Unmarshal(sg.Provenance, &prov)
	prov["suggestion_id"] = sg.ID
	prov["warrant_reconstructed"] = inf.Warrant
	b, _ := json.Marshal(prov)
	return b
}

func (p *publication) objection(ctx context.Context, fromRef, toRef string, from, to uuid.UUID) error {
	var proposal *db.Suggestion
	var read extraction.Relation
	for i, sg := range p.all {
		if sg.Kind != db.SuggestionKindRELATION || !p.waiting[sg.ID] {
			continue
		}
		var r struct {
			extraction.Relation
			ToStatementID string `json:"to_statement_id"`
		}
		if err := json.Unmarshal(sg.Payload, &r); err != nil {
			return err
		}
		if r.Kind == "REBUT" && r.FromRef == fromRef && (r.ToRef == toRef || r.ToStatementID == to.String()) {
			proposal, read = &p.all[i], r.Relation
			break
		}
	}
	i := slices.IndexFunc(p.debate.Conflicts, func(x snapshot.Conflict) bool {
		return kept(x.Status) && p.same(x.SourceStatementID, from.String()) && p.same(x.TargetStatementID, to.String())
	})
	var id uuid.UUID
	if i >= 0 {
		id = uuid.MustParse(p.debate.Conflicts[i].ID)
	} else {
		cf, err := createConflict(ctx, p.q, db.CreateConflictParams{ID: uuid.New(), DebateID: p.post.DebateID, Kind: db.ConflictKindREBUT,
			SourceStatementID: pg.UUID(from), TargetStatementID: pg.UUID(to), Rationale: pg.Text(read.Rationale), CreatedBy: pg.UUID(p.actor.ID)})
		if err != nil {
			return err
		}
		id = cf.ID
		p.debate.Conflicts = append(p.debate.Conflicts, snapshot.Conflict{ID: id.String(), SourceStatementID: from.String(), TargetStatementID: to.String()})
	}
	p.out.Conflicts = append(p.out.Conflicts, id)
	if proposal == nil {
		return nil
	}
	return p.decide(ctx, *proposal, db.SuggestionStatusACCEPTED, pg.UUID(id))
}
