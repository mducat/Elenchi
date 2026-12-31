package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/google/uuid"

	api "elenchi/internal/apigen"
	"elenchi/internal/db"
	"elenchi/internal/doi"
	"elenchi/internal/domain"
	"elenchi/internal/events"
	"elenchi/internal/extraction"
	"elenchi/internal/pg"
	"elenchi/internal/trust"
	"elenchi/internal/words"
)

type occurrenceRef struct {
	ContributionID uuid.UUID
	Start, End     int
}

// maxClaim is how long a claim can be, in code points, as the API says.
const maxClaim = 1000

type newStatement struct {
	DebateID    uuid.UUID
	Text        string
	Kind        string
	Language    string
	Granularity db.GranularityLayer
	Scope       json.RawMessage
	Structured  json.RawMessage
	Actor       uuid.UUID
	Author      uuid.UUID // whose claim it is, when not the actor's
	Occurrence  *occurrenceRef
	Trace       map[string]any // e.g. suggestion id, for the event payload
}

// createStatement inserts a canonical statement (its own version-chain root), adds it
// to the debate and links the surface occurrence (F-01, F-02). Must run in a tx.
func createStatement(ctx context.Context, q *db.Queries, ns newStatement) (db.Statement, error) {
	ns.Text = strings.TrimSpace(ns.Text)
	if ns.Text == "" {
		return db.Statement{}, errBadRequest("invalid_text", "statement text is empty")
	}
	if !domain.ValidKind(ns.Kind) {
		return db.Statement{}, errBadRequest("invalid_kind", "unknown statement kind")
	}
	if ns.Granularity == "" {
		ns.Granularity = db.GranularityLayerCANONICAL
	}
	if len(ns.Scope) == 0 {
		ns.Scope = json.RawMessage("{}")
	}
	if len(ns.Structured) == 0 {
		ns.Structured = json.RawMessage("{}")
	}
	if err := extraction.ValidateStructured(ns.Kind, ns.Structured); err != nil {
		return db.Statement{}, errUnprocessable("invalid_structured", firstLine(err.Error()))
	}
	if ns.Author == uuid.Nil {
		ns.Author = ns.Actor
	}
	id := uuid.New()
	st, err := q.CreateStatement(ctx, db.CreateStatementParams{
		ID: id, CanonicalID: pg.UUID(id), Text: ns.Text, Kind: db.StatementKind(ns.Kind), Language: ns.Language,
		Granularity: ns.Granularity, Scope: ns.Scope, Structured: ns.Structured, Status: db.EditorialStatusUNVERIFIED,
		Version: 1, CreatedBy: pg.UUID(ns.Author),
	})
	if err != nil {
		return st, err
	}
	if err := q.AddDebateStatement(ctx, db.AddDebateStatementParams{DebateID: ns.DebateID, StatementID: st.ID}); err != nil {
		return st, err
	}
	if ns.Occurrence != nil {
		if err := linkOccurrence(ctx, q, ns.DebateID, st.ID, *ns.Occurrence, ns.Actor); err != nil {
			return st, err
		}
	}
	payload := map[string]any{"kind": st.Kind, "debate_id": ns.DebateID}
	for k, v := range ns.Trace {
		payload[k] = v
	}
	return st, events.Append(ctx, q, service, events.Event{Type: events.StatementCreated, AggregateType: "statement",
		AggregateID: st.ID, Actor: pg.UUID(ns.Actor), Payload: payload})
}

// linkOccurrence records OCCURS_AS with the exact surface quote (P2: provenance kept).
func linkOccurrence(ctx context.Context, q *db.Queries, debateID, statementID uuid.UUID, o occurrenceRef, actor uuid.UUID) error {
	c, err := q.GetContribution(ctx, o.ContributionID)
	if err != nil {
		return err
	}
	if c.DebateID != debateID {
		return errUnprocessable("occurrence_debate_mismatch", "the contribution belongs to another debate")
	}
	runes := []rune(c.Text)
	if o.Start < 0 || o.End > len(runes) || o.Start >= o.End {
		return errUnprocessable("invalid_span", "span offsets are outside the contribution text")
	}
	return q.CreateOccurrence(ctx, db.CreateOccurrenceParams{
		ID: uuid.New(), ContributionID: c.ID, StatementID: statementID, SpanStart: int32(o.Start), SpanEnd: int32(o.End),
		Quote: string(runes[o.Start:o.End]), CreatedBy: pg.UUID(actor),
	})
}

func (s *Server) CreateStatement(ctx context.Context, req api.CreateStatementRequestObject) (api.CreateStatementResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	if _, err := s.readableDebate(ctx, req.DebateId); err != nil {
		return nil, err
	}
	ns := statementFromCreate(req.DebateId, u.ID, *req.Body)
	var st db.Statement
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		var err error
		if st, err = createStatement(ctx, q, ns); err != nil {
			return err
		}
		return acceptOwnClaim(ctx, q, u, st)
	})
	if err != nil {
		return nil, err
	}
	return api.CreateStatement201JSONResponse(toStatement(st, false)), nil
}

func statementFromCreate(debateID, actor uuid.UUID, b api.StatementCreate) newStatement {
	ns := newStatement{DebateID: debateID, Text: b.Text, Kind: string(b.Kind), Language: b.Language,
		Scope: fromMap(b.Scope), Structured: fromMap(b.Structured), Actor: actor}
	if b.Granularity != nil {
		ns.Granularity = db.GranularityLayer(*b.Granularity)
	}
	if b.Occurrence != nil {
		ns.Occurrence = &occurrenceRef{ContributionID: b.Occurrence.ContributionId, Start: b.Occurrence.Start, End: b.Occurrence.End}
	}
	return ns
}

func (s *Server) ListDebateStatements(ctx context.Context, req api.ListDebateStatementsRequestObject) (api.ListDebateStatementsResponseObject, error) {
	if _, err := s.readableDebate(ctx, req.DebateId); err != nil {
		return nil, err
	}
	rows, err := s.Store.Q.ListDebateStatements(ctx, db.ListDebateStatementsParams{DebateID: req.DebateId, Limit: limitOr(req.Params.Limit, 200)})
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
	}
	hidden := s.hiddenSet(ctx, s.Store.Q, "statement", ids)
	out := make([]api.Statement, 0, len(rows))
	for _, r := range rows {
		if hidden[r.ID] {
			r.Text = hiddenText(ctx)
		}
		out = append(out, toStatement(r, false))
	}
	return api.ListDebateStatements200JSONResponse(out), nil
}

func (s *Server) GetStatement(ctx context.Context, req api.GetStatementRequestObject) (api.GetStatementResponseObject, error) {
	q := s.Store.Q
	st, err := q.GetStatement(ctx, req.StatementId)
	if err != nil {
		return nil, err
	}
	superseded, err := q.IsSuperseded(ctx, pg.UUID(st.ID))
	if err != nil {
		return nil, err
	}
	versions, err := q.ListStatementVersions(ctx, st.CanonicalID)
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, 0, len(versions))
	st.Text = s.maskStatement(ctx, st.ID, st.Text)
	author, err := authorOf(ctx, q, st)
	if err != nil {
		return nil, err
	}
	detail := api.StatementDetail{Statement: toStatement(st, superseded), Author: pg.UUIDOrNil(author), Versions: []api.Statement{},
		Sources: []api.SourceLink{}, Occurrences: []api.Occurrence{}, Relations: []api.StatementRelation{}, Similar: []api.SimilarStatement{},
		Debates: []api.DebateRef{}}
	written, err := llmClaims(ctx, q, []uuid.UUID{st.CanonicalID.UUID})
	if err != nil {
		return nil, err
	}
	detail.Llm = written[st.CanonicalID.UUID]
	for i, v := range versions {
		ids = append(ids, v.ID)
		v.Text = s.maskStatement(ctx, v.ID, v.Text)
		detail.Versions = append(detail.Versions, toStatement(v, i < len(versions)-1))
	}
	if len(ids) == 0 {
		ids = []uuid.UUID{st.ID}
	}
	srcs, err := q.ListSourcesForStatements(ctx, db.ListSourcesForStatementsParams{StatementIds: ids, Viewer: viewerID(ctx)})
	if err != nil {
		return nil, err
	}
	evidence := make([]trust.SourceEvidence, 0, len(srcs))
	for _, l := range srcs {
		detail.Sources = append(detail.Sources, api.SourceLink{StatementId: l.StatementID, Role: l.Role, Locator: toMap(l.Locator),
			IndependenceGroup: pg.StrPtr(l.IndependenceGroup), OnlyGroup: pg.StrPtr(l.GroupName), Source: toSource(l.Source)})
		level := 0
		if l.Source.HierarchyLevel.Valid {
			level = int(l.Source.HierarchyLevel.Int16)
		}
		evidence = append(evidence, trust.SourceEvidence{SourceID: l.Source.ID.String(), Role: l.Role, HierarchyLevel: level,
			IndependenceGroup: l.IndependenceGroup.String, Retracted: l.Source.CorrectionStatus == "RETRACTED"})
	}
	if ind, err := trust.Assess(evidence); err == nil {
		detail.Trust = toTrust(ind)
	}
	occs, err := q.ListOccurrencesByStatement(ctx, db.ListOccurrencesByStatementParams{StatementIds: ids, Viewer: viewerID(ctx)})
	if err != nil {
		return nil, err
	}
	for _, o := range occs {
		detail.Occurrences = append(detail.Occurrences, api.Occurrence{Id: o.ID, ContributionId: o.ContributionID, StatementId: o.StatementID,
			Start: int(o.SpanStart), End: int(o.SpanEnd), Quote: o.Quote, CreatedAt: ts(o.CreatedAt)})
	}
	debateIDs, err := q.ListStatementDebates(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, id := range debateIDs {
		d, err := s.readableDebate(ctx, id)
		var ae *apiError
		if errors.As(err, &ae) && ae.Status == http.StatusNotFound {
			continue // not visible to this reader: not listed
		} else if err != nil {
			return nil, err
		}
		models := modelsOnly(d)
		ref := api.DebateRef{Id: d.ID, Title: d.Title, ConcludedAt: pg.TimePtr(d.ConcludedAt), ModelsOnly: &models}
		if d.ArchivedAt.Valid {
			ref.Archived = &d.ArchivedAt.Valid
		}
		if _, _, err := s.withDocuments(ctx, id); err == nil {
			yes := true
			ref.Documents = &yes
		}
		detail.Debates = append(detail.Debates, ref)
	}
	rels, err := q.ListStatementRelations(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, r := range rels {
		detail.Relations = append(detail.Relations, toRelation(r))
	}
	sims, err := q.FindSimilarStatements(ctx, db.FindSimilarStatementsParams{Text: st.Text, ExcludeID: st.ID, Viewer: viewerID(ctx), MaxResults: 5})
	if err != nil {
		return nil, err
	}
	for _, sm := range sims {
		inChain := false
		for _, id := range ids {
			inChain = inChain || id == sm.ID
		}
		if !inChain {
			detail.Similar = append(detail.Similar, api.SimilarStatement{Id: sm.ID, Text: sm.Text, Kind: api.StatementKind(sm.Kind), Score: sm.Score, Method: "lexical-trgm"})
		}
	}
	return api.GetStatement200JSONResponse(detail), nil
}

func (s *Server) ReviseStatement(ctx context.Context, req api.ReviseStatementRequestObject) (api.ReviseStatementResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	b := req.Body
	var st db.Statement
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		old, err := q.GetStatement(ctx, req.StatementId)
		if err != nil {
			return err
		}
		author, err := authorOf(ctx, q, old)
		if err != nil {
			return err
		}
		if !isReviewer(u) {
			if author != pg.UUID(u.ID) {
				// Others propose competing formulations instead of overwriting (§5.5).
				return errForbidden("not_author", "only the author or a reviewer can revise; propose a new statement and a REFINES/DUPLICATE_OF relation instead")
			}
			if old.Status == db.EditorialStatusRETRACTED {
				return errClaimWithdrawn() // to be put back first
			}
			if b.Status != nil && *b.Status == api.EditorialStatusRETRACTED {
				if err := onlyTheirs(ctx, q, old, u); err != nil {
					return err
				}
			}
		}
		sup, err := q.IsSuperseded(ctx, pg.UUID(old.ID))
		if err != nil {
			return err
		}
		if sup {
			return errConflict("stale_version", "this version has already been revised; revise the latest version")
		}
		st, err = revise(ctx, q, old, u.ID, b.Reason, func(p *db.CreateStatementParams) {
			if b.Text != nil {
				p.Text = strings.TrimSpace(*b.Text)
			}
			if b.Kind != nil {
				p.Kind = db.StatementKind(*b.Kind)
			}
			if b.Scope != nil {
				p.Scope = fromMap(b.Scope)
			}
			if b.Structured != nil {
				p.Structured = fromMap(b.Structured)
			}
			if b.Status != nil {
				p.Status = db.EditorialStatus(*b.Status)
			}
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	return api.ReviseStatement201JSONResponse(toStatement(st, false)), nil
}

// authorOf gives who made a claim, whoever revised it since.
func authorOf(ctx context.Context, q *db.Queries, st db.Statement) (uuid.NullUUID, error) {
	if !st.CanonicalID.Valid || st.CanonicalID.UUID == st.ID {
		return st.CreatedBy, nil
	}
	first, err := q.GetStatement(ctx, st.CanonicalID.UUID)
	return first.CreatedBy, err
}

// revise publishes a new version of a claim. What was linked to the old one is linked to it; once
// the words change, what was decided about them is to be checked. Withdrawing a claim and putting
// it back are versions too.
func revise(ctx context.Context, q *db.Queries, old db.Statement, actor uuid.UUID, reason string, change func(*db.CreateStatementParams)) (db.Statement, error) {
	p := db.CreateStatementParams{
		ID: uuid.New(), CanonicalID: old.CanonicalID, Text: old.Text, Kind: old.Kind, Language: old.Language,
		Granularity: old.Granularity, Scope: old.Scope, Structured: old.Structured, Status: old.Status,
		Version: old.Version + 1, RevisionReason: pg.Text(strings.TrimSpace(reason)), CreatedBy: pg.UUID(actor), Supersedes: pg.UUID(old.ID),
	}
	change(&p)
	if len(p.Structured) == 0 {
		p.Structured = json.RawMessage("{}")
	}
	if err := extraction.ValidateStructured(string(p.Kind), p.Structured); err != nil {
		return db.Statement{}, errUnprocessable("invalid_structured", firstLine(err.Error()))
	}
	st, err := q.CreateStatement(ctx, p)
	if err != nil {
		return st, err
	}
	if err := q.CopyDebateMembership(ctx, db.CopyDebateMembershipParams{NewID: st.ID, OldID: old.ID}); err != nil {
		return st, err
	}
	if st.Kind != old.Kind || !words.Same(st.Text, old.Text) {
		if err := q.OutdateReviewsOfClaim(ctx, st.CanonicalID); err != nil {
			return st, err
		}
	}
	switch gone := db.EditorialStatusRETRACTED; {
	case st.Status == gone && old.Status != gone:
		err = q.ReopenQuestionsAnsweredBy(ctx, st.CanonicalID)
	case st.Status != gone && old.Status == gone:
		err = answerAgain(ctx, q, st)
	}
	if err != nil {
		return st, err
	}
	return st, events.Append(ctx, q, service, events.Event{Type: events.StatementRevised, AggregateType: "statement",
		AggregateID: st.ID, Actor: pg.UUID(actor), Payload: map[string]any{"supersedes": old.ID, "version": st.Version, "status": st.Status}})
}

// WithdrawStatement takes a claim out of the debate for its author, with the links it has a part
// in. It stays when somebody else makes it too or rests on it.
func (s *Server) WithdrawStatement(ctx context.Context, req api.WithdrawStatementRequestObject) (api.WithdrawStatementResponseObject, error) {
	return api.WithdrawStatement204Response{}, s.changeClaim(ctx, req.StatementId, func(ctx context.Context, q *db.Queries, u db.AppUser, st db.Statement) error {
		if st.Status == db.EditorialStatusRETRACTED {
			return nil
		}
		if err := onlyTheirs(ctx, q, st, u); err != nil {
			return err
		}
		return withdrawClaim(ctx, q, st, u.ID, "withdrawn")
	})
}

// PutBackStatement puts a claim back in the debate for the author who withdrew it.
func (s *Server) PutBackStatement(ctx context.Context, req api.PutBackStatementRequestObject) (api.PutBackStatementResponseObject, error) {
	return api.PutBackStatement204Response{}, s.changeClaim(ctx, req.StatementId, func(ctx context.Context, q *db.Queries, u db.AppUser, st db.Statement) error {
		if st.Status != db.EditorialStatusRETRACTED {
			return nil
		}
		if st.CreatedBy != pg.UUID(u.ID) {
			return errConflict("retracted", "a reviewer retracted this claim")
		}
		_, err := putClaimBack(ctx, q, st, u.ID, "put back")
		return err
	})
}

// onlyTheirs refuses to withdraw a claim that is not only its author's.
func onlyTheirs(ctx context.Context, q *db.Queries, st db.Statement, author db.AppUser) error {
	held, err := q.ClaimHeld(ctx, db.ClaimHeldParams{Claim: st.CanonicalID.UUID, Author: author.ID})
	if err == nil && held {
		err = errConflict("claim_in_use", "somebody else makes this claim too, or rests on it")
	}
	return err
}

// changeClaim lets the author of a claim change its current version.
func (s *Server) changeClaim(ctx context.Context, id uuid.UUID, do func(context.Context, *db.Queries, db.AppUser, db.Statement) error) error {
	u, err := requireUser(ctx)
	if err != nil {
		return err
	}
	return s.Store.InTx(ctx, func(q *db.Queries) error {
		st, err := q.GetCurrentStatement(ctx, id)
		if err != nil {
			return err
		}
		author, err := authorOf(ctx, q, st)
		if err != nil {
			return err
		}
		if author != pg.UUID(u.ID) {
			return errForbidden("not_author", "only the author of this claim can do that")
		}
		return do(ctx, q, u, st)
	})
}

// withdrawClaim records that a claim is withdrawn, and why.
func withdrawClaim(ctx context.Context, q *db.Queries, st db.Statement, actor uuid.UUID, why string) error {
	_, err := revise(ctx, q, st, actor, decided(st.Language, why), func(n *db.CreateStatementParams) { n.Status = db.EditorialStatusRETRACTED })
	return err
}

// putClaimBack gives a claim the status it had before it was withdrawn, and says why.
func putClaimBack(ctx context.Context, q *db.Queries, st db.Statement, actor uuid.UUID, why string) (db.Statement, error) {
	versions, err := q.ListStatementVersions(ctx, st.CanonicalID)
	if err != nil {
		return st, err
	}
	was := db.EditorialStatusUNVERIFIED
	for _, v := range versions {
		if v.Status != db.EditorialStatusRETRACTED {
			was = v.Status
		}
	}
	return revise(ctx, q, st, actor, decided(st.Language, why), func(n *db.CreateStatementParams) { n.Status = was })
}

// answerAgain gives a claim that is back to the questions it answered, with the verdicts on it.
func answerAgain(ctx context.Context, q *db.Queries, st db.Statement) error {
	questions, err := q.ListQuestionsAnsweredBefore(ctx, st.CanonicalID)
	if err != nil {
		return err
	}
	for _, cq := range questions {
		agg, status, err := assessment(ctx, q, cq.ID, cq.WithdrawnAnswerID.UUID)
		if err != nil {
			return err
		}
		if err := q.AnswerQuestionAgain(ctx, db.AnswerQuestionAgainParams{ID: cq.ID, AnswerAssessment: agg, Status: status}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) AttachSource(ctx context.Context, req api.AttachSourceRequestObject) (api.AttachSourceResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	b := req.Body
	correction := "UNKNOWN"
	if b.Source.Uri != nil && doi.Parse(*b.Source.Uri) != "" {
		id := doi.Parse(*b.Source.Uri)
		address := doi.Address(id)
		b.Source.Uri = &address
		if s.isRetracted(ctx, id) {
			correction = "RETRACTED"
		}
	} else if b.Source.Uri != nil && *b.Source.Uri != "" {
		pu, err := url.Parse(*b.Source.Uri)
		if err != nil || (pu.Scheme != "https" && pu.Scheme != "http" && pu.Scheme != "doi" && pu.Scheme != "urn") {
			return nil, errBadRequest("invalid_uri", "source URI must be http(s), doi: or urn:")
		}
		// URIs are stored as data and never fetched by the API (SSRF, §12.7): of a DOI, only the
		// registry is asked.
	}
	var link api.SourceLink
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		if _, err := q.GetStatement(ctx, req.StatementId); err != nil {
			return err
		}
		src, err := q.CreateSource(ctx, db.CreateSourceParams{
			ID: uuid.New(), SourceType: string(b.Source.SourceType), HierarchyLevel: pg.Int2(b.Source.HierarchyLevel),
			Title: strings.TrimSpace(b.Source.Title), Publisher: pg.TextPtr(b.Source.Publisher), Uri: pg.TextPtr(b.Source.Uri),
			PublishedAt: pg.Time(b.Source.PublishedAt), RetrievedAt: pg.Time(b.Source.RetrievedAt),
			Citation: fromMap(b.Source.Citation), CreatedBy: pg.UUID(u.ID), CorrectionStatus: correction,
		})
		if err != nil {
			return err
		}
		locator := fromMap(b.Locator)
		if err := q.AttachSource(ctx, db.AttachSourceParams{StatementID: req.StatementId, SourceID: src.ID, Role: string(b.Role),
			Locator: locator, IndependenceGroup: pg.TextPtr(b.IndependenceGroup), CreatedBy: pg.UUID(u.ID)}); err != nil {
			return err
		}
		link = api.SourceLink{StatementId: req.StatementId, Role: string(b.Role), Locator: toMap(locator),
			IndependenceGroup: b.IndependenceGroup, Source: toSource(src)}
		return events.Append(ctx, q, service, events.Event{Type: events.SourceAttached, AggregateType: "statement",
			AggregateID: req.StatementId, Actor: pg.UUID(u.ID), Payload: map[string]any{"source_id": src.ID, "role": b.Role}})
	})
	if err != nil {
		return nil, err
	}
	return api.AttachSource201JSONResponse(link), nil
}

func toTrust(ind trust.Indicator) *api.TrustIndicator {
	o := ind.Report.Result
	merged := ind.Report.DependentMerged
	retracted := ind.Retracted
	return &api.TrustIndicator{Label: api.TrustIndicatorLabel(ind.Label), Belief: o.Belief, Disbelief: o.Disbelief,
		Uncertainty: o.Uncertainty, Expected: ind.Report.Expected, Supporting: ind.Supporting, Contesting: ind.Contesting,
		Context: ind.Context, Retracted: &retracted, IndependentGroups: ind.IndependentGroups, DependentMerged: &merged,
		Assumptions: ind.Report.Assumptions}
}

// Search finds debates and claims across every debate the caller can see.
func (s *Server) Search(ctx context.Context, req api.SearchRequestObject) (api.SearchResponseObject, error) {
	q := strings.TrimSpace(req.Params.Q)
	if len([]rune(q)) < 2 {
		return nil, errBadRequest("query_too_short", "type at least two characters")
	}
	limit := int32(20)
	if req.Params.Limit != nil {
		limit = int32(*req.Params.Limit)
	}
	// The query is matched as a literal substring: LIKE wildcards are escaped.
	pattern := "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(q) + "%"
	viewer := viewerID(ctx)
	out := api.SearchResults{Query: q, Debates: []api.Debate{}, Statements: []api.SearchStatement{}}
	drows, err := s.Store.Q.SearchDebates(ctx, db.SearchDebatesParams{Q: q, Pattern: pattern, Viewer: viewer, MaxResults: limit})
	if err != nil {
		return nil, err
	}
	ds := make([]db.Debate, 0, len(drows))
	for _, r := range drows {
		ds = append(ds, r.Debate)
	}
	out.Debates = s.debateViews(ctx, ds)
	srows, err := s.Store.Q.SearchStatements(ctx, db.SearchStatementsParams{Q: q, Pattern: pattern, Viewer: viewer, MaxResults: limit})
	if err != nil {
		return nil, err
	}
	titles := map[uuid.UUID]string{}
	for _, r := range srows {
		item := api.SearchStatement{Id: r.ID, Text: r.Text, Kind: api.StatementKind(r.Kind), Score: r.Score, Debates: []api.DebateRef{}}
		for _, id := range r.DebateIds {
			if _, ok := titles[id]; !ok {
				if d, err := s.Store.Q.GetDebate(ctx, id); err == nil {
					titles[id] = d.Title
				}
			}
			item.Debates = append(item.Debates, api.DebateRef{Id: id, Title: titles[id]})
		}
		out.Statements = append(out.Statements, item)
	}
	return api.Search200JSONResponse(out), nil
}
