package pipeline

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"elenchi/internal/db"
	"elenchi/internal/queue"
	"elenchi/internal/recheck"
	"elenchi/internal/store"
)

// ReadingPayload is the job payload for queue.KindReading.
type ReadingPayload struct {
	WatchID uuid.UUID `json:"watch_id"`
}

const predicted = "PREDICTION" // the kind of a page where a figure is awaited

// PageReader opens again a page that something rests on, and keeps what it still says.
type PageReader struct {
	Store  *store.Store
	Reader recheck.Reader
}

func (p *PageReader) Handle(ctx context.Context, job db.Job) (any, error) {
	var in ReadingPayload
	if err := json.Unmarshal(job.Payload, &in); err != nil {
		return nil, fmt.Errorf("%w: bad payload: %v", queue.ErrPermanent, err)
	}
	w, err := p.Store.Q.GetPageWatch(ctx, in.WatchID)
	if err != nil {
		return nil, err
	}
	before, err := p.Store.Q.FirstFigures(ctx, w.ID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	watch, read := recheck.Watch{Measure: w.Measure, URL: w.Url, SpareURL: w.SpareUrl.String, Before: before}, p.Reader.Read
	if w.Kind == predicted {
		read = p.Reader.Find
	}
	r := read(ctx, watch)
	if err := ctx.Err(); err != nil { // out of time: that says nothing of the page
		return nil, err
	}
	text := func(s string) pgtype.Text { return pgtype.Text{String: s, Valid: s != ""} }
	err = p.Store.InTx(ctx, func(q *db.Queries) error {
		if w.Kind != predicted {
			if err := tellChange(ctx, q, w, r); err != nil {
				return err
			}
		}
		if err := q.AddPageReading(ctx, db.AddPageReadingParams{ID: uuid.New(), WatchID: w.ID, Outcome: string(r.Outcome), Trouble: text(string(r.Trouble)),
			Figures: append([]string{}, r.Figures...), Missing: append([]string{}, r.Missing...), Passage: text(r.Passage), Url: r.URL}); err != nil {
			return err
		}
		return q.ReadingDone(ctx, w.ID)
	})
	return map[string]string{"outcome": string(r.Outcome)}, err
}

// AskReading has the worker read a page again, and tells whether it will: not when it is about to already, nor before its day.
func AskReading(ctx context.Context, q *db.Queries, watch uuid.UUID, by uuid.NullUUID) (bool, error) {
	n, err := q.AskReading(ctx, watch)
	if err != nil || n == 0 {
		return false, err
	}
	_, err = queue.Enqueue(ctx, q, queue.KindReading, ReadingPayload{WatchID: watch}, 3, by)
	return err == nil, err
}
