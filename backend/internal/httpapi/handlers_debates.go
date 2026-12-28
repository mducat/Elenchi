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
	"elenchi/internal/domain"
	"elenchi/internal/events"
	"elenchi/internal/i18n"
	"elenchi/internal/notify"
	"elenchi/internal/pg"
	"elenchi/internal/snapshot"
	"elenchi/internal/store"
	"elenchi/internal/summary"
	"elenchi/internal/words"
)

func (s *Server) ListDebates(ctx context.Context, req api.ListDebatesRequestObject) (api.ListDebatesResponseObject, error) {
	before, err := decodeCursor(req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	limit := limitOr(req.Params.Limit, 50)
	rows, err := s.Store.Q.ListVisibleDebates(ctx, db.ListVisibleDebatesParams{Limit: limit, Before: before, Viewer: viewerID(ctx), Theme: pg.TextPtr((*string)(req.Params.Theme)), Language: pg.TextPtr(req.Params.Language)})
	if err != nil {
		return nil, err
	}
	out := api.DebateList{Items: s.debateViews(ctx, rows)}
	if len(rows) == int(limit) {
		c := encodeCursor(rows[len(rows)-1].CreatedAt.Time)
		out.NextCursor = &c
	}
	return api.ListDebates200JSONResponse(out), nil
}

func (s *Server) CreateDebate(ctx context.Context, req api.CreateDebateRequestObject) (api.CreateDebateResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	lang := "en"
	if req.Body.Language != nil {
		lang = string(*req.Body.Language)
	}
	visibility := "PUBLIC"
	if req.Body.Visibility != nil {
		visibility = string(*req.Body.Visibility)
	}
	group := pg.UUIDPtr(req.Body.GroupId)
	if group.Valid {
		// Any member may open a debate in their group.
		if _, err := s.Store.Q.GetGroupMembership(ctx, db.GetGroupMembershipParams{GroupID: group.UUID, UserID: u.ID}); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, errNotFound("group")
			}
			return nil, err
		}
	} else if visibility == "PRIVATE" {
		return nil, errBadRequest("group_required", "a private debate belongs to a group: choose one")
	}
	settings := debateSettings(db.Debate{})
	if req.Body.Participants != nil {
		settings.Participants = *req.Body.Participants
	}
	settings.Defining = req.Body.Defining != nil && *req.Body.Defining
	if err := checkParticipants(settings); err != nil {
		return nil, err
	}
	var d db.Debate
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		var err error
		d, err = newDebate(ctx, q, db.CreateDebateParams{
			ID: uuid.New(), Title: strings.TrimSpace(req.Body.Title), Question: strings.TrimSpace(req.Body.Question),
			Kind: db.QuestionKind(req.Body.Kind), Language: lang, Visibility: visibility, CreatedBy: u.ID, GroupID: group,
			Themes: themeCodes(req.Body.Themes),
		}, settings)
		if err != nil || req.Body.Answers == nil {
			return err
		}
		for _, text := range *req.Body.Answers {
			st, err := claimOf(ctx, q, d, u.ID, nil, &text, answerKind(d))
			if err != nil {
				return err
			}
			if _, err := addAnswer(ctx, q, d.ID, st.ID, u.ID); err != nil { // said twice, it counts once
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return api.CreateDebate201JSONResponse(s.debateView(ctx, d)), nil
}

func newDebate(ctx context.Context, q *db.Queries, p db.CreateDebateParams, settings api.DebateSettings) (db.Debate, error) {
	d, err := q.CreateDebate(ctx, p)
	if err != nil {
		return d, err
	}
	if err := events.Append(ctx, q, service, events.Event{Type: events.DebateCreated, AggregateType: "debate",
		AggregateID: d.ID, Actor: pg.UUID(d.CreatedBy), Payload: map[string]any{"kind": d.Kind, "visibility": d.Visibility, "group_id": d.GroupID}}); err != nil {
		return d, err
	}
	if settings.Participants == api.BOTH && !settings.Defining {
		return d, nil
	}
	raw, err := json.Marshal(settings)
	if err != nil {
		return d, err
	}
	return q.SetDebateSettings(ctx, db.SetDebateSettingsParams{ID: d.ID, Settings: raw})
}

func (s *Server) GetDebate(ctx context.Context, req api.GetDebateRequestObject) (api.GetDebateResponseObject, error) {
	d, err := s.readableDebate(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	return api.GetDebate200JSONResponse(s.debateView(ctx, d)), nil
}

func (s *Server) CreateContribution(ctx context.Context, req api.CreateContributionRequestObject) (api.CreateContributionResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	if d, err := s.readableDebate(ctx, req.DebateId); err != nil {
		return nil, err
	} else if debateSettings(d).Defining {
		return nil, errDefineFirst()
	}
	if err := validText(req.Body.Text); err != nil {
		return nil, err
	}
	consent := req.Body.ExtractionConsent != nil && *req.Body.ExtractionConsent
	var c db.Contribution
	var jobID *uuid.UUID
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		p := db.CreateContributionParams{
			ID: uuid.New(), DebateID: req.DebateId, AuthorID: u.ID, Text: req.Body.Text, Language: req.Body.Language,
			Visibility: "PUBLIC", ExtractionConsent: consent,
		}
		var to uuid.NullUUID // whom it answers
		if r := req.Body.ReplyTo; r != nil {
			var err error
			if p.ReplyToID, p.ReplyToStatementID, to, err = replyTarget(ctx, q, req.DebateId, r.ContributionId, r.StatementId); err != nil {
				return err
			}
		}
		var err error
		if c, err = publishPost(ctx, q, p, to); err != nil {
			return err
		}
		jobID, err = s.readPost(ctx, q, c, consent)
		return err
	})
	if err != nil {
		return nil, err
	}
	return api.CreateContribution202JSONResponse(accepted(c, jobID)), nil
}

// publishPost adds a post to its debate, and tells whom it answers. Must run in a tx.
func publishPost(ctx context.Context, q *db.Queries, p db.CreateContributionParams, to uuid.NullUUID) (db.Contribution, error) {
	c, err := q.CreateContribution(ctx, p)
	if err != nil {
		return c, err
	}
	if err := notify.Send(ctx, q, notify.Notification{To: to, Type: notify.Reply, DebateID: c.DebateID,
		SubjectType: "contribution", SubjectID: c.ID, Actor: pg.UUID(c.AuthorID)}); err != nil {
		return c, err
	}
	return c, events.Append(ctx, q, service, events.Event{Type: events.ContributionCreated, AggregateType: "contribution",
		AggregateID: c.ID, Actor: pg.UUID(c.AuthorID), Payload: map[string]any{"debate_id": c.DebateID, "extraction_consent": c.ExtractionConsent,
			"reply_to": pg.UUIDOrNil(c.ReplyToID), "reply_to_statement": pg.UUIDOrNil(c.ReplyToStatementID)}})
}

// replyTarget checks what a post answers and gives the post, the claim and whom to tell. A
// claim alone stands for the first post that states it, if any.
func replyTarget(ctx context.Context, q *db.Queries, debate uuid.UUID, post, claim *uuid.UUID) (toPost, toClaim, author uuid.NullUUID, err error) {
	if post == nil && claim == nil {
		return toPost, toClaim, author, errBadRequest("reply_to_nothing", "give the post or the claim it answers")
	}
	if claim != nil {
		st, err := claimIn(ctx, q, debate, *claim)
		if err == nil {
			err = notHidden(ctx, q, "statement", st.ID)
		}
		if err != nil {
			return toPost, toClaim, author, err
		}
		toClaim, author = pg.UUID(st.ID), st.CreatedBy
	}
	var c db.Contribution
	if post != nil {
		c, err = q.GetContribution(ctx, *post)
		if errors.Is(err, pgx.ErrNoRows) || err == nil && c.DebateID != debate {
			err = errUnprocessable("not_in_debate", "this post does not belong to the debate")
		}
		if err == nil {
			err = answerable(ctx, q, c)
		}
	} else {
		c, err = q.FirstContributionStating(ctx, db.FirstContributionStatingParams{StatementID: *claim, DebateID: debate})
		if errors.Is(err, pgx.ErrNoRows) { // it was added by hand
			return toPost, toClaim, author, nil
		}
	}
	return pg.UUID(c.ID), toClaim, pg.UUID(c.AuthorID), err
}

// answerable refuses a post that is no longer there to be answered.
func answerable(ctx context.Context, q *db.Queries, c db.Contribution) error {
	if c.RedactedAt.Valid || c.WithdrawnAt.Valid {
		return errUnprocessable("not_answerable", "this can no longer be answered")
	}
	return notHidden(ctx, q, "contribution", c.ID)
}

func notHidden(ctx context.Context, q *db.Queries, typ string, id uuid.UUID) error {
	hidden, err := q.ListHidden(ctx, db.ListHiddenParams{TargetType: typ, Ids: []uuid.UUID{id}})
	if err == nil && len(hidden) > 0 {
		err = errUnprocessable("not_answerable", "this can no longer be answered")
	}
	return err
}

// repliedTo tells what the replies among some posts answer.
func (s *Server) repliedTo(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]*api.RepliedTo, error) {
	out := map[uuid.UUID]*api.RepliedTo{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.Store.Q.ListRepliedTo(ctx, ids)
	if err != nil {
		return nil, err
	}
	var posts, claims []uuid.UUID
	for _, r := range rows {
		posts, claims = append(posts, r.ReplyToID.UUID), append(claims, r.StatementID.UUID)
	}
	hiddenPosts, hiddenClaims := s.hiddenSet(ctx, s.Store.Q, "contribution", posts), s.hiddenSet(ctx, s.Store.Q, "statement", claims)
	for _, r := range rows {
		to := &api.RepliedTo{ContributionId: pg.UUIDOrNil(r.ReplyToID)}
		if r.ReplyToID.Valid {
			text := truncate(postText(ctx, r.Text.String, hiddenPosts[r.ReplyToID.UUID], r.WithdrawnAt, r.RedactedAt), 200)
			to.AuthorHandle, to.Text = &r.AuthorHandle.String, &text
		}
		if r.StatementID.Valid {
			to.Claim = &api.ClaimRef{Id: r.StatementID.UUID, Text: r.StatementText.String}
			if hiddenClaims[r.StatementID.UUID] {
				to.Claim.Text = hiddenText(ctx)
			}
		}
		out[r.ID] = to
	}
	return out, nil
}

func (s *Server) GetContribution(ctx context.Context, req api.GetContributionRequestObject) (api.GetContributionResponseObject, error) {
	c, err := s.Store.Q.GetContribution(ctx, req.ContributionId)
	if err != nil {
		return nil, err
	}
	if _, err := s.readableDebate(ctx, c.DebateID); err != nil {
		return nil, err
	}
	author, err := s.Store.Q.GetUser(ctx, c.AuthorID)
	if err != nil {
		return nil, err
	}
	replies, err := s.repliedTo(ctx, []uuid.UUID{c.ID})
	if err != nil {
		return nil, err
	}
	sides, err := s.shownSides(ctx, c.DebateID, []uuid.UUID{c.AuthorID})
	if err != nil {
		return nil, err
	}
	c.Text = s.maskContribution(ctx, c)
	out := toContribution(c, author.Handle)
	out.ReplyTo = replies[c.ID]
	sides.on(&out, c.CreatedAt)
	return api.GetContribution200JSONResponse(out), nil
}

func (s *Server) GetDebateFeed(ctx context.Context, req api.GetDebateFeedRequestObject) (api.GetDebateFeedResponseObject, error) {
	if _, err := s.readableDebate(ctx, req.DebateId); err != nil {
		return nil, err
	}
	before, err := decodeCursor(req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	limit := limitOr(req.Params.Limit, 30)
	rows, err := s.Store.Q.ListContributionsByDebate(ctx, db.ListContributionsByDebateParams{DebateID: req.DebateId, Limit: limit, Before: before})
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ID)
	}
	counts := map[uuid.UUID]int{}
	signals := map[uuid.UUID][]string{}
	if len(ids) > 0 {
		cs, err := s.Store.Q.CountOccurrencesByContribution(ctx, ids)
		if err != nil {
			return nil, err
		}
		for _, c := range cs {
			counts[c.ContributionID] = int(c.N)
		}
		sig, err := s.Store.Q.ContributionSignals(ctx, ids)
		if err != nil {
			return nil, err
		}
		for _, x := range sig {
			var l []string
			if x.Sourced {
				l = append(l, "SOURCED")
			}
			if x.AnswersCq {
				l = append(l, "ANSWERS_CRITICAL_QUESTION")
			}
			if x.Objection {
				l = append(l, "STRUCTURED_OBJECTION")
			}
			if x.Clarification {
				l = append(l, "CLARIFICATION")
			}
			signals[x.ID] = l
		}
	}
	answers := map[uuid.UUID][]api.FeedAnswer{}
	if len(ids) > 0 {
		as, err := s.Store.Q.ContributionAnswers(ctx, ids)
		if err != nil {
			return nil, err
		}
		lang := i18n.FromContext(ctx)
		for _, a := range as {
			answers[a.ContributionID] = append(answers[a.ContributionID], api.FeedAnswer{QuestionId: a.QuestionID,
				Prompt: domain.CQPrompt(a.CatalogID.String, lang, a.Prompt), ConclusionId: a.ConclusionID,
				Conclusion: s.maskStatement(ctx, a.ConclusionID, a.ConclusionText)})
		}
	}
	replies, err := s.repliedTo(ctx, ids)
	if err != nil {
		return nil, err
	}
	claims, waiting := map[uuid.UUID][]api.ClaimRef{}, map[uuid.UUID]int{}
	if len(ids) > 0 {
		cs, err := s.Store.Q.ListContributionClaims(ctx, ids)
		if err != nil {
			return nil, err
		}
		for _, c := range cs {
			claims[c.ContributionID] = append(claims[c.ContributionID], api.ClaimRef{Id: c.StatementID, Text: c.Text})
		}
		ps, err := s.Store.Q.CountPendingClaims(ctx, ids)
		if err != nil {
			return nil, err
		}
		for _, p := range ps {
			waiting[p.ContributionID] = int(p.N)
		}
	}
	mode := api.CHRONOLOGICAL
	if req.Params.Mode != nil {
		mode = *req.Params.Mode
	}
	feed := api.Feed{Mode: string(mode), Items: make([]api.FeedItem, 0, len(rows))}
	cids, authors := make([]uuid.UUID, len(rows)), make([]uuid.UUID, len(rows))
	for i, r := range rows {
		cids[i], authors[i] = r.ID, r.AuthorID
	}
	sides, err := s.shownSides(ctx, req.DebateId, authors)
	if err != nil {
		return nil, err
	}
	hiddenPosts := s.hiddenSet(ctx, s.Store.Q, "contribution", cids)
	for _, r := range rows {
		c := db.Contribution{ID: r.ID, DebateID: r.DebateID, AuthorID: r.AuthorID, Language: r.Language,
			Text:       postText(ctx, r.Text, hiddenPosts[r.ID], r.WithdrawnAt, r.RedactedAt),
			Visibility: r.Visibility, ExtractionConsent: r.ExtractionConsent, ExtractionJobID: r.ExtractionJobID,
			CreatedAt: r.CreatedAt, EditedAt: r.EditedAt, WithdrawnAt: r.WithdrawnAt, RedactedAt: r.RedactedAt}
		item := api.FeedItem{Contribution: toContribution(c, r.AuthorHandle), Signals: []string{}}
		item.Contribution.ReplyTo = replies[r.ID]
		sides.on(&item.Contribution, r.CreatedAt)
		if r.WithdrawnAt.Valid { // with what it brought
			feed.Items = append(feed.Items, item)
			continue
		}
		item.OccurrenceCount = counts[r.ID]
		if sg := signals[r.ID]; sg != nil {
			item.Signals = sg
		}
		if a := answers[r.ID]; len(a) > 0 && !hiddenPosts[r.ID] {
			item.Answers = &a
		}
		if cs := claims[r.ID]; len(cs) > 0 && !hiddenPosts[r.ID] {
			item.Claims = &cs
		}
		if n := waiting[r.ID]; n > 0 && viewerID(ctx) == pg.UUID(r.AuthorID) {
			item.Pending = &n
		}
		feed.Items = append(feed.Items, item)
	}
	if len(rows) == int(limit) {
		cur := encodeCursor(rows[len(rows)-1].CreatedAt.Time)
		feed.NextCursor = &cur
	}
	if mode == api.OPENQUESTIONS {
		cqs, err := s.Store.Q.ListDebateCriticalQuestions(ctx, req.DebateId)
		if err != nil {
			return nil, err
		}
		open := []api.CriticalQuestion{}
		for _, q := range cqs {
			if q.Status == db.QcStatusOPEN {
				open = append(open, toCQ(i18n.FromContext(ctx), q))
			}
		}
		feed.OpenQuestions = &open
	}
	return api.GetDebateFeed200JSONResponse(feed), nil
}

// maxGraphRows bounds how many claims, arguments and objections of a debate are read for its graph.
const maxGraphRows = 20_000

func (s *Server) GetDebateGraph(ctx context.Context, req api.GetDebateGraphRequestObject) (api.GetDebateGraphResponseObject, error) {
	if _, err := s.readableDebate(ctx, req.DebateId); err != nil {
		return nil, err
	}
	maxNodes := 500
	if req.Params.MaxNodes != nil {
		maxNodes = *req.Params.MaxNodes
	}
	q := s.Store.Q
	wordings, err := q.ListQuestionWordings(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	asked := map[uuid.UUID]*int{} // under which former wording of the question each claim was written
	if n := len(wordings); n > 1 {
		added, err := q.ListWhenAdded(ctx, req.DebateId)
		if err != nil {
			return nil, err
		}
		for _, a := range added {
			at := 0
			for at < n-1 && !a.AddedAt.Time.Before(wordings[at+1].Since.Time) {
				at++
			}
			if at < n-1 {
				asked[a.StatementID] = ptrInt(int(wordings[at].Number))
			}
		}
	}
	unanswered := req.Params.UnansweredQuestions == nil || *req.Params.UnansweredQuestions
	stmts, err := q.ListDebateStatements(ctx, db.ListDebateStatementsParams{DebateID: req.DebateId, Limit: maxGraphRows})
	if err != nil {
		return nil, err
	}
	infs, err := q.ListDebateInferences(ctx, db.ListDebateInferencesParams{DebateID: req.DebateId, Limit: maxGraphRows})
	if err != nil {
		return nil, err
	}
	prems, err := q.ListDebatePremises(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	confs, err := q.ListDebateConflicts(ctx, db.ListDebateConflictsParams{DebateID: req.DebateId, Limit: maxGraphRows})
	if err != nil {
		return nil, err
	}
	answers, err := q.ListDebateAnswers(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	cqs, err := q.ListDebateCriticalQuestions(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	rels, err := q.ListDebateRepeats(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	srcs, err := q.ListDebateSources(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	types, err := s.typesOf(ctx, s.Store.Q, req.DebateId)
	if err != nil {
		return nil, err
	}
	reviews, err := s.reviewsOf(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	rows, err := q.ListClaimAuthors(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	authors := map[uuid.UUID]uuid.NullUUID{} // by first version
	for _, r := range rows {
		authors[r.CanonicalID] = r.CreatedBy
	}

	// Resolve old version ids so edges attach to the visible (current) statements.
	var refs []uuid.UUID
	for _, i := range infs {
		refs = append(refs, i.ConclusionID)
	}
	for _, p := range prems {
		refs = append(refs, p.StatementID)
	}
	for _, c := range confs {
		if c.SourceStatementID.Valid {
			refs = append(refs, c.SourceStatementID.UUID)
		}
		if c.TargetStatementID.Valid {
			refs = append(refs, c.TargetStatementID.UUID)
		}
	}
	for _, c := range cqs {
		if c.AnswerStatementID.Valid {
			refs = append(refs, c.AnswerStatementID.UUID)
		}
	}
	for _, r := range rels {
		refs = append(refs, r.FromID, r.ToID)
	}
	current := map[uuid.UUID]uuid.UUID{}
	if len(refs) > 0 {
		rows, err := q.ResolveCurrentVersions(ctx, refs)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			current[r.VersionID] = r.CurrentID
		}
	}
	cur := func(id uuid.UUID) string {
		if c, ok := current[id]; ok {
			return c.String()
		}
		return id.String()
	}
	var olds []uuid.UUID
	for id, c := range current {
		if id != c {
			olds = append(olds, id)
		}
	}
	old, err := q.ListStatementWords(ctx, olds)
	if err != nil {
		return nil, err
	}
	before := map[uuid.UUID]string{}
	hiddenOld := s.hiddenSet(ctx, s.Store.Q, "statement", olds)
	for _, st := range old {
		if !hiddenOld[st.ID] {
			before[st.ID] = st.Text
		}
	}

	g := api.Graph{Nodes: []api.GraphNode{}, Edges: []api.GraphEdge{}, Withdrawn: []api.WithdrawnItem{},
		Truncated: max(len(stmts), len(infs), len(confs)) == maxGraphRows}
	have := map[string]bool{}
	addNode := func(n api.GraphNode) {
		have[n.Id] = true
		g.Nodes = append(g.Nodes, n)
	}
	addEdge := func(e api.GraphEdge) {
		if have[e.Source] && have[e.Target] {
			g.Edges = append(g.Edges, e)
		}
	}
	str := func(s string) *string { return &s }
	sids, roots := make([]uuid.UUID, len(stmts)), make([]uuid.UUID, len(stmts))
	for i, st := range stmts {
		sids[i], roots[i] = st.ID, st.CanonicalID.UUID
	}
	written, err := llmClaims(ctx, q, roots)
	if err != nil {
		return nil, err
	}
	hiddenStmts := s.hiddenSet(ctx, s.Store.Q, "statement", sids)
	// What was withdrawn is told apart: a claim takes with it the links it has a part in.
	gone := map[string]bool{}
	claims := map[string]api.ClaimRef{} // and arguments, by what they conclude
	// former is what a claim said when something was written about it, if it is not what it says now.
	former := func(id uuid.UUID) *string {
		now, ok := claims[cur(id)]
		if was := before[id]; ok && was != "" && !hiddenStmts[now.Id] && !words.Same(was, now.Text) {
			return &was
		}
		return nil
	}
	for _, st := range stmts {
		if hiddenStmts[st.ID] {
			st.Text = hiddenText(ctx)
		}
		id := st.ID.String()
		claims[id] = api.ClaimRef{Id: st.ID, Text: st.Text}
		if st.Status == db.EditorialStatusRETRACTED {
			gone[id] = true
			g.Withdrawn = append(g.Withdrawn, api.WithdrawnItem{Id: st.ID, Kind: api.WithdrawnItemKindCLAIM, Claims: []api.ClaimRef{claims[id]},
				WithdrawnBy: pg.UUIDOrNil(st.CreatedBy), WithdrawnAt: ts(st.CreatedAt)})
			continue
		}
		addNode(api.GraphNode{Id: id, Type: api.GraphNodeTypeSTATEMENT, Label: st.Text, Kind: str(string(st.Kind)), Status: str(string(st.Status)),
			CreatedBy: pg.UUIDOrNil(authors[st.CanonicalID.UUID]), CanonicalId: pg.UUIDOrNil(st.CanonicalID), Llm: written[st.CanonicalID.UUID], Question: asked[st.ID]})
	}
	premisesOf := map[uuid.UUID][]string{}
	for _, p := range prems {
		premisesOf[p.InferenceID] = append(premisesOf[p.InferenceID], cur(p.StatementID))
	}
	open := map[uuid.UUID]int{}
	for _, c := range cqs {
		if c.Status == db.QcStatusOPEN {
			open[c.InferenceID.UUID]++
		}
	}
	for _, i := range infs {
		id, to := i.ID.String(), cur(i.ConclusionID)
		about := claims[to]
		claims[id] = about
		if gone[to] || slices.ContainsFunc(premisesOf[i.ID], func(p string) bool { return gone[p] }) {
			gone[id] = true
			continue
		}
		if i.WithdrawnAt.Valid {
			gone[id] = true
			w := api.WithdrawnItem{Id: i.ID, Kind: api.WithdrawnItemKindARGUMENT, WithdrawnBy: pg.UUIDOrNil(i.CreatedBy), WithdrawnAt: ts(i.WithdrawnAt), About: &about}
			for _, p := range premisesOf[i.ID] {
				w.Claims = append(w.Claims, claims[p])
			}
			g.Withdrawn = append(g.Withdrawn, w)
			continue
		}
		addNode(api.GraphNode{Id: id, Type: api.GraphNodeTypeINFERENCE, Label: i.Scheme, Status: str(string(i.ReviewStatus)),
			CreatedBy: pg.UUIDOrNil(i.CreatedBy), Reviews: reviews[i.ID], OpenQuestions: ptrInt(open[i.ID])})
		g.TotalArguments++
		addEdge(api.GraphEdge{Id: "c:" + id, Source: id, Target: to, Type: api.GraphEdgeTypeHASCONCLUSION, Former: former(i.ConclusionID)})
	}
	for _, p := range prems {
		addEdge(api.GraphEdge{Id: "p:" + p.InferenceID.String() + ":" + p.StatementID.String(), Source: cur(p.StatementID), Target: p.InferenceID.String(), Type: api.GraphEdgeTypeHASPREMISE,
			Scheme: pg.StrPtr(p.Scheme), Assumed: onlyTrue(p.PremiseRole == snapshot.RoleAssumption)})
	}
	for _, c := range cqs {
		if !unanswered && !c.AnswerStatementID.Valid {
			continue
		}
		addNode(api.GraphNode{Id: c.ID.String(), Type: api.GraphNodeTypeCRITICALQUESTION, Label: cqPrompt(i18n.FromContext(ctx), c), Status: str(string(c.Status))})
		if c.InferenceID.Valid {
			addEdge(api.GraphEdge{Id: "q:" + c.ID.String(), Source: c.InferenceID.UUID.String(), Target: c.ID.String(), Type: api.GraphEdgeTypeHASQC})
		}
		if c.AnswerStatementID.Valid {
			addEdge(api.GraphEdge{Id: "a:" + c.ID.String(), Source: cur(c.AnswerStatementID.UUID), Target: c.ID.String(), Type: api.GraphEdgeTypeANSWERS})
		}
	}
	for _, sr := range srcs {
		id := "src:" + sr.ID.String()
		if !have[id] {
			addNode(api.GraphNode{Id: id, Type: api.GraphNodeTypeSOURCE, Label: sr.Title})
		}
		addEdge(api.GraphEdge{Id: "cite:" + sr.StatementID.String() + ":" + sr.ID.String() + ":" + sr.Role, Source: cur(sr.StatementID), Target: id, Type: api.GraphEdgeTypeCITES, Status: str(sr.Role)})
	}
	for _, c := range confs {
		from := ""
		if c.SourceInferenceID.Valid {
			from = c.SourceInferenceID.UUID.String()
		} else if c.SourceStatementID.Valid {
			from = cur(c.SourceStatementID.UUID)
		}
		to := ""
		if c.TargetInferenceID.Valid {
			to = c.TargetInferenceID.UUID.String()
		} else if c.TargetStatementID.Valid {
			to = cur(c.TargetStatementID.UUID)
		}
		if c.WithdrawnAt.Valid {
			if about := claims[to]; !gone[from] && !gone[to] {
				g.Withdrawn = append(g.Withdrawn, api.WithdrawnItem{Id: c.ID, Kind: api.WithdrawnItemKindOBJECTION, Claims: []api.ClaimRef{claims[from]}, About: &about,
					WithdrawnBy: pg.UUIDOrNil(c.CreatedBy), WithdrawnAt: ts(c.WithdrawnAt)})
			}
			continue
		}
		e := api.GraphEdge{Id: "x:" + c.ID.String(), Source: from, Target: to, Type: api.GraphEdgeType(c.Kind), Status: str(string(c.ReviewStatus)),
			CreatedBy: pg.UUIDOrNil(c.CreatedBy), Reviews: reviews[c.ID]}
		if c.TargetStatementID.Valid {
			e.Former = former(c.TargetStatementID.UUID)
		}
		if c.ReviewStatus != db.ReviewStatusRETRACTED { // by moderation, maybe for these words
			e.Rationale = pg.StrPtr(c.Rationale)
			if said := types[c.ID.String()]; len(said) > 0 {
				e.Types, e.ObjectionType = (*[]api.ObjectionTypeSaid)(&said), said.now()
			}
		}
		addEdge(e)
	}
	for _, r := range rels {
		if r.ReviewStatus != db.ReviewStatusPROPOSED && r.ReviewStatus != db.ReviewStatusVALIDATED {
			continue
		}
		e := api.GraphEdge{Id: "r:" + r.ID.String(), Source: cur(r.FromID), Target: cur(r.ToID), Type: api.GraphEdgeTypeDUPLICATEOF, Status: str(string(r.ReviewStatus)),
			CreatedBy: pg.UUIDOrNil(r.CreatedBy)}
		if r.ReviewStatus == db.ReviewStatusVALIDATED {
			e.Reviews = &[]api.Review{{ReviewerId: r.DecidedBy.UUID, Reviewer: r.DecidedByHandle.String, Decision: api.ReviewStatusVALIDATED,
				CreatedAt: ts(r.DecidedAt), Outdated: r.Outdated}}
		}
		addEdge(e)
	}
	if len(g.Nodes) > maxNodes {
		var starts []string
		for _, a := range answers {
			starts = append(starts, a.CurrentID.String())
		}
		keepClosest(&g, starts, maxNodes)
	}
	return api.GetDebateGraph200JSONResponse(g), nil
}

// reviewsOf lists the decisions on each argument and objection of a debate, oldest first.
func (s *Server) reviewsOf(ctx context.Context, debate uuid.UUID) (map[uuid.UUID]*[]api.Review, error) {
	rows, err := s.Store.Q.ListDebateReviews(ctx, debate)
	if err != nil {
		return nil, err
	}
	out := map[uuid.UUID]*[]api.Review{}
	for _, r := range rows {
		id := r.InferenceID.UUID
		if r.ConflictID.Valid {
			id = r.ConflictID.UUID
		}
		if out[id] == nil {
			out[id] = &[]api.Review{}
		}
		*out[id] = append(*out[id], api.Review{ReviewerId: r.ReviewerID, Reviewer: r.ReviewerHandle, Decision: api.ReviewStatus(r.Decision),
			Reason: pg.StrPtr(r.Reason), CreatedAt: ts(r.CreatedAt), Reply: pg.StrPtr(r.Reply), Outdated: r.OutdatedAt.Valid})
	}
	return out, nil
}

// GetDebateSummary builds the plain-language state of the debate (§11.5) from the
// current snapshot and a grounded evaluation computed on the fly (polynomial).
func (s *Server) GetDebateSummary(ctx context.Context, req api.GetDebateSummaryRequestObject) (api.GetDebateSummaryResponseObject, error) {
	d, err := s.readableDebate(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	snap, err := store.LoadSnapshot(ctx, s.Store.Q, d.ID)
	if err != nil {
		return nil, err
	}
	s.maskSnapshot(ctx, s.Store.Q, snap)
	g, err := argumentation.Evaluate(ctx, snap, argumentation.SemGrounded, argumentation.Profile{}, argumentation.DefaultBudget())
	if err != nil {
		return nil, err
	}
	authors := map[string]string{}
	rows, err := s.Store.Q.ListDebateAuthorship(ctx, d.ID)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		authors[r.ID.String()] = r.Handle
	}
	lang := i18n.FromContext(ctx)
	prompts := map[string]string{}
	cqs, err := s.Store.Q.ListDebateCriticalQuestions(ctx, d.ID)
	if err != nil {
		return nil, err
	}
	for _, q := range cqs {
		prompts[q.ID.String()] = cqPrompt(lang, q)
	}
	sum := summary.Build(summary.Input{Question: d.Question, Snapshot: snap, Grounded: g, Authors: authors, CQPrompts: prompts, Lang: lang})
	// The summary package owns the shape; the generated type mirrors it exactly.
	b, err := json.Marshal(sum)
	if err != nil {
		return nil, err
	}
	var out api.DebateSummary
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, err
	}
	return api.GetDebateSummary200JSONResponse(out), nil
}

// GetCrucialQuestions ranks open critical questions by what would change if they were
// answered against their argument (§11.2), on the current snapshot.
func (s *Server) GetCrucialQuestions(ctx context.Context, req api.GetCrucialQuestionsRequestObject) (api.GetCrucialQuestionsResponseObject, error) {
	d, err := s.readableDebate(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	snap, err := store.LoadSnapshot(ctx, s.Store.Q, d.ID)
	if err != nil {
		return nil, err
	}
	ranked, err := argumentation.CrucialQuestions(ctx, snap)
	if err != nil {
		return nil, err
	}
	cqs, err := s.Store.Q.ListDebateCriticalQuestions(ctx, d.ID)
	if err != nil {
		return nil, err
	}
	lang := i18n.FromContext(ctx)
	prompts := map[string]string{}
	for _, q := range cqs {
		prompts[q.ID.String()] = cqPrompt(lang, q)
	}
	ids := func(ss []string) []uuid.UUID {
		out := make([]uuid.UUID, 0, len(ss))
		for _, x := range ss {
			if id, err := uuid.Parse(x); err == nil {
				out = append(out, id)
			}
		}
		return out
	}
	out := make([]api.CrucialQuestion, 0, len(ranked))
	for _, c := range ranked {
		q, err1 := uuid.Parse(c.QuestionID)
		inf, err2 := uuid.Parse(c.InferenceID)
		concl, err3 := uuid.Parse(c.ConclusionID)
		if err1 != nil || err2 != nil || err3 != nil {
			continue
		}
		out = append(out, api.CrucialQuestion{QuestionId: q, Prompt: prompts[c.QuestionID], InferenceId: inf, ConclusionId: concl,
			WouldChange: ids(c.WouldChange), AffectsMainClaim: c.AffectsMainClaim, Dependents: c.Dependents})
	}
	return api.GetCrucialQuestions200JSONResponse(out), nil
}
