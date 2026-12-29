package httpapi

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	api "elenchi/internal/apigen"
	"elenchi/internal/db"
	"elenchi/internal/events"
	"elenchi/internal/i18n"
	"elenchi/internal/pg"
	"elenchi/internal/pipeline"
	"elenchi/internal/queue"
	"elenchi/internal/words"
)

// The author of a post can edit it, withdraw it and put it back. What it said stays in its history.

// postText is what others read of a post.
func postText(ctx context.Context, text string, hidden bool, withdrawn, erased pgtype.Timestamptz) string {
	switch {
	case erased.Valid:
		return i18n.Words{i18n.EN: "[Erased with its author’s account]", i18n.FR: "[Effacé avec le compte de son auteur]", i18n.ES: "[Borrado con la cuenta de su autor]",
			i18n.DE: "[Mit dem Konto des Autors gelöscht]", i18n.IT: "[Cancellato con l’account del suo autore]", i18n.PT: "[Apagado com a conta do autor]"}.For(ctx)
	case hidden:
		return hiddenText(ctx)
	case withdrawn.Valid:
		return i18n.Words{i18n.EN: "[Withdrawn by its author]", i18n.FR: "[Retiré par son auteur]", i18n.ES: "[Retirado por su autor]",
			i18n.DE: "[Vom Autor zurückgezogen]", i18n.IT: "[Ritirato dal suo autore]", i18n.PT: "[Retirado pelo autor]"}.For(ctx)
	}
	return text
}

func validText(text string) error {
	if strings.TrimSpace(text) == "" || !utf8.ValidString(text) {
		return errBadRequest("invalid_text", "text must be non-empty UTF-8")
	}
	return nil
}

// readPost has a job read what a post says now, if it may be read. What was read in it before no
// longer awaits anyone.
func (s *Server) readPost(ctx context.Context, q *db.Queries, c db.Contribution, consent bool) (*uuid.UUID, error) {
	reading := db.SetContributionReadingParams{ID: c.ID, ExtractionConsent: consent}
	if !consent || !s.Cfg.ExtractionEnabled {
		return nil, q.SetContributionReading(ctx, reading)
	}
	// Raw occurrence and job are committed atomically (§3.4).
	job, err := queue.Enqueue(ctx, q, queue.KindExtraction, pipeline.ExtractionPayload{ContributionID: c.ID}, 3, pg.UUID(c.AuthorID))
	if err != nil {
		return nil, err
	}
	reading.ExtractionJobID = pg.UUID(job.ID)
	if err := q.SetContributionReading(ctx, reading); err != nil {
		return nil, err
	}
	return &job.ID, events.Append(ctx, q, service, events.Event{Type: events.ExtractionJobQueued, AggregateType: "contribution",
		AggregateID: c.ID, Actor: pg.UUID(c.AuthorID), Payload: map[string]any{"job_id": job.ID}})
}

func accepted(c db.Contribution, job *uuid.UUID) api.ContributionAccepted {
	out := api.ContributionAccepted{ContributionId: c.ID, JobId: job, Status: api.STORED, AcceptedAt: ts(c.CreatedAt)}
	if c.EditedAt.Valid {
		out.AcceptedAt = ts(c.EditedAt)
	}
	if job != nil {
		out.Status = api.PROCESSING
	}
	return out
}

// changePost lets the author of a post change it, one change at a time.
func (s *Server) changePost(ctx context.Context, id uuid.UUID, do func(context.Context, *db.Queries, db.Contribution) error) error {
	u, err := requireUser(ctx)
	if err != nil {
		return err
	}
	return s.Store.InTx(ctx, func(q *db.Queries) error {
		c, err := q.LockContribution(ctx, id)
		if err != nil {
			return err
		}
		if c.AuthorID != u.ID {
			return errForbidden("not_author", "only the author of this post can do that")
		}
		return do(ctx, q, c)
	})
}

func (s *Server) EditContribution(ctx context.Context, req api.EditContributionRequestObject) (api.EditContributionResponseObject, error) {
	b := req.Body
	if err := validText(b.Text); err != nil {
		return nil, err
	}
	var c db.Contribution
	var job *uuid.UUID
	err := s.changePost(ctx, req.ContributionId, func(ctx context.Context, q *db.Queries, was db.Contribution) error {
		if was.WithdrawnAt.Valid {
			return errConflict("withdrawn", "put this post back before editing it")
		}
		c = was
		language, consent := was.Language, was.ExtractionConsent
		if b.Language != nil {
			language = *b.Language
		}
		if b.ExtractionConsent != nil {
			consent = *b.ExtractionConsent
		}
		edited := b.Text != was.Text || language != was.Language
		if !edited && consent == was.ExtractionConsent {
			return nil
		}
		var err error
		if edited {
			if c, err = q.EditContribution(ctx, db.EditContributionParams{ID: was.ID, Text: b.Text, Language: language}); err != nil {
				return err
			}
			if err := events.Append(ctx, q, service, events.Event{Type: events.ContributionEdited, AggregateType: "contribution",
				AggregateID: c.ID, Actor: pg.UUID(c.AuthorID), Payload: map[string]any{"debate_id": c.DebateID, "extraction_consent": consent}}); err != nil {
				return err
			}
		}
		if job, err = s.readPost(ctx, q, c, consent); err != nil || job != nil || !edited {
			return err
		}
		return follow(ctx, q, was, c)
	})
	if err != nil {
		return nil, err
	}
	return api.EditContribution202JSONResponse(accepted(c, job)), nil
}

// follow moves the claims of a post that nothing reads to where its new text says them. One that
// was all the post said, such as an answer to a question, takes its new words. The others leave the
// post and stay in the debate.
func follow(ctx context.Context, q *db.Queries, was, now db.Contribution) error {
	places, err := q.ListOccurrencesOfPost(ctx, now.ID)
	if err != nil {
		return err
	}
	runes := []rune(now.Text)
	for _, o := range places {
		start, end, there := words.Find(now.Text, o.Quote)
		if !there && words.Same(o.Quote, was.Text) && len(runes) <= maxClaim {
			st, err := q.GetCurrentStatement(ctx, o.StatementID)
			if err != nil {
				return err
			}
			author, err := authorOf(ctx, q, st)
			if err != nil {
				return err
			}
			if author == pg.UUID(now.AuthorID) && st.Status != db.EditorialStatusRETRACTED {
				if _, err := revise(ctx, q, st, now.AuthorID, decided(now.Language, "edited"), func(n *db.CreateStatementParams) {
					n.Text, n.Language = strings.TrimSpace(now.Text), now.Language
				}); err != nil {
					return err
				}
				start, end, there = 0, len(runes), true
			}
		}
		if there {
			err = q.MoveOccurrence(ctx, db.MoveOccurrenceParams{ID: o.ID, SpanStart: int32(start), SpanEnd: int32(end), Quote: string(runes[start:end])})
		} else {
			err = q.DeleteOccurrence(ctx, o.ID)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) ListContributionVersions(ctx context.Context, req api.ListContributionVersionsRequestObject) (api.ListContributionVersionsResponseObject, error) {
	c, err := s.Store.Q.GetContribution(ctx, req.ContributionId)
	if err != nil {
		return nil, err
	}
	if _, err := s.readableDebate(ctx, c.DebateID); err != nil {
		return nil, err
	}
	out := api.ListContributionVersions200JSONResponse{}
	if c.RedactedAt.Valid {
		return out, nil
	}
	rows, err := s.Store.Q.ListContributionVersions(ctx, c.ID)
	if err != nil {
		return nil, err
	}
	hidden := viewerID(ctx) != pg.UUID(c.AuthorID) && s.hiddenSet(ctx, s.Store.Q, "contribution", []uuid.UUID{c.ID})[c.ID]
	for _, r := range rows {
		if hidden {
			r.Text = hiddenText(ctx)
		}
		out = append(out, api.ContributionVersion{Text: r.Text, Language: r.Language, Since: ts(r.Since)})
	}
	return out, nil
}

// madeBy gives the claims that a post makes, or is about to.
func madeBy(ctx context.Context, q *db.Queries, c db.Contribution) ([]db.ListClaimsForPostRow, error) {
	places, err := q.ListOccurrencesOfPost(ctx, c.ID)
	if err != nil {
		return nil, err
	}
	read, err := q.ListSuggestionsByContribution(ctx, c.ID)
	if err != nil {
		return nil, err
	}
	var ids []uuid.UUID
	for _, o := range places {
		ids = append(ids, o.StatementID)
	}
	for _, sg := range read {
		if sg.Kind == db.SuggestionKindSPAN && sg.ResultID.Valid && awaits(sg) {
			ids = append(ids, sg.ResultID.UUID)
		}
	}
	rows, err := q.ListClaimsForPost(ctx, db.ListClaimsForPostParams{Post: c.ID, Ids: ids})
	seen := map[uuid.UUID]bool{}
	var out []db.ListClaimsForPostRow
	for _, r := range rows {
		if !seen[r.Statement.ID] {
			seen[r.Statement.ID] = true
			out = append(out, r)
		}
	}
	return out, err
}

// WithdrawContribution takes a post out of the debate with what it brought there. A claim that
// something else rests on stays.
func (s *Server) WithdrawContribution(ctx context.Context, req api.WithdrawContributionRequestObject) (api.WithdrawContributionResponseObject, error) {
	return api.WithdrawContribution204Response{}, s.changePost(ctx, req.ContributionId, func(ctx context.Context, q *db.Queries, c db.Contribution) error {
		if c.WithdrawnAt.Valid {
			return nil
		}
		claims, err := madeBy(ctx, q, c)
		if err != nil {
			return err
		}
		for _, x := range claims {
			if x.Own && !x.Held && x.Statement.Status != db.EditorialStatusRETRACTED {
				if err := withdrawClaim(ctx, q, x.Statement, c.AuthorID, "post withdrawn"); err != nil {
					return err
				}
			}
		}
		links, err := q.ListLinksOfPost(ctx, c.ID)
		if err != nil {
			return err
		}
		for _, l := range links {
			if kept(string(l.ReviewStatus)) {
				if err := (proposal{kind: l.Kind, id: l.ID}).leave(ctx, q, c.AuthorID); err != nil {
					return err
				}
			}
		}
		if err := q.WithdrawContribution(ctx, c.ID); err != nil {
			return err
		}
		return recordPost(ctx, q, c, events.ContributionWithdrawn)
	})
}

// PutBackContribution puts a post back with what left the debate with it: what has the same date.
func (s *Server) PutBackContribution(ctx context.Context, req api.PutBackContributionRequestObject) (api.PutBackContributionResponseObject, error) {
	return api.PutBackContribution204Response{}, s.changePost(ctx, req.ContributionId, func(ctx context.Context, q *db.Queries, c db.Contribution) error {
		if !c.WithdrawnAt.Valid {
			return nil
		}
		claims, err := madeBy(ctx, q, c)
		if err != nil {
			return err
		}
		for _, x := range claims {
			if x.Statement.Status == db.EditorialStatusRETRACTED && x.Statement.CreatedAt.Time.Equal(c.WithdrawnAt.Time) {
				if _, err := putClaimBack(ctx, q, x.Statement, c.AuthorID, "post put back"); err != nil {
					return err
				}
			}
		}
		links, err := q.ListLinksOfPost(ctx, c.ID)
		if err != nil {
			return err
		}
		for _, l := range links {
			if l.WithdrawnAt.Valid && l.WithdrawnAt.Time.Equal(c.WithdrawnAt.Time) {
				if err := (proposal{kind: l.Kind, id: l.ID}).comeBack(ctx, q, c.AuthorID); err != nil {
					return err
				}
			}
		}
		if err := q.PutBackContribution(ctx, c.ID); err != nil {
			return err
		}
		return recordPost(ctx, q, c, events.ContributionPutBack)
	})
}

func recordPost(ctx context.Context, q *db.Queries, c db.Contribution, event string) error {
	return events.Append(ctx, q, service, events.Event{Type: event, AggregateType: "contribution", AggregateID: c.ID,
		Actor: pg.UUID(c.AuthorID), Payload: map[string]any{"debate_id": c.DebateID}})
}
