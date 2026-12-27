package httpapi

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"github.com/google/uuid"

	api "elenchi/internal/apigen"
	"elenchi/internal/db"
	"elenchi/internal/pg"
	"elenchi/internal/pipeline"
	"elenchi/internal/store"
)

// What a debate says of the world rests on pages of the web, that change and disappear. The worker opens them again and tells
// whether they still give the same figures (internal/recheck), and a person can write down what they found. This is said beside
// a debate, even a concluded one, and changes nothing in it.

// watched is a page that a debate rests on. What to look for in it can be other words than those shown.
type watched struct {
	api.PageWatch
	debate  uuid.UUID // whose fact it is: the larger debate, for what a sub-question starts from
	measure string
}

// watchedPages lists those of a debate: the facts that it starts from, then the checks made on the way.
func watchedPages(ctx context.Context, q *db.Queries, d db.Debate) ([]watched, error) {
	out := []watched{}
	facts, _, err := situationOf(ctx, q, d)
	if err != nil {
		return nil, err
	}
	for _, f := range facts {
		out = append(out, watched{api.PageWatch{Id: f.Id, Kind: api.STARTINGFACT, Text: f.Text, Url: f.Url, Source: &f.Source}, situated(d), f.Text})
	}
	snap, err := store.LoadSnapshot(ctx, q, d.ID)
	if err != nil {
		return nil, err
	}
	byExchange, _, err := checksOf(ctx, q, d.ID, snap)
	if err != nil {
		return nil, err
	}
	var checks []api.FactCheck
	for _, some := range byExchange {
		checks = append(checks, some...)
	}
	slices.SortFunc(checks, func(a, b api.FactCheck) int {
		if c := a.CreatedAt.Compare(b.CreatedAt); c != 0 {
			return c
		}
		return strings.Compare(a.Id.String(), b.Id.String())
	})
	for _, c := range checks {
		if c.Url != nil { // what the page said is in the finding, which can differ from the fact
			out = append(out, watched{api.PageWatch{Id: c.Id, Kind: api.CHECK, Text: c.Fact, Url: *c.Url, Source: c.Source}, d.ID, c.Finding})
		}
	}
	return out, nil
}

// mayRecheck tells whether the caller looks after a debate: they run it or started an exchange in it. Unlike most of what
// they can do, this stays true once it is concluded.
func mayRecheck(ctx context.Context, q *db.Queries, d db.Debate) (bool, error) {
	u, ok := currentUser(ctx)
	if !ok {
		return false, nil
	}
	if d.CreatedBy == u.ID || isReviewer(u) {
		return true, nil
	}
	if a, err := accessWith(ctx, q, d.ID); err != nil || a.groupModerator() {
		return err == nil, err
	}
	rows, err := q.ListExchanges(ctx, d.ID)
	return slices.ContainsFunc(rows, func(r db.ListExchangesRow) bool { return r.UserID == u.ID }), err
}

func (s *Server) pageWatches(ctx context.Context, q *db.Queries, d db.Debate) (api.PageWatches, error) {
	out := api.PageWatches{Facts: []api.PageWatch{}}
	pages, err := watchedPages(ctx, q, d)
	if err != nil {
		return out, err
	}
	ids := make([]uuid.UUID, len(pages))
	for i, p := range pages {
		ids[i] = p.Id
	}
	known, err := q.ListPageWatches(ctx, ids)
	if err != nil {
		return out, err
	}
	readings, err := q.ListPageReadings(ctx, ids)
	if err != nil {
		return out, err
	}
	for _, p := range pages {
		p.Reading = slices.ContainsFunc(known, func(w db.ListPageWatchesRow) bool { return w.ID == p.Id && w.Reading })
		p.Readings = []api.PageReading{}
		for _, row := range readings {
			r := row.PageReading
			if r.WatchID != p.Id {
				continue
			}
			v := api.PageReading{Id: r.ID, Outcome: api.PageReadingOutcome(r.Outcome), Missing: r.Missing, Value: pg.StrPtr(r.Value), Passage: pg.StrPtr(r.Passage),
				Finding: pg.StrPtr(r.Finding), Url: r.Url, Source: pg.StrPtr(r.SourceTitle), ByPerson: r.ByPerson, ReadAt: ts(r.ReadAt)}
			if r.Trouble.Valid {
				t := api.PageReadingTrouble(r.Trouble.String)
				v.Trouble = &t
			}
			if !row.AuthorDeletedAt.Valid {
				v.By = pg.StrPtr(row.Handle)
			}
			p.Readings = append(p.Readings, v)
		}
		out.Facts = append(out.Facts, p.PageWatch)
	}
	out.MayFind, err = mayRecheck(ctx, q, d)
	out.MayRead = out.MayFind && s.Pages != nil && d.Visibility == "PUBLIC" && len(pages) > 0
	return out, err
}

func (s *Server) ListPageWatches(ctx context.Context, req api.ListPageWatchesRequestObject) (api.ListPageWatchesResponseObject, error) {
	d, err := s.readableDebate(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	out, err := s.pageWatches(ctx, s.Store.Q, d)
	if err != nil {
		return nil, err
	}
	return api.ListPageWatches200JSONResponse(out), nil
}

// lookedAfter is a debate that the caller may read and looks after.
func (s *Server) lookedAfter(ctx context.Context, id uuid.UUID) (db.Debate, error) {
	d, err := s.readableDebate(ctx, id)
	if err != nil {
		return d, err
	}
	if ok, err := mayRecheck(ctx, s.Store.Q, d); err != nil {
		return d, err
	} else if !ok {
		return d, errForbidden("cannot_recheck", "only whoever started an exchange or runs the debate looks after its facts")
	}
	return d, nil
}

func keepWatch(ctx context.Context, q *db.Queries, p watched) error {
	return q.WatchPage(ctx, db.WatchPageParams{ID: p.Id, DebateID: p.debate, Kind: string(p.Kind), Measure: p.measure, Url: p.Url})
}

func (s *Server) ReadPagesAgain(ctx context.Context, req api.ReadPagesAgainRequestObject) (api.ReadPagesAgainResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	d, err := s.lookedAfter(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	if s.Pages == nil {
		return nil, &apiError{http.StatusServiceUnavailable, "pages_off", "this server opens no page"}
	}
	if d.Visibility != "PUBLIC" { // the sites would learn what the group talks about
		return nil, errConflict("private_debate", "the pages that a private debate cites are not opened by the server")
	}
	var out api.PageWatches
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		pages, err := watchedPages(ctx, q, d)
		if err != nil {
			return err
		}
		if len(pages) == 0 {
			return errConflict("no_page", "this debate cites no page found online")
		}
		asked := false
		for _, p := range pages {
			if err := keepWatch(ctx, q, p); err != nil {
				return err
			}
			ok, err := pipeline.AskReading(ctx, q, p.Id, pg.UUID(u.ID))
			if err != nil {
				return err
			}
			asked = asked || ok
		}
		if !asked {
			return errConflict("read_lately", "these pages were read less than an hour ago, or are about to be")
		}
		out, err = s.pageWatches(ctx, q, d)
		return err
	})
	if err != nil {
		return nil, err
	}
	return api.ReadPagesAgain202JSONResponse(out), nil
}

func (s *Server) AddPageReading(ctx context.Context, req api.AddPageReadingRequestObject) (api.AddPageReadingResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	d, err := s.lookedAfter(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	finding := strings.TrimSpace(req.Body.Finding)
	if len([]rune(finding)) < 3 {
		return nil, errBadRequest("invalid_text", "say what you found")
	}
	if !pageURL(req.Body.Url) {
		return nil, errBadRequest("not_a_page", "give the address of a public page")
	}
	var out api.PageWatches
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		pages, err := watchedPages(ctx, q, d)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(pages, func(p watched) bool { return p.Id == req.WatchId })
		if i < 0 {
			return errNotFound("fact")
		}
		if err := keepWatch(ctx, q, pages[i]); err != nil {
			return err
		}
		if err := q.AddPageReading(ctx, db.AddPageReadingParams{ID: uuid.New(), WatchID: req.WatchId, Outcome: string(req.Body.Outcome), Figures: []string{}, Missing: []string{},
			Value: pg.TextPtr(req.Body.Value), Finding: pg.Text(finding), Url: req.Body.Url, SourceTitle: pg.TextPtr(req.Body.Source), ByID: pg.UUID(u.ID), ByPerson: true}); err != nil {
			return err
		}
		out, err = s.pageWatches(ctx, q, d)
		return err
	})
	if err != nil {
		return nil, err
	}
	return api.AddPageReading201JSONResponse(out), nil
}
