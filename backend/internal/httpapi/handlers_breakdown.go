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
	"elenchi/internal/words"
)

// readClaim is a claim read in a post, as the worker stores it.
type readClaim struct {
	pipeline.Passage
	pipeline.Origin // of the claim the post answers
}

// was reports what became, in the new text of a post, of the claim that this one comes from.
func (r readClaim) was(change string) bool { return r.Former != nil && r.Former.Change == change }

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
		if job := req.Body.JobId; job != nil && c.ExtractionJobID != pg.UUID(*job) {
			return errConflict("edited", "this post was edited since: what it says now is read again")
		}
		if c.WithdrawnAt.Valid {
			return errConflict("withdrawn", "put this post back first")
		}
		p, err := newPublication(ctx, q, c, u)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(p.all, awaits) {
			return errConflict("already_reviewed", "nothing read in this post awaits a decision")
		}
		for _, b := range req.Body.Claims {
			if err := p.claim(ctx, b); err != nil {
				return err
			}
		}
		if req.Body.Unlinks != nil {
			for _, id := range *req.Body.Unlinks {
				if err := p.unlink(ctx, id); err != nil {
					return err
				}
			}
		}
		if err := p.load(ctx); err != nil {
			return err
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
	left    []farewell         // claims that leave the post
	debate  *snapshot.Snapshot // as its claims are now, with the links published here, to make none twice
	find    func(string) string
	made    map[uuid.UUID]string // the links that the post makes already, and their kind
	said    map[uuid.UUID]bool   // those that it says now as before
	out     api.BreakdownResult
}

// farewell is a claim of the debate that its author leaves out of the post.
type farewell struct {
	id       uuid.UUID
	edited   bool // the post does not say it any more
	approved bool // they published it before, or else somebody who answered it did
}

func newPublication(ctx context.Context, q *db.Queries, c db.Contribution, u db.AppUser) (*publication, error) {
	p := &publication{q: q, post: c, actor: u, waiting: map[uuid.UUID]bool{}, made: map[uuid.UUID]string{}, said: map[uuid.UUID]bool{},
		out: api.BreakdownResult{Claims: map[string]uuid.UUID{}, Inferences: []uuid.UUID{}, Conflicts: []uuid.UUID{}}}
	var err error
	if p.all, err = q.ListSuggestionsByContribution(ctx, c.ID); err != nil {
		return nil, err
	}
	for _, sg := range p.all {
		p.waiting[sg.ID] = awaits(sg)
		if sg.Kind != db.SuggestionKindSPAN && !awaits(sg) {
			p.said[sg.ResultID.UUID] = true
		}
	}
	links, err := q.ListLinksOfPost(ctx, c.ID)
	for _, l := range links {
		if kept(string(l.ReviewStatus)) {
			p.made[l.ID] = l.Kind
		}
	}
	return p, err
}

// load reads the debate once the claims are published: their new words are new versions.
func (p *publication) load(ctx context.Context) error {
	var err error
	if p.debate, err = store.LoadSnapshot(ctx, p.q, p.post.DebateID); err != nil {
		return err
	}
	p.find = argumentation.Finder(p.debate)
	return nil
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

// close rejects what the author left out, and withdraws the claims that leave the debate with it.
func (p *publication) close(ctx context.Context) error {
	for _, sg := range p.all {
		if p.waiting[sg.ID] && sg.Kind == db.SuggestionKindSPAN && sg.ResultID.Valid {
			var r readClaim
			if err := json.Unmarshal(sg.Payload, &r); err != nil {
				return err
			}
			p.left = append(p.left, farewell{sg.ResultID.UUID, r.Former != nil, r.Former != nil && r.Former.Approved})
		}
		if err := p.decide(ctx, sg, db.SuggestionStatusREJECTED, uuid.NullUUID{}); err != nil {
			return err
		}
	}
	published := map[uuid.UUID]bool{}
	for _, id := range p.out.Claims {
		published[id] = true
	}
	for _, x := range p.left {
		st, err := p.current(ctx, x.id)
		if err != nil {
			return err
		}
		if published[st.ID] || st.Status == db.EditorialStatusRETRACTED { // or its author withdrew it already
			continue
		}
		if x.approved {
			held, err := p.q.ClaimHeld(ctx, db.ClaimHeldParams{Claim: st.CanonicalID.UUID, Author: p.post.AuthorID, Post: pg.UUID(p.post.ID)})
			if err != nil {
				return err
			}
			if held {
				continue
			}
		}
		why := "left out"
		if x.edited {
			why = "not said"
		}
		if err := withdrawClaim(ctx, p.q, st, p.actor.ID, why); err != nil {
			return err
		}
	}
	return nil
}

// current gives a claim of the debate as it is now.
func (p *publication) current(ctx context.Context, id uuid.UUID) (db.Statement, error) {
	return p.q.GetDebateStatement(ctx, db.GetDebateStatementParams{StatementID: id, DebateID: p.post.DebateID})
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
		st, err := p.current(ctx, sg.ResultID.UUID)
		p.out.Claims[b.Ref] = st.ID // published before
		return err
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
	if sg.ResultID.Valid { // the debate has it: the post said it before, or somebody answered it already
		was, err := p.current(ctx, sg.ResultID.UUID)
		if err != nil {
			return err
		}
		other := known && st.CanonicalID != was.CanonicalID
		switch reworded := r.was(pipeline.Reworded); {
		case reworded && (other || !known && b.Apart != nil && *b.Apart):
			p.left = append(p.left, farewell{was.ID, true, r.Former.Approved})
		case other:
			err = p.merge(ctx, sg, was.ID, st.ID)
		default:
			st, known = was, true
			if st.Status == db.EditorialStatusRETRACTED { // by its author meanwhile
				st, err = putClaimBack(ctx, p.q, st, p.actor.ID, "put back")
			}
			if err == nil && (st.Text != text || string(st.Kind) != kind) {
				why := "reworded"
				if reworded {
					why = "edited"
				}
				st, err = revise(ctx, p.q, st, p.actor.ID, decided(p.post.Language, why), func(n *db.CreateStatementParams) {
					if string(n.Kind) != kind {
						n.Structured = r.Structured
					}
					n.Text, n.Kind, n.Language = text, db.StatementKind(kind), p.post.Language
				})
			}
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
	if p.post.AuthorID == p.actor.ID {
		if err := acceptOwnClaim(ctx, p.q, p.actor, st); err != nil {
			return err
		}
	}
	p.out.Claims[b.Ref] = st.ID
	return p.decide(ctx, sg, status, pg.UUID(st.ID))
}

// answered gives the claim the post answers, and publishes it if it is not yet.
func (p *publication) answered(ctx context.Context, sg db.Suggestion, r readClaim) (uuid.UUID, error) {
	var st db.Statement
	var err error
	if r.Statement.Valid {
		st, err = p.current(ctx, r.Statement.UUID)
	} else {
		st, err = p.publishAnswered(ctx, sg, r)
	}
	if err != nil {
		return uuid.Nil, err
	}
	p.out.Claims[sg.Ref] = st.ID
	return st.ID, p.decide(ctx, sg, db.SuggestionStatusACCEPTED, pg.UUID(st.ID))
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
	own, said, err := p.asReadNow(ctx, c, r)
	if err != nil {
		return none, err
	}
	if own.ResultID.Valid {
		st, err := p.current(ctx, own.ResultID.UUID)
		if err != nil || st.Status != db.EditorialStatusRETRACTED {
			return st, err
		}
		said = false // its author withdrew it since
	}
	ns := newStatement{DebateID: c.DebateID, Text: r.CanonicalText, Kind: r.Kind, Language: c.Language, Structured: r.Structured,
		Actor: p.actor.ID, Trace: map[string]any{"suggestion_id": sg.ID, "job_id": sg.JobID}}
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

// asReadNow gives the proposal of the claim answered in the post that makes it, and whether its
// author says it: they can have left it out since, or edited the post.
func (p *publication) asReadNow(ctx context.Context, c db.Contribution, r readClaim) (db.Suggestion, bool, error) {
	own, err := p.q.GetSuggestion(ctx, r.Source.SuggestionID)
	if err != nil || own.ResultID.Valid || c.ExtractionJobID == pg.UUID(own.JobID) {
		return own, own.Status != db.SuggestionStatusREJECTED, err
	}
	now, err := p.q.ListSuggestionsByContribution(ctx, c.ID)
	for _, sg := range now {
		var x readClaim
		if sg.Kind == db.SuggestionKindSPAN && json.Unmarshal(sg.Payload, &x) == nil && !x.Implicit && !x.Answered && words.Same(x.CanonicalText, r.CanonicalText) {
			return sg, sg.Status != db.SuggestionStatusREJECTED, err
		}
	}
	return db.Suggestion{}, false, err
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

// decided is why its author changes a claim, for its history: in the language of the claim. The
// first two are for a claim that was answered before its author came to it.
func decided(language, what string) string { return decisions[what].In(i18n.Parse(language)) }

var decisions = map[string]i18n.Words{
	"reworded": {i18n.EN: "Corrected by its author when reviewing the post", i18n.FR: "Corrigée par son auteur en relisant son message",
		i18n.ES: "Corregida por su autor al revisar su mensaje", i18n.DE: "Vom Autor bei der Durchsicht des Beitrags korrigiert",
		i18n.IT: "Corretta dal suo autore rileggendo il messaggio", i18n.PT: "Corrigida pelo autor ao rever a mensagem"},
	"left out": {i18n.EN: "Left out by its author when reviewing the post", i18n.FR: "Écartée par son auteur en relisant son message",
		i18n.ES: "Descartada por su autor al revisar su mensaje", i18n.DE: "Vom Autor bei der Durchsicht des Beitrags ausgelassen",
		i18n.IT: "Scartata dal suo autore rileggendo il messaggio", i18n.PT: "Descartada pelo autor ao rever a mensagem"},
	"edited": {i18n.EN: "Corrected by its author when editing the post", i18n.FR: "Corrigée par son auteur en modifiant son message",
		i18n.ES: "Corregida por su autor al editar su mensaje", i18n.DE: "Vom Autor beim Bearbeiten des Beitrags korrigiert",
		i18n.IT: "Corretta dal suo autore modificando il messaggio", i18n.PT: "Corrigida pelo autor ao editar a mensagem"},
	"not said": {i18n.EN: "Withdrawn by its author when editing the post", i18n.FR: "Retirée par son auteur en modifiant son message",
		i18n.ES: "Retirada por su autor al editar su mensaje", i18n.DE: "Vom Autor beim Bearbeiten des Beitrags zurückgezogen",
		i18n.IT: "Ritirata dal suo autore modificando il messaggio", i18n.PT: "Retirada pelo autor ao editar a mensagem"},
	"withdrawn": {i18n.EN: "Withdrawn by its author", i18n.FR: "Retirée par son auteur",
		i18n.ES: "Retirada por su autor", i18n.DE: "Vom Autor zurückgezogen", i18n.IT: "Ritirata dal suo autore", i18n.PT: "Retirada pelo autor"},
	"put back": {i18n.EN: "Put back by its author", i18n.FR: "Remise par son auteur",
		i18n.ES: "Repuesta por su autor", i18n.DE: "Vom Autor wieder eingestellt", i18n.IT: "Rimessa dal suo autore", i18n.PT: "Recolocada pelo autor"},
	"post withdrawn": {i18n.EN: "Withdrawn with its author's post", i18n.FR: "Retirée avec le message de son auteur",
		i18n.ES: "Retirada con el mensaje de su autor", i18n.DE: "Mit dem Beitrag des Autors zurückgezogen",
		i18n.IT: "Ritirata con il messaggio del suo autore", i18n.PT: "Retirada com a mensagem do autor"},
	"post put back": {i18n.EN: "Put back with its author's post", i18n.FR: "Remise avec le message de son auteur",
		i18n.ES: "Repuesta con el mensaje de su autor", i18n.DE: "Mit dem Beitrag des Autors wieder eingestellt",
		i18n.IT: "Rimessa con il messaggio del suo autore", i18n.PT: "Recolocada com a mensagem do autor"},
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
		if err := inDebate(ctx, p.q, p.post.DebateID, twin.ID); err != nil {
			return db.Statement{}, false, err
		}
		if err := p.decide(ctx, d, db.SuggestionStatusACCEPTED, pg.UUID(twin.ID)); err != nil {
			return db.Statement{}, false, err
		}
	}
	st, err := claimIn(ctx, p.q, p.post.DebateID, *b.StatementId)
	return st, err == nil, err
}

// end gives the claim at one end of a link.
func (p *publication) end(ctx context.Context, x string) (uuid.UUID, error) {
	if id, ok := p.out.Claims[x]; ok {
		return id, nil
	}
	if sg, ok := p.read(x); ok {
		if sg.ResultID.Valid && !p.waiting[sg.ID] {
			st, err := p.current(ctx, sg.ResultID.UUID)
			return st.ID, err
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
	st, err := claimIn(ctx, p.q, p.post.DebateID, id)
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
		ni.Post = pg.UUID(p.post.ID)
		inf, _, err := createInference(ctx, p.q, ni)
		if err != nil {
			return err
		}
		if p.post.AuthorID == p.actor.ID {
			if err := acceptOwnArgument(ctx, p.q, p.actor, inf.ID); err != nil {
				return err
			}
		}
		id = inf.ID
		p.debate.Inferences = append(p.debate.Inferences, snapshot.Inference{ID: id.String(), Premises: reasons, ConclusionID: to.String()})
	}
	p.out.Inferences = append(p.out.Inferences, id)
	if err := p.replace(ctx, id, "inference", reasons, to.String()); err != nil {
		return err
	}
	if proposal == nil {
		return nil
	}
	status := db.SuggestionStatusACCEPTED
	if len(l.From) != len(read.PremiseRefs) || l.Scheme != nil && *l.Scheme != read.Scheme {
		status = db.SuggestionStatusEDITED
	}
	return p.decide(ctx, *proposal, status, pg.UUID(id))
}

// unlink withdraws a link that the post makes. One that somebody else makes too stays theirs.
func (p *publication) unlink(ctx context.Context, id uuid.UUID) error {
	kind, ok := p.made[id]
	if !ok {
		return nil
	}
	delete(p.made, id)
	return proposal{kind: kind, id: id}.leave(ctx, p.q, p.actor.ID)
}

// replace withdraws what the post said before it was edited of the same claims, and does not say
// any more, or the contrary of what it says now.
func (p *publication) replace(ctx context.Context, by uuid.UUID, kind string, from []string, to string) error {
	delete(p.made, by)
	between := func(a []string, b string) bool {
		return slices.ContainsFunc(from, func(x string) bool {
			return p.same(b, to) && slices.ContainsFunc(a, func(y string) bool { return p.same(x, y) }) ||
				p.same(b, x) && slices.ContainsFunc(a, func(y string) bool { return p.same(to, y) })
		})
	}
	var gone []uuid.UUID
	add := func(id, other string, a []string, b string) {
		if x := uuid.MustParse(id); p.made[x] != "" && (kind != other || !p.said[x]) && between(a, b) {
			gone = append(gone, x)
		}
	}
	for _, x := range p.debate.Inferences {
		add(x.ID, "inference", x.Premises, x.ConclusionID)
	}
	for _, x := range p.debate.Conflicts {
		add(x.ID, "conflict", []string{x.SourceStatementID}, x.TargetStatementID)
	}
	for _, id := range gone {
		if err := p.unlink(ctx, id); err != nil {
			return err
		}
	}
	return nil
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
			proposal = &p.all[i]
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
			SourceStatementID: pg.UUID(from), TargetStatementID: pg.UUID(to), CreatedBy: pg.UUID(p.actor.ID), ContributionID: pg.UUID(p.post.ID)})
		if err != nil {
			return err
		}
		id = cf.ID
		p.debate.Conflicts = append(p.debate.Conflicts, snapshot.Conflict{ID: id.String(), SourceStatementID: from.String(), TargetStatementID: to.String()})
	}
	p.out.Conflicts = append(p.out.Conflicts, id)
	if err := p.replace(ctx, id, "conflict", []string{from.String()}, to.String()); err != nil {
		return err
	}
	if proposal == nil {
		return nil
	}
	return p.decide(ctx, *proposal, db.SuggestionStatusACCEPTED, pg.UUID(id))
}
