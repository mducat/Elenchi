package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	api "elenchi/internal/apigen"
	"elenchi/internal/argumentation"
	"elenchi/internal/db"
	"elenchi/internal/pg"
	"elenchi/internal/pipeline"
	"elenchi/internal/recheck"
	"elenchi/internal/snapshot"
	"elenchi/internal/store"
)

// What a debate says of the world rests on pages of the web, that change and disappear. The worker opens them again and tells
// whether they still give the same figures (internal/recheck), and a person can write down what they found. This is said beside
// a debate, even a concluded one, and changes nothing in it.

// watchedPages lists the pages that a debate rests on: those of the facts that it starts from, then of the checks made on the
// way. pipeline.WatchFacts keeps the same ones.
func watchedPages(ctx context.Context, q *db.Queries, d db.Debate, snap *snapshot.Snapshot) ([]api.PageWatch, error) {
	out := []api.PageWatch{}
	facts, _, err := situationOf(ctx, q, d)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	add := func(w api.PageWatch, words string, since time.Time) {
		if day, why := recheck.Due(words, since); !day.IsZero() {
			w.Due = &api.FactDue{On: openapi_types.Date{Time: day}, Why: why, Past: !day.After(now)}
		}
		w.Readings, w.Claims, w.Sentences, w.Rulings = []api.PageReading{}, []api.FactUse{}, []string{}, []api.FactRuling{}
		out = append(out, w)
	}
	if len(facts) > 0 {
		was, err := q.GetSituation(ctx, situated(d))
		if err != nil {
			return nil, err
		}
		for _, f := range facts {
			words := f.Text
			if f.Caveat != nil {
				words += " " + *f.Caveat
			}
			add(api.PageWatch{Id: f.Id, Kind: api.STARTINGFACT, Text: f.Text, Url: f.Url, Source: &f.Source}, words, was.CreatedAt.Time)
		}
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
			add(api.PageWatch{Id: c.Id, Kind: api.CHECK, Text: c.Fact, Found: &c.Finding, Url: *c.Url, Source: c.Source}, c.Finding+" "+c.Fact, c.CreatedAt)
			out[len(out)-1].Claims = append(out[len(out)-1].Claims, api.FactUse{Id: c.Claim.Id, Text: c.Claim.Text, Why: api.CHECKED})
		}
	}
	return out, nil
}

// setUses finds what rests on each fact. The figures of a fact point at the claims and at the sentences of the conclusion that
// give them too; the agent that wrote a claim, or a person, can say otherwise.
func setUses(ctx context.Context, q *db.Queries, d db.Debate, snap *snapshot.Snapshot, pages []api.PageWatch) error {
	uses, err := q.ListFactUses(ctx, d.ID)
	if err != nil {
		return err
	}
	said, err := endedOn(ctx, q, d)
	if err != nil {
		return err
	}
	type claim struct {
		id, canonical uuid.UUID
		text          string
		figures       []string
	}
	var claims []claim
	find := argumentation.Finder(snap)
	for _, st := range snap.Statements {
		if find(st.ID) == st.ID && st.Text != hiddenText(ctx) { // not one that says the same as another
			claims = append(claims, claim{uuid.MustParse(st.ID), uuid.MustParse(st.CanonicalID), st.Text, recheck.Figures(st.Text)})
		}
	}
	for i := range pages {
		p := &pages[i]
		words := p.Text
		if p.Found != nil {
			words += " " + *p.Found
		}
		figures := recheck.Figures(words)
		for _, c := range claims {
			at := slices.IndexFunc(p.Claims, func(u api.FactUse) bool { return u.Id == c.id })
			if at < 0 && len(recheck.Shared(figures, c.figures)) > 0 {
				at = len(p.Claims)
				p.Claims = append(p.Claims, api.FactUse{Id: c.id, Text: c.text, Why: api.FIGURES})
			}
			for _, u := range uses {
				if u.WatchID != p.Id || u.StatementID != c.canonical {
					continue
				}
				why := api.AGENT
				if u.ByID.Valid {
					why = api.PERSON
				}
				switch {
				case !u.Used && at >= 0:
					p.Claims = slices.Delete(p.Claims, at, at+1)
				case u.Used && at >= 0:
					p.Claims[at].Why = why
				case u.Used:
					p.Claims = append(p.Claims, api.FactUse{Id: c.id, Text: c.text, Why: why})
				}
			}
		}
		for _, s := range said {
			if len(recheck.Shared(figures, recheck.Figures(s))) > 0 {
				p.Sentences = append(p.Sentences, s)
			}
		}
	}
	return nil
}

// startingFacts checks the facts that an agent says its claim rests on: among those that its debate starts from.
func startingFacts(ctx context.Context, q *db.Queries, d db.Debate, named *[]uuid.UUID) ([]uuid.UUID, error) {
	if named == nil || len(*named) == 0 {
		return nil, nil
	}
	facts, err := q.ListStartingFacts(ctx, situated(d))
	if err != nil {
		return nil, err
	}
	for _, id := range *named {
		if !modelsOnly(d) || !slices.ContainsFunc(facts, func(f db.StartingFact) bool { return f.ID == id }) {
			return nil, errBadRequest("unknown_fact", "a claim rests on facts that its debate starts from, in a debate of models")
		}
	}
	return *named, nil
}

// restsOn keeps that a claim uses some facts, as the agent that wrote it says.
func restsOn(ctx context.Context, q *db.Queries, d db.Debate, claim uuid.UUID, facts []uuid.UUID) error {
	if len(facts) == 0 {
		return nil
	}
	if err := keepWatches(ctx, q, d); err != nil {
		return err
	}
	for _, id := range facts {
		if err := q.SetFactUse(ctx, db.SetFactUseParams{WatchID: id, DebateID: d.ID, StatementID: claim, Used: true}); err != nil {
			return err
		}
	}
	return nil
}

// endedOn gives the sentences that the agents ended on: the way out that they recommend last, or else what the moderator
// made of the last exchange.
func endedOn(ctx context.Context, q *db.Queries, d db.Debate) ([]string, error) {
	steps, err := q.ListResolutionSteps(ctx, d.ID)
	if err != nil {
		return nil, err
	}
	var last *db.ResolutionStep
	for i, s := range steps {
		if s.Kind == "CONCLUSION" && len(s.Content) > 0 && (last == nil || s.CreatedAt.Time.After(last.CreatedAt.Time)) {
			last = &steps[i]
		}
	}
	var out []string
	if last != nil {
		var c api.ResolutionContent
		if err := json.Unmarshal(last.Content, &c); err != nil {
			return nil, err
		}
		if c.Conclusion != nil {
			for _, text := range append([]string{c.Conclusion.Text, c.Conclusion.Because}, c.Conclusion.Changes...) {
				out = append(out, recheck.Sentences(text)...)
			}
		}
	}
	turns, err := q.ListDebateTurns(ctx, d.ID)
	if err != nil {
		return nil, err
	}
	exchanges, err := q.ListExchanges(ctx, d.ID)
	if err != nil || len(exchanges) == 0 || !exchanges[0].LlmExchange.EndedAt.Valid {
		return out, err
	}
	note := ""
	for _, t := range turns {
		if t.ExchangeID == exchanges[0].LlmExchange.ID && t.Role == string(api.RoleModerator) {
			note = t.Note.String
		}
	}
	return append(out, recheck.Sentences(note)...), nil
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
	snap, err := store.LoadSnapshot(ctx, q, d.ID)
	if err != nil {
		return out, err
	}
	pages, err := watchedPages(ctx, q, d, snap)
	if err != nil {
		return out, err
	}
	if err := setUses(ctx, q, d, snap, pages); err != nil {
		return out, err
	}
	rulings, err := q.ListFactRulings(ctx, d.ID)
	if err != nil {
		return out, err
	}
	if plan, err := q.GetPagePlan(ctx, d.ID); err == nil {
		out.FollowedBy = &plan.Handle
	} else if !errors.Is(err, pgx.ErrNoRows) {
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
		p.Change = changeIn(p.Readings)
		for _, r := range rulings {
			if r.FactRuling.WatchID == p.Id {
				v := api.FactRuling{Id: r.FactRuling.ID, Holds: r.FactRuling.Holds, Note: pg.StrPtr(r.FactRuling.Note), At: ts(r.FactRuling.CreatedAt)}
				if !r.AuthorDeletedAt.Valid {
					v.By = &r.Handle
				}
				p.Rulings = append(p.Rulings, v)
			}
		}
		p.ToReview = p.Change != nil && (len(p.Rulings) == 0 || p.Rulings[0].At.Before(p.Change.ReadAt))
		out.Facts = append(out.Facts, p)
	}
	out.MayFind, err = mayRecheck(ctx, q, d)
	out.MayFind = out.MayFind && !d.ArchivedAt.Valid
	out.MayRead = out.MayFind && s.Pages != nil && d.Visibility == "PUBLIC" && len(pages) > 0
	return out, err
}

// changeIn finds what is new about a fact among its readings, the latest first. What a person found stays until they find
// something else. What the server found is dated from the first time that it found it, so that a decision still stands after the
// next reading says the same.
func changeIn(readings []api.PageReading) *api.PageReading {
	var person, server *api.PageReading
	still := true
	for i := range readings {
		r := &readings[i]
		switch {
		case r.ByPerson:
			if person == nil {
				person = r
			}
		case still && pipeline.Changed(string(r.Outcome), troubleOf(r)) && (server == nil || server.Outcome == r.Outcome):
			server = r
		case r.Trouble != nil && troubleOf(r) != string(recheck.Gone): // the site did not answer that day: says nothing
		default:
			still = false
		}
	}
	if person != nil && (server == nil || person.ReadAt.After(server.ReadAt)) {
		if person.Outcome == api.PageReadingOutcomeSAME {
			return nil
		}
		return person
	}
	return server
}

func troubleOf(r *api.PageReading) string {
	if r.Trouble == nil {
		return ""
	}
	return string(*r.Trouble)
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

// keepWatches keeps every page that a debate rests on, those of the larger debate included.
func keepWatches(ctx context.Context, q *db.Queries, d db.Debate) error {
	if _, err := pipeline.WatchFacts(ctx, q, d.ID); err != nil || !d.ParentID.Valid {
		return err
	}
	_, err := pipeline.WatchFacts(ctx, q, d.ParentID.UUID)
	return err
}

func errPagesOff() error {
	return &apiError{http.StatusServiceUnavailable, "pages_off", "this server opens no page"}
}

// errPrivatePages is for a private debate: the sites would learn what the group talks about.
func errPrivatePages() error {
	return errConflict("private_debate", "the pages that a private debate cites are not opened by the server")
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
		return nil, errPagesOff()
	}
	if d.Visibility != "PUBLIC" {
		return nil, errPrivatePages()
	}
	var out api.PageWatches
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		before, err := s.pageWatches(ctx, q, d)
		if err != nil {
			return err
		}
		if len(before.Facts) == 0 {
			return errConflict("no_page", "this debate cites no page found online")
		}
		if err := keepWatches(ctx, q, d); err != nil {
			return err
		}
		asked := false
		for _, p := range before.Facts {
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
	out, err := s.aboutFact(ctx, d, req.WatchId, func(q *db.Queries) error {
		// Where the fact is now is looked at too, once its first page is gone.
		if err := q.SetSparePage(ctx, db.SetSparePageParams{ID: req.WatchId, SpareUrl: pg.Text(req.Body.Url)}); err != nil {
			return err
		}
		return q.AddPageReading(ctx, db.AddPageReadingParams{ID: uuid.New(), WatchID: req.WatchId, Outcome: string(req.Body.Outcome), Figures: []string{}, Missing: []string{},
			Value: pg.TextPtr(req.Body.Value), Finding: pg.Text(finding), Url: req.Body.Url, SourceTitle: pg.TextPtr(req.Body.Source), ByID: pg.UUID(u.ID), ByPerson: true})
	})
	if err != nil {
		return nil, err
	}
	return api.AddPageReading201JSONResponse(out), nil
}

// aboutFact writes something about a fact of a debate, and gives all of them after it.
func (s *Server) aboutFact(ctx context.Context, d db.Debate, fact uuid.UUID, write func(*db.Queries) error) (out api.PageWatches, err error) {
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		before, err := s.pageWatches(ctx, q, d)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(before.Facts, func(p api.PageWatch) bool { return p.Id == fact }) {
			return errNotFound("fact")
		}
		if err := keepWatches(ctx, q, d); err != nil {
			return err
		}
		if err := write(q); err != nil {
			return err
		}
		out, err = s.pageWatches(ctx, q, d)
		return err
	})
	return out, err
}

func (s *Server) SetFactUse(ctx context.Context, req api.SetFactUseRequestObject) (api.SetFactUseResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	d, err := s.lookedAfter(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	out, err := s.aboutFact(ctx, d, req.WatchId, func(q *db.Queries) error {
		snap, err := store.LoadSnapshot(ctx, q, d.ID)
		if err != nil {
			return err
		}
		claim, ok := snap.StatementByID()[req.StatementId.String()]
		if !ok {
			return errNotFound("claim")
		}
		return q.SetFactUse(ctx, db.SetFactUseParams{WatchID: req.WatchId, DebateID: d.ID, StatementID: uuid.MustParse(claim.CanonicalID), Used: req.Body.Used, ByID: pg.UUID(u.ID)})
	})
	if err != nil {
		return nil, err
	}
	return api.SetFactUse200JSONResponse(out), nil
}

func (s *Server) RuleOnFact(ctx context.Context, req api.RuleOnFactRequestObject) (api.RuleOnFactResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	d, err := s.lookedAfter(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	note := ""
	if req.Body.Note != nil {
		note = strings.TrimSpace(*req.Body.Note)
	}
	out, err := s.aboutFact(ctx, d, req.WatchId, func(q *db.Queries) error {
		return q.AddFactRuling(ctx, db.AddFactRulingParams{ID: uuid.New(), WatchID: req.WatchId, DebateID: d.ID, Holds: req.Body.Holds, Note: pg.Text(note), ByID: u.ID})
	})
	if err != nil {
		return nil, err
	}
	return api.RuleOnFact201JSONResponse(out), nil
}

func (s *Server) FollowPages(ctx context.Context, req api.FollowPagesRequestObject) (api.FollowPagesResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	d, err := s.lookedAfter(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	var out api.PageWatches
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		if !req.Body.Monthly {
			err = q.UnplanPages(ctx, d.ID)
		} else if s.Pages == nil {
			return errPagesOff()
		} else if d.Visibility != "PUBLIC" {
			return errPrivatePages()
		} else if err = keepWatches(ctx, q, d); err == nil {
			err = q.PlanPages(ctx, db.PlanPagesParams{DebateID: d.ID, ByID: u.ID})
		}
		if err != nil {
			return err
		}
		out, err = s.pageWatches(ctx, q, d)
		return err
	})
	if err != nil {
		return nil, err
	}
	return api.FollowPages200JSONResponse(out), nil
}
