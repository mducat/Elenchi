package httpapi

import (
	"context"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	api "elenchi/internal/apigen"
	"elenchi/internal/argumentation"
	"elenchi/internal/db"
	"elenchi/internal/events"
	"elenchi/internal/notify"
	"elenchi/internal/pg"
	"elenchi/internal/snapshot"
	"elenchi/internal/store"
)

// A debate sometimes turns on a word that its question, or the answer it argues about, left vague.
// Either can be made clearer as the debate goes. The former words stay, and what was written under
// them still tells which ones it was about. A model only ever proposes other words.

// mayReword tells which of the answers somebody can reword: theirs, any for a reviewer and, for whoever
// may reword the question, those that a model wrote. Nobody else rewrites what a person said.
func mayReword(ctx context.Context, q *db.Queries, snap *snapshot.Snapshot, u db.AppUser, question bool) ([]uuid.UUID, error) {
	statements, out := snap.StatementByID(), []uuid.UUID{}
	answers := argumentation.AnswerIDs(snap)
	var firsts []uuid.UUID
	for _, id := range answers {
		firsts = append(firsts, uuid.MustParse(statements[id].CanonicalID))
	}
	models, err := llmClaims(ctx, q, firsts)
	if err != nil {
		return nil, err
	}
	for i, id := range answers {
		first, err := q.GetStatement(ctx, firsts[i])
		if err != nil {
			return nil, err
		}
		if isReviewer(u) || first.CreatedBy == pg.UUID(u.ID) || question && models[firsts[i]] != nil {
			out = append(out, uuid.MustParse(id))
		}
	}
	return out, nil
}

// wordingsOf reads the wordings of a debate for the caller.
func (s *Server) wordingsOf(ctx context.Context, q *db.Queries, d db.Debate, snap *snapshot.Snapshot) (api.DebateWordings, error) {
	out := api.DebateWordings{Question: []api.QuestionWording{}, Proposals: []api.WordingProposal{}, Answers: []uuid.UUID{}}
	handle := func(h string) *string {
		if strings.HasPrefix(h, "deleted-") {
			return nil
		}
		return &h
	}
	rows, err := q.ListQuestionWordings(ctx, d.ID)
	if err != nil {
		return out, err
	}
	for _, w := range rows {
		out.Question = append(out.Question, api.QuestionWording{Number: int(w.Number), Text: w.Text, Reason: pg.StrPtr(w.Reason), Author: handle(w.Handle),
			Model: pg.StrPtr(w.Model), Since: ts(w.Since), Arguments: int(w.Arguments), Objections: int(w.Objections)})
	}
	if len(rows) == 0 {
		out.Question = append(out.Question, api.QuestionWording{Number: 1, Text: d.Question, Since: ts(d.CreatedAt),
			Arguments: len(snap.Inferences), Objections: len(snap.Conflicts)})
	}

	u, signedIn := currentUser(ctx)
	question := false
	if signedIn && !d.ConcludedAt.Valid {
		question = s.debateView(ctx, d).CanReword
		if question || !modelsOnly(d) {
			if out.Answers, err = mayReword(ctx, q, snap, u, question); err != nil {
				return out, err
			}
		}
	}
	proposals, err := q.ListWordingProposals(ctx, d.ID)
	if err != nil {
		return out, err
	}
	listed, statements := argumentation.AnswerIDs(snap), snap.StatementByID()
	for _, r := range proposals {
		p := r.WordingProposal
		v := api.WordingProposal{Id: p.ID, Text: p.Text, Reason: pg.StrPtr(p.Reason), Author: handle(r.Handle), Model: pg.StrPtr(r.Model),
			CanAdopt: question, CreatedAt: ts(p.CreatedAt)}
		now := d.Question
		if p.StatementID.Valid {
			id := currentOf(snap, p.StatementID.UUID)
			if !slices.Contains(listed, id) { // it is no longer an answer
				continue
			}
			v.Answer, now = claimRef(statements, id), statements[id].Text
			v.CanAdopt = slices.Contains(out.Answers, v.Answer.Id)
		}
		if p.Text == now { // somebody came to the same words
			continue
		}
		v.CanDismiss = v.CanAdopt || signedIn && !d.ConcludedAt.Valid && p.CreatedBy == u.ID
		out.Proposals = append(out.Proposals, v)
	}
	return out, nil
}

// currentOf finds a claim as it stands in a debate from its first version, or "".
func currentOf(snap *snapshot.Snapshot, first uuid.UUID) string {
	for _, st := range snap.Statements {
		if st.CanonicalID == first.String() {
			return argumentation.Finder(snap)(st.ID)
		}
	}
	return ""
}

// formerWords gives what the claims of a debate said before they were last reworded, by their current version.
func (s *Server) formerWords(ctx context.Context, snap *snapshot.Snapshot) (map[string]*string, error) {
	var ids []uuid.UUID
	for _, st := range snap.Statements {
		ids = append(ids, uuid.MustParse(st.ID))
	}
	rows, err := s.Store.Q.ListFormerWords(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		ids = append(ids, r.FormerID)
	}
	hidden, out := s.hiddenSet(ctx, s.Store.Q, "statement", ids), map[string]*string{}
	for _, r := range rows {
		if !hidden[r.ID] && !hidden[r.FormerID] {
			out[r.ID.String()] = &r.Text
		}
	}
	return out, nil
}

func (s *Server) readWordings(ctx context.Context, d db.Debate) (api.DebateWordings, error) {
	snap, err := store.LoadSnapshot(ctx, s.Store.Q, d.ID)
	if err != nil {
		return api.DebateWordings{}, err
	}
	s.maskSnapshot(ctx, s.Store.Q, snap)
	return s.wordingsOf(ctx, s.Store.Q, d, snap)
}

func (s *Server) ListWordings(ctx context.Context, req api.ListWordingsRequestObject) (api.ListWordingsResponseObject, error) {
	d, err := s.readableDebate(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	out, err := s.readWordings(ctx, d)
	return api.ListWordings200JSONResponse(out), err
}

// worded checks new words, and what they are for: an answer of the debate, or its question.
func worded(d db.Debate, snap *snapshot.Snapshot, w api.ProposedWording) (text, reason string, answer *snapshot.Statement, err error) {
	text = strings.Join(strings.Fields(w.Text), " ")
	if w.Reason != nil {
		reason = strings.TrimSpace(*w.Reason)
	}
	most := 1000
	if w.Answer != nil {
		id := argumentation.Finder(snap)(w.Answer.String())
		if !slices.Contains(argumentation.AnswerIDs(snap), id) {
			return text, reason, nil, errBadRequest("not_an_answer", "choose one of the possible answers of the debate")
		}
		st := snap.StatementByID()[id]
		answer, most = &st, maxAnswerRunes
	}
	if n := utf8.RuneCountInString(text); n < 3 || n > most {
		err = errBadRequest("invalid_text", "these words are too short or too long")
	}
	return text, reason, answer, err
}

// proposeWording keeps other words for somebody who may take them up. Those in use are no proposal.
func proposeWording(ctx context.Context, q *db.Queries, d db.Debate, snap *snapshot.Snapshot, w api.ProposedWording, actor uuid.UUID, exchange uuid.NullUUID) error {
	text, reason, answer, err := worded(d, snap, w)
	if err != nil {
		return err
	}
	p := db.ProposeWordingParams{ID: uuid.New(), DebateID: d.ID, Text: text, Reason: pg.Text(reason), CreatedBy: actor, ExchangeID: exchange}
	now := d.Question
	if answer != nil {
		p.StatementID, now = pg.UUID(uuid.MustParse(answer.CanonicalID)), answer.Text
	}
	if text == now {
		return nil
	}
	return q.ProposeWording(ctx, p)
}

func (s *Server) RewordDebate(ctx context.Context, req api.RewordDebateRequestObject) (api.RewordDebateResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	d, err := s.unconcluded(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	question := s.debateView(ctx, d).CanReword
	if modelsOnly(d) && !question {
		return nil, errModelsOnly()
	}
	w := api.ProposedWording{Answer: req.Body.Answer, Text: req.Body.Text, Reason: req.Body.Reason}
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		if d, err = q.LockDebate(ctx, d.ID); err != nil {
			return err
		}
		if d.ConcludedAt.Valid { // meanwhile
			return errDebateConcluded()
		}
		snap, err := store.LoadSnapshot(ctx, q, d.ID)
		if err != nil {
			return err
		}
		text, reason, answer, err := worded(d, snap, w)
		if err != nil {
			return err
		}
		now, may := d.Question, question
		if answer != nil {
			mine, err := mayReword(ctx, q, snap, u, question)
			if err != nil {
				return err
			}
			now, may = answer.Text, slices.Contains(mine, uuid.MustParse(answer.ID))
		}
		if now != req.Body.Was {
			return errConflict("wording_changed", "these words were changed meanwhile: read them again")
		}
		if text == now {
			return errUnprocessable("same_words", "these are the current words")
		}
		if !may {
			if err := proposeWording(ctx, q, d, snap, w, u.ID, uuid.NullUUID{}); err != nil {
				return err
			}
			to := pg.UUID(d.CreatedBy)
			if answer != nil {
				first, err := q.GetStatement(ctx, uuid.MustParse(answer.CanonicalID))
				if err != nil {
					return err
				}
				to = first.CreatedBy
			}
			return notify.Send(ctx, q, notify.Notification{To: to, Type: notify.WordingProposed, DebateID: d.ID,
				SubjectType: "debate", SubjectID: d.ID, Actor: pg.UUID(u.ID)})
		}

		model := ""
		if req.Body.Proposal != nil {
			rows, err := q.ListWordingProposals(ctx, d.ID)
			if err != nil {
				return err
			}
			first := uuid.NullUUID{}
			if answer != nil {
				first = pg.UUID(uuid.MustParse(answer.CanonicalID))
			}
			at := slices.IndexFunc(rows, func(r db.ListWordingProposalsRow) bool {
				return r.WordingProposal.ID == *req.Body.Proposal && r.WordingProposal.StatementID == first
			})
			if at < 0 {
				return errNotFound("proposal")
			}
			model = rows[at].Model.String
			if _, err := q.DeleteWordingProposal(ctx, db.DeleteWordingProposalParams{ID: *req.Body.Proposal, DebateID: d.ID}); err != nil {
				return err
			}
		}
		if answer != nil {
			old, err := q.GetStatement(ctx, uuid.MustParse(answer.ID))
			if err != nil {
				return err
			}
			_, err = revise(ctx, q, old, u.ID, reason, func(p *db.CreateStatementParams) { p.Text = text })
			return err
		}
		if err := q.KeepFirstWording(ctx, d.ID); err != nil {
			return err
		}
		number, err := q.AddQuestionWording(ctx, db.AddQuestionWordingParams{DebateID: d.ID, Text: text, Reason: pg.Text(reason), Model: pg.Text(model), SetBy: u.ID})
		if err != nil {
			return err
		}
		if d, err = q.SetDebateQuestion(ctx, db.SetDebateQuestionParams{ID: d.ID, Question: text}); err != nil {
			return err
		}
		return tellEverybody(ctx, q, d.ID, u.ID, notify.QuestionReworded, events.QuestionReworded, number)
	})
	if err != nil {
		return nil, err
	}
	out, err := s.readWordings(ctx, d)
	return api.RewordDebate200JSONResponse(out), err
}

func (s *Server) DismissWording(ctx context.Context, req api.DismissWordingRequestObject) (api.DismissWordingResponseObject, error) {
	if _, err := requireUser(ctx); err != nil {
		return nil, err
	}
	d, err := s.unconcluded(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	all, err := s.readWordings(ctx, d)
	if err != nil {
		return nil, err
	}
	at := slices.IndexFunc(all.Proposals, func(p api.WordingProposal) bool { return p.Id == req.ProposalId })
	if at < 0 {
		return nil, errNotFound("proposal")
	}
	if !all.Proposals[at].CanDismiss {
		return nil, errForbidden("cannot_dismiss", "only who proposed these words or could take them up can take them away")
	}
	_, err = s.Store.Q.DeleteWordingProposal(ctx, db.DeleteWordingProposalParams{ID: req.ProposalId, DebateID: d.ID})
	return api.DismissWording204Response{}, err
}
