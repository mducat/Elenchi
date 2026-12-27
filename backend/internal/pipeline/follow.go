package pipeline

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"elenchi/internal/db"
	"elenchi/internal/notify"
	"elenchi/internal/pg"
	"elenchi/internal/recheck"
	"elenchi/internal/store"
)

// Follower looks after the debates that somebody follows: it has their pages read again every month, and tells that person
// when a fact comes to the day that its own words name. A debate that nobody follows is left alone.
type Follower struct {
	Store *store.Store
	Pages bool // whether this server opens pages
	Log   *slog.Logger
}

// Run looks every ten minutes until ctx ends.
func (f *Follower) Run(ctx context.Context) {
	for {
		if err := f.Look(ctx); err != nil && ctx.Err() == nil {
			f.Log.Error("follow debates", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(10 * time.Minute):
		}
	}
}

// Look does once what is due. Several workers can do it together: each debate goes to one of them.
func (f *Follower) Look(ctx context.Context) error {
	return f.Store.InTx(ctx, func(q *db.Queries) error {
		if f.Pages {
			plans, err := q.TakeDuePlans(ctx)
			if err != nil {
				return err
			}
			for _, p := range plans {
				ids, err := WatchFacts(ctx, q, p.DebateID)
				if err != nil {
					return err
				}
				for _, id := range ids {
					if _, err := AskReading(ctx, q, id, pg.UUID(p.ByID)); err != nil {
						return err
					}
				}
			}
		}
		if err := f.openPredictions(ctx, q); err != nil {
			return err
		}
		due, err := q.TellDueFacts(ctx)
		if err != nil {
			return err
		}
		for _, d := range due {
			if err := tell(ctx, q, notify.FactDue, d.Debate, d.Follower); err != nil {
				return err
			}
		}
		return nil
	})
}

// openPredictions has the pages of the predictions whose date has come read once, and tells whoever asked for it. They give
// the figure themselves.
func (f *Follower) openPredictions(ctx context.Context, q *db.Queries) error {
	due, err := q.TakeDuePredictions(ctx)
	if err != nil {
		return err
	}
	for _, p := range due {
		if f.Pages {
			if err := q.WatchPage(ctx, db.WatchPageParams{ID: p.ID, DebateID: p.DebateID, Kind: predicted, Measure: p.Measure, Url: p.Url.String, SpareUrl: p.BackupUrl}); err != nil {
				return err
			}
			if _, err := AskReading(ctx, q, p.ID, p.OpenFor); err != nil {
				return err
			}
		}
		if err := tell(ctx, q, notify.PredictionDue, p.DebateID, p.OpenFor.UUID); err != nil {
			return err
		}
	}
	return nil
}

// WatchFacts keeps the pages of the facts found online for a debate, to read them again, and gives them.
func WatchFacts(ctx context.Context, q *db.Queries, debate uuid.UUID) ([]uuid.UUID, error) {
	facts, err := q.ListFactsToWatch(ctx, debate)
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, len(facts))
	for i, f := range facts {
		ids[i] = f.ID
		day, _ := recheck.Due(f.Words, f.Since.Time)
		if err := q.WatchPage(ctx, db.WatchPageParams{ID: f.ID, DebateID: debate, Kind: f.Kind, Measure: f.Measure, Url: f.Url,
			DueOn: pgtype.Date{Time: day, Valid: !day.IsZero()}}); err != nil {
			return nil, err
		}
	}
	return ids, nil
}

// tell sends one notification for a debate, unless the last one of that type is still to be read: a page can carry ten facts.
func tell(ctx context.Context, q *db.Queries, what string, debate, to uuid.UUID) error {
	if unread, err := q.ToldUnread(ctx, db.ToldUnreadParams{UserID: to, DebateID: pg.UUID(debate), Type: what}); err != nil || unread {
		return err
	}
	return notify.Send(ctx, q, notify.Notification{To: pg.UUID(to), Type: what, DebateID: debate, SubjectType: "debate", SubjectID: debate})
}

// tellChange tells who follows a debate that a page is not what it was the time before.
func tellChange(ctx context.Context, q *db.Queries, w db.PageWatch, r recheck.Reading) error {
	if !Changed(string(r.Outcome), string(r.Trouble)) {
		return nil
	}
	before, err := q.LastPageReading(ctx, w.ID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if err == nil && before.Outcome == string(r.Outcome) && before.Trouble.String == string(r.Trouble) {
		return nil
	}
	plan, err := q.GetPagePlan(ctx, w.DebateID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	} else if err != nil {
		return err
	}
	return tell(ctx, q, notify.FactChanged, w.DebateID, plan.ByID)
}

// Changed tells whether a reading asks for somebody to look. A site that does not answer today is no news.
func Changed(outcome, trouble string) bool {
	switch outcome {
	case "MISSING", "UPDATED", "CONTRADICTED", "RETRACTED":
		return true
	}
	return trouble == string(recheck.Gone)
}
