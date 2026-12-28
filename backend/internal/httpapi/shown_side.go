package httpapi

import (
	"context"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	api "elenchi/internal/apigen"
	"elenchi/internal/db"
	"elenchi/internal/pg"
	"elenchi/internal/words"
)

// Somebody can show their side in a debate, for whoever reads their posts to know where they speak from. Only they choose it:
// it is never read from what they accept or answer for themselves. It changes nothing in the debate, and no agent is told.

func (s *Server) GetMySide(ctx context.Context, req api.GetMySideRequestObject) (api.GetMySideResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	if _, err := s.readableDebate(ctx, req.DebateId); err != nil {
		return nil, err
	}
	out, err := mySide(ctx, s.Store.Q, req.DebateId, u.ID)
	return api.GetMySide200JSONResponse(out), err
}

func (s *Server) SetMySide(ctx context.Context, req api.SetMySideRequestObject) (api.SetMySideResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	d, err := s.openDebate(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	b := *req.Body
	if (b.Stance == api.StanceUNDECIDED) != (b.StatementId == nil) {
		return nil, errBadRequest("side_answer", "a side is for or against one answer, and being undecided is about none")
	}
	var out api.MySide
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		add := db.AddShownSideParams{DebateID: d.ID, UserID: u.ID, Stance: string(b.Stance)}
		if b.StatementId != nil {
			answers, err := q.ListDebateAnswers(ctx, d.ID)
			if err != nil {
				return err
			}
			i := slices.IndexFunc(answers, func(a db.ListDebateAnswersRow) bool { return a.CurrentID == *b.StatementId })
			if i < 0 { // or reworded since they read it
				return errUnprocessable("not_an_answer", "this is not an answer of the debate as it is now")
			}
			if err := notHidden(ctx, q, "statement", answers[i].CurrentID); err != nil {
				return err
			}
			add.AnswerID = pg.UUID(answers[i].CurrentID)
		}
		now, err := mySide(ctx, q, d.ID, u.ID)
		if err != nil {
			return err
		}
		same := now.Side != nil && now.Reworded == nil && now.Side.Stance == b.Stance && (b.StatementId == nil || now.Side.Answer.Id == *b.StatementId)
		if !same {
			if err := q.AddShownSide(ctx, add); err != nil {
				return err
			}
		}
		out, err = mySide(ctx, q, d.ID, u.ID)
		return err
	})
	return api.SetMySide200JSONResponse(out), err
}

// DeleteMySide takes it off every post, at any time: even once the debate is closed.
func (s *Server) DeleteMySide(ctx context.Context, req api.DeleteMySideRequestObject) (api.DeleteMySideResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	return api.DeleteMySide204Response{}, s.Store.Q.DeleteShownSide(ctx, db.DeleteShownSideParams{DebateID: req.DebateId, UserID: u.ID})
}

func mySide(ctx context.Context, q *db.Queries, debate, user uuid.UUID) (api.MySide, error) {
	var out api.MySide
	rows, err := q.ListShownSides(ctx, db.ListShownSidesParams{DebateID: debate, Users: []uuid.UUID{user}})
	if err != nil || len(rows) == 0 {
		return out, err
	}
	last := rows[len(rows)-1]
	out.Side = shownSide(last)
	out.Gone = onlyTrue(out.Side == nil)
	if out.Side != nil && last.CurrentID.Valid && !words.Same(last.Text.String, last.CurrentText.String) {
		out.Reworded = &last.CurrentText.String
	}
	return out, nil
}

// shownSide is a side as others read it, in the words that were chosen, or nothing once its answer is gone.
func shownSide(r db.ListShownSidesRow) *api.ShownSide {
	out := &api.ShownSide{Stance: api.Stance(r.Stance), Since: ts(r.Since)}
	if out.Stance != api.StanceUNDECIDED {
		if !r.CurrentID.Valid {
			return nil
		}
		out.Answer = &api.ClaimRef{Id: r.CurrentID.UUID, Text: r.Text.String}
	}
	return out
}

// shownSides reads the sides of the authors of some posts of a debate.
type shownSides map[uuid.UUID][]db.ListShownSidesRow

func (s *Server) shownSides(ctx context.Context, debate uuid.UUID, authors []uuid.UUID) (shownSides, error) {
	out := shownSides{}
	if len(authors) == 0 {
		return out, nil
	}
	rows, err := s.Store.Q.ListShownSides(ctx, db.ListShownSidesParams{DebateID: debate, Users: authors})
	for _, r := range rows {
		out[r.UserID] = append(out[r.UserID], r)
	}
	return out, err
}

// on puts on a post the side that its author shows now, and the one they showed when they wrote it if it was another.
func (all shownSides) on(post *api.Contribution, written pgtype.Timestamptz) {
	rows := all[post.AuthorId]
	if len(rows) == 0 || post.Redacted || post.WithdrawnAt != nil {
		return
	}
	last := rows[len(rows)-1]
	post.AuthorSide = shownSide(last)
	for _, r := range slices.Backward(rows) {
		if r.Since.Time.After(written.Time) {
			continue
		}
		if r.Stance != last.Stance || r.CurrentID != last.CurrentID || !words.Same(r.Text.String, last.Text.String) {
			post.AuthorSideThen = shownSide(r)
		}
		return
	}
}

// sidesShownBy lists all that somebody showed, for their export.
func (s *Server) sidesShownBy(ctx context.Context, user uuid.UUID) ([]api.ShownSideExport, error) {
	rows, err := s.Store.Q.ListShownSidesByUser(ctx, user)
	out := make([]api.ShownSideExport, len(rows))
	for i, r := range rows {
		out[i] = api.ShownSideExport{DebateId: r.DebateID, Stance: api.Stance(r.Stance), Answer: pg.StrPtr(r.Text), Since: ts(r.Since)}
	}
	return out, err
}
