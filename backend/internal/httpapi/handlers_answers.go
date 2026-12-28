package httpapi

import (
	"context"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"elenchi/analysis"
	"elenchi/analysis/match"
	"elenchi/analysis/question"
	api "elenchi/internal/apigen"
	"elenchi/internal/argumentation"
	"elenchi/internal/db"
	"elenchi/internal/events"
	"elenchi/internal/extraction"
	"elenchi/internal/pg"
	"elenchi/internal/snapshot"
	"elenchi/internal/store"
	"elenchi/internal/vocabulary"
)

// A debate starts from its question: it may list the possible answers, which are statements
// like any other, and every claim is read by what it does to them (argumentation.ReadAnswers).

const (
	maxAnswers     = 12 // per debate
	maxAnswerRunes = 500
	maxSuggested   = 5
)

// answersNamed reads the answers a question names.
func answersNamed(text, language string) ([]string, error) {
	var found []string
	if vocabulary.Supports(language) {
		a, err := frenchAnalyzer()
		if err != nil {
			return nil, err
		}
		found = a.Answers(text)
	} else if strings.HasPrefix(strings.ToLower(language), "en") {
		found = question.English(text)
	}
	found = slices.DeleteFunc(found, func(a string) bool { n := utf8.RuneCountInString(a); return n < 3 || n > maxAnswerRunes })
	return append([]string{}, found[:min(len(found), maxAnswers)]...), nil
}

// ReadAnswers proposes the answers of a question being written.
func (s *Server) ReadAnswers(_ context.Context, req api.ReadAnswersRequestObject) (api.ReadAnswersResponseObject, error) {
	language := "fr"
	if req.Body.Language != nil {
		language = *req.Body.Language
	}
	found, err := answersNamed(req.Body.Question, language)
	if err != nil {
		return nil, err
	}
	return api.ReadAnswers200JSONResponse{Answers: found}, nil
}

// ListDebateAnswers reads the debate from its question: what is said of each possible answer,
// then the claims linked to none.
func (s *Server) ListDebateAnswers(ctx context.Context, req api.ListDebateAnswersRequestObject) (api.ListDebateAnswersResponseObject, error) {
	d, err := s.readableDebate(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	snap, err := store.LoadSnapshot(ctx, s.Store.Q, d.ID)
	if err != nil {
		return nil, err
	}
	s.maskSnapshot(ctx, s.Store.Q, snap)
	written, err := s.Store.Q.ListDebateAuthorship(ctx, d.ID)
	if err != nil {
		return nil, err
	}
	author := authorsOf(written)
	oldestFirst(snap, written)
	statements := snap.StatementByID()

	answers, unlinked := argumentation.ReadAnswers(snap)
	removable, err := s.removableAnswers(ctx, d, snap)
	if err != nil {
		return nil, err
	}
	out := api.DebateAnswers{Answers: []api.DebateAnswer{}, Unlinked: []api.UnlinkedClaim{}, Suggested: []api.SuggestedAnswer{}}
	for _, a := range answers {
		out.Answers = append(out.Answers, api.DebateAnswer{StatementId: uuid.MustParse(a.ID), Text: statements[a.ID].Text,
			Kind: api.StatementKind(statements[a.ID].Kind), Author: author[a.ID], Standing: api.AnswerStanding(a.Standing),
			Reasons: moveViews(a.Reasons, statements, author), Objections: moveViews(a.Objections, statements, author), Removable: removable[a.ID]})
	}
	for _, u := range unlinked {
		if statements[u.ID].Text == hiddenText(ctx) { // nothing to read in it
			continue
		}
		out.Unlinked = append(out.Unlinked, api.UnlinkedClaim{StatementId: uuid.MustParse(u.ID), Text: statements[u.ID].Text,
			Kind: api.StatementKind(statements[u.ID].Kind), Author: author[u.ID], With: u.With})
	}
	if len(answers) == 0 {
		if out.Suggested, err = suggestAnswers(ctx, s.Store.Q, d, snap, unlinked); err != nil {
			return nil, err
		}
	}
	return api.ListDebateAnswers200JSONResponse(out), nil
}

// GetSupport tells what each answer rests on, supposing some claims refuted.
func (s *Server) GetSupport(ctx context.Context, req api.GetSupportRequestObject) (api.GetSupportResponseObject, error) {
	d, err := s.readableDebate(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	snap, err := store.LoadSnapshot(ctx, s.Store.Q, d.ID)
	if err != nil {
		return nil, err
	}
	s.maskSnapshot(ctx, s.Store.Q, snap)
	written, err := s.Store.Q.ListDebateAuthorship(ctx, d.ID)
	if err != nil {
		return nil, err
	}
	oldestFirst(snap, written)

	var refuted []string
	if req.Params.Refuted != nil {
		if len(*req.Params.Refuted) > 50 {
			return nil, errBadRequest("too_many_refuted", "At most 50 claims can be supposed refuted")
		}
		for _, id := range *req.Params.Refuted {
			refuted = append(refuted, id.String())
		}
	}
	found, err := argumentation.Supports(ctx, snap, refuted)
	if err != nil {
		return nil, err
	}
	statements := snap.StatementByID()
	out := api.DebateSupport{Answers: []api.AnswerSupport{}, Checks: []api.FactCheck{}}
	checks, _, err := checksOf(ctx, s.Store.Q, d.ID, snap)
	if err != nil {
		return nil, err
	}
	for _, found := range checks {
		out.Checks = append(out.Checks, found...)
	}
	slices.SortStableFunc(out.Checks, func(a, b api.FactCheck) int { return a.CreatedAt.Compare(b.CreatedAt) })
	if out.Relations, err = answerRelations(ctx, s.Store.Q, d.ID, snap); err != nil {
		return nil, err
	}
	for _, a := range found {
		v := api.AnswerSupport{StatementId: uuid.MustParse(a.ID), Standing: api.AnswerStanding(a.Standing), Searched: a.Searched,
			Claims: []api.SupportClaim{}, Links: []api.SupportLink{}, Pivots: [][]uuid.UUID{}}
		seen := map[string]bool{}
		claim := func(id string) {
			if !seen[id] {
				seen[id] = true
				v.Claims = append(v.Claims, api.SupportClaim{Id: uuid.MustParse(id), Text: statements[id].Text, Status: api.SupportClaimStatus(a.Status[id])})
			}
		}
		claim(a.ID)
		for _, l := range a.Links {
			claim(l.From)
			v.Links = append(v.Links, api.SupportLink{Id: uuid.MustParse(l.ID), Kind: api.SupportLinkKind(l.Kind), From: uuid.MustParse(l.From), To: uuid.MustParse(l.To), Assumed: onlyTrue(l.Assumed), Limits: onlyTrue(l.Limits), ObjectionType: typeOrNil(l.Type), Admitted: onlyTrue(l.Admitted)})
		}
		for _, group := range a.Pivots {
			ids := make([]uuid.UUID, len(group))
			for i, id := range group {
				ids[i] = uuid.MustParse(id)
			}
			v.Pivots = append(v.Pivots, ids)
		}
		out.Answers = append(out.Answers, v)
	}
	for _, q := range snap.CriticalQuestions {
		if q.Status == "OPEN" {
			out.OpenQuestions++
		}
	}
	for _, inf := range snap.Inferences {
		if inf.Status == "PROPOSED" {
			out.AwaitingReview++
		}
	}
	for _, c := range snap.Conflicts {
		if c.Status == "PROPOSED" {
			out.AwaitingReview++
		}
	}
	return api.GetSupport200JSONResponse(out), nil
}

// answerRelations gives what moderators said of two possible answers, as long as both are.
func answerRelations(ctx context.Context, q *db.Queries, debate uuid.UUID, snap *snapshot.Snapshot) ([]api.AnswerRelation, error) {
	out := []api.AnswerRelation{}
	rows, err := q.ListAnswerRelations(ctx, debate)
	if err != nil || len(rows) == 0 {
		return out, err
	}
	statements, answers := snap.StatementByID(), argumentation.AnswerIDs(snap)
	for _, r := range rows {
		first, second := claimNow(pg.UUID(r.FirstID), snap), claimNow(pg.UUID(r.SecondID), snap)
		readable := func(id string) bool { return slices.Contains(answers, id) && statements[id].Text != hiddenText(ctx) }
		if first != second && readable(first) && readable(second) {
			out = append(out, api.AnswerRelation{First: uuid.MustParse(first), Second: uuid.MustParse(second), Exclusive: r.Exclusive, Reason: r.Reason, Model: r.Model})
		}
	}
	return out, nil
}

// onlyTrue leaves out what is false.
func onlyTrue(b bool) *bool {
	if !b {
		return nil
	}
	return &b
}

// authorsOf gives the handle of who wrote each thing of a debate, unless their account is deleted.
func authorsOf(written []db.ListDebateAuthorshipRow) map[string]*string {
	author := map[string]*string{}
	for _, w := range written {
		if !strings.HasPrefix(w.Handle, "deleted-") {
			author[w.ID.String()] = &w.Handle
		}
	}
	return author
}

func moveViews(ms []argumentation.Move, statements map[string]snapshot.Statement, author map[string]*string) []api.AnswerMove {
	out := []api.AnswerMove{}
	for _, m := range ms {
		v := api.AnswerMove{Id: uuid.MustParse(m.ID), Claims: []api.ClaimRef{}, Author: author[m.ID], State: api.MoveState(m.State), ObjectionType: typeOrNil(m.Type), Admitted: onlyTrue(m.Admitted)}
		for _, id := range m.Claims {
			v.Claims = append(v.Claims, *claimRef(statements, id))
		}
		out = append(out, v)
	}
	return out
}

// suggestAnswers proposes the first answers of a debate: those its question names, in the
// words of a claim that already says so, then the claims it argues for.
func suggestAnswers(ctx context.Context, q *db.Queries, d db.Debate, snap *snapshot.Snapshot, claims []argumentation.Unlinked) ([]api.SuggestedAnswer, error) {
	named, err := answersNamed(d.Question, d.Language)
	if err != nil {
		return nil, err
	}
	said, err := claimsSaying(ctx, q, d, snap, named)
	if err != nil {
		return nil, err
	}
	statements := snap.StatementByID()
	// Those that bring the most others with them first, then those that compete with them.
	argued := argumentation.MainClaims(snap)
	var theses []string
	for _, c := range claims {
		if slices.Contains(argued, c.ID) {
			theses = append(theses, c.ID)
		}
	}
	for _, id := range argued {
		if !slices.Contains(theses, id) {
			theses = append(theses, id)
		}
	}
	if d.Kind == db.QuestionKindDELIBERATION {
		theses = slices.DeleteFunc(theses, func(id string) bool { return statements[id].Kind != "NORM" })
		// As many proposals as the question names, none in its words: they are its answers.
		if len(said) == 0 && len(theses) >= len(named) {
			named = nil
		}
	}

	out, taken := []api.SuggestedAnswer{}, map[string]bool{}
	add := func(text, id string) {
		if len(out) == maxSuggested || taken[id] || id != "" && statements[id].Text == hiddenText(ctx) {
			return
		}
		a := api.SuggestedAnswer{Text: text}
		if id != "" {
			taken[id] = true
			u := uuid.MustParse(id)
			a.StatementId, a.Text = &u, statements[id].Text
		}
		out = append(out, a)
	}
	for _, text := range named {
		add(text, said[text])
	}
	for _, id := range theses {
		add("", id)
	}
	return out, nil
}

// claimsSaying finds the claims of a debate that say the same as some texts, by text.
func claimsSaying(ctx context.Context, q *db.Queries, d db.Debate, snap *snapshot.Snapshot, texts []string) (map[string]string, error) {
	out := map[string]string{}
	if len(texts) == 0 || !vocabulary.Supports(d.Language) {
		return out, nil
	}
	a, err := vocabulary.Analyzer(ctx, q, d.ID)
	if err != nil {
		return nil, err
	}
	var known []analysis.Statement
	for _, st := range snap.Statements[:min(len(snap.Statements), maxDeducible)] {
		known = append(known, analysis.Statement{ID: st.ID, Text: st.Text})
	}
	index := a.Index(known)
	for _, text := range texts {
		if links := index.Find(text); len(links) > 0 && links[0].Verdict == match.Same {
			out[text] = links[0].Statement.ID
		}
	}
	return out, nil
}

// removableAnswers tells which answers the caller may take off the list.
func (s *Server) removableAnswers(ctx context.Context, d db.Debate, snap *snapshot.Snapshot) (map[string]bool, error) {
	out := map[string]bool{}
	u, ok := currentUser(ctx)
	if !ok || len(snap.Answers) == 0 {
		return out, nil
	}
	a, err := s.accessTo(ctx, d.ID)
	if err != nil {
		return nil, err
	}
	rows, err := s.Store.Q.ListDebateAnswers(ctx, d.ID)
	if err != nil {
		return nil, err
	}
	every := d.CreatedBy == u.ID || isReviewer(u) || a.groupModerator()
	find := argumentation.Finder(snap)
	for _, r := range rows {
		id := find(r.CurrentID.String())
		out[id] = out[id] || every || r.CreatedBy == pg.UUID(u.ID) // two answers may have become one
	}
	return out, nil
}

// claimIn gives a claim of a debate in its current version, for someone who does something with it.
func claimIn(ctx context.Context, q *db.Queries, debate, id uuid.UUID) (db.Statement, error) {
	st, err := q.GetDebateStatement(ctx, db.GetDebateStatementParams{StatementID: id, DebateID: debate})
	if errors.Is(err, pgx.ErrNoRows) {
		err = errUnprocessable("not_in_debate", "this claim does not belong to the debate")
	}
	if err == nil && st.Status == db.EditorialStatusRETRACTED {
		err = errClaimWithdrawn()
	}
	return st, err
}

// claimOf gives the claim a request names: one of the debate, by its id or because it already
// says the text, or else a new one.
func claimOf(ctx context.Context, q *db.Queries, d db.Debate, actor uuid.UUID, id *uuid.UUID, text *string, kind string) (db.Statement, error) {
	if (id == nil) == (text == nil) {
		return db.Statement{}, errBadRequest("text_or_statement", "give either a text or a statement_id")
	}
	if id != nil {
		return claimIn(ctx, q, d.ID, *id)
	}
	st, err := q.FindDebateStatementByText(ctx, db.FindDebateStatementByTextParams{DebateID: d.ID, Text: *text})
	if !errors.Is(err, pgx.ErrNoRows) {
		return st, err
	}
	if kind == "" {
		kind = extraction.Classify(*text)
	}
	return createStatement(ctx, q, newStatement{DebateID: d.ID, Text: *text, Kind: kind, Language: d.Language, Actor: actor})
}

// answerKind is that of a new answer: what to do is a norm, whatever its words.
func answerKind(d db.Debate) string {
	if d.Kind == db.QuestionKindDELIBERATION {
		return "NORM"
	}
	return ""
}

// addAnswer puts a claim at the end of the possible answers, and reports whether it was not
// one already. Must run in a tx.
func addAnswer(ctx context.Context, q *db.Queries, debate, statement, actor uuid.UUID) (bool, error) {
	n, err := q.AddDebateAnswer(ctx, db.AddDebateAnswerParams{DebateID: debate, StatementID: statement, CreatedBy: pg.UUID(actor)})
	if err != nil || n == 0 {
		return false, err
	}
	rows, err := q.ListDebateAnswers(ctx, debate)
	if err != nil {
		return false, err
	}
	if len(rows) > maxAnswers {
		return false, errUnprocessable("too_many_answers", "a debate lists at most 12 possible answers")
	}
	return true, events.Append(ctx, q, service, events.Event{Type: events.DebateAnswerAdded, AggregateType: "debate",
		AggregateID: debate, Actor: pg.UUID(actor), Payload: map[string]any{"statement_id": statement}})
}

func (s *Server) AddDebateAnswer(ctx context.Context, req api.AddDebateAnswerRequestObject) (api.AddDebateAnswerResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	d, err := s.readableDebate(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	var st db.Statement
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		var err error
		if st, err = claimOf(ctx, q, d, u.ID, req.Body.StatementId, req.Body.Text, answerKind(d)); err != nil {
			return err
		}
		added, err := addAnswer(ctx, q, d.ID, st.ID, u.ID)
		if err == nil && !added {
			err = errConflict("already_answer", "this claim is already a possible answer")
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return api.AddDebateAnswer201JSONResponse{StatementId: st.ID}, nil
}

// RemoveDebateAnswer takes a claim off the possible answers; it stays in the debate.
func (s *Server) RemoveDebateAnswer(ctx context.Context, req api.RemoveDebateAnswerRequestObject) (api.RemoveDebateAnswerResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	d, err := s.readableDebate(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	snap, id, err := s.answer(ctx, s.Store.Q, d, req.StatementId)
	if err != nil {
		return nil, err
	}
	removable, err := s.removableAnswers(ctx, d, snap)
	if err != nil {
		return nil, err
	}
	if !removable[id] {
		return nil, errForbidden("not_author", "only the person who added this answer, who opened the debate or a reviewer can remove it")
	}
	find := argumentation.Finder(snap)
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		rows, err := q.ListDebateAnswers(ctx, d.ID)
		if err != nil {
			return err
		}
		for _, r := range rows {
			if find(r.CurrentID.String()) != id {
				continue
			}
			if _, err := q.RemoveDebateAnswer(ctx, db.RemoveDebateAnswerParams{DebateID: d.ID, StatementID: r.StatementID}); err != nil {
				return err
			}
		}
		return events.Append(ctx, q, service, events.Event{Type: events.DebateAnswerRemoved, AggregateType: "debate",
			AggregateID: d.ID, Actor: pg.UUID(u.ID), Payload: map[string]any{"statement_id": id}})
	})
	if err != nil {
		return nil, err
	}
	return api.RemoveDebateAnswer204Response{}, nil
}

// answer finds one of the possible answers of a debate, given any version of its claim or of
// a confirmed duplicate, with the debate it was read in.
func (s *Server) answer(ctx context.Context, q *db.Queries, d db.Debate, id uuid.UUID) (*snapshot.Snapshot, string, error) {
	st, err := q.GetDebateStatement(ctx, db.GetDebateStatementParams{StatementID: id, DebateID: d.ID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, "", errNotFound("answer")
	}
	if err != nil {
		return nil, "", err
	}
	snap, err := store.LoadSnapshot(ctx, q, d.ID)
	if err != nil {
		return nil, "", err
	}
	found := argumentation.Finder(snap)(st.ID.String())
	if !slices.Contains(argumentation.AnswerIDs(snap), found) {
		return nil, "", errNotFound("answer")
	}
	return snap, found, nil
}

// LinkClaimToAnswer publishes what a claim does to an answer, as an argument for it or an
// objection to it that others review.
func (s *Server) LinkClaimToAnswer(ctx context.Context, req api.LinkClaimToAnswerRequestObject) (api.LinkClaimToAnswerResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	d, err := s.readableDebate(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	var out api.LinkClaimToAnswer201JSONResponse
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		snap, id, err := s.answer(ctx, q, d, req.StatementId)
		if err != nil {
			return err
		}
		claim, err := claimOf(ctx, q, d, u.ID, req.Body.StatementId, req.Body.Text, "")
		if err != nil {
			return err
		}
		if out, err = linkClaim(ctx, q, d, snap, claim, id, req.Body.Side, u.ID, uuid.NullUUID{}); err != nil {
			return err
		}
		if out.InferenceId != nil {
			return acceptOwnArgument(ctx, q, u, *out.InferenceId)
		}
		if req.Body.Text != nil { // not one that somebody else wrote
			return acceptOwnClaim(ctx, q, u, claim)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// linkClaim makes a claim an argument for another, or an objection to it, in a post if one says so.
func linkClaim(ctx context.Context, q *db.Queries, d db.Debate, snap *snapshot.Snapshot, claim db.Statement, id string, side api.Side, actor uuid.UUID, post uuid.NullUUID) (api.LinkClaimToAnswer201JSONResponse, error) {
	out := api.LinkClaimToAnswer201JSONResponse{StatementId: claim.ID}
	if argumentation.Finder(snap)(claim.ID.String()) == id {
		return out, errUnprocessable("same_claim", "a claim cannot be linked to itself")
	}
	if linked(snap, claim.ID.String(), id, side) {
		return out, errConflict("already_linked", "this claim is already linked to that one")
	}
	target, to := snap.StatementByID()[id], uuid.MustParse(id)
	if side == api.AGAINST {
		c, err := createConflict(ctx, q, db.CreateConflictParams{ID: uuid.New(), DebateID: d.ID, Kind: db.ConflictKindREBUT,
			SourceStatementID: pg.UUID(claim.ID), TargetStatementID: pg.UUID(to), CreatedBy: pg.UUID(actor), ContributionID: post})
		out.ConflictId = &c.ID
		return out, err
	}
	inf, _, err := createInference(ctx, q, newInference{DebateID: d.ID, Scheme: extraction.SchemeFor(target.Kind, target.Text),
		Premises: []uuid.UUID{claim.ID}, Conclusion: to, Actor: actor, Post: post})
	out.InferenceId = &inf.ID
	return out, err
}

// linked reports whether a claim is already a reason for an answer on its own, or an
// objection to it. One that was answered since can be made again.
func linked(snap *snapshot.Snapshot, claim, answer string, side api.Side) bool {
	find := argumentation.Finder(snap)
	claim = find(claim)
	if claim == "" { // new in the debate
		return false
	}
	if side == api.AGAINST {
		return slices.ContainsFunc(snap.Conflicts, func(c snapshot.Conflict) bool {
			return kept(c.Status) && !c.Answered && find(c.SourceStatementID) == claim && find(c.TargetStatementID) == answer
		})
	}
	return slices.ContainsFunc(snap.Inferences, func(i snapshot.Inference) bool {
		from := i.Given()
		return kept(i.Status) && len(from) == 1 && find(from[0]) == claim && find(i.ConclusionID) == answer
	})
}
