package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"testing"

	"github.com/google/uuid"

	"elenchi/internal/db"
	"elenchi/internal/pg"
	"elenchi/internal/pipeline"
	"elenchi/internal/queue"
	"elenchi/internal/recheck"
	"elenchi/internal/store"
	"elenchi/internal/webpage"
)

// theWeb gives the text of each address.
type theWeb map[string]string

func (w theWeb) Copy(_ context.Context, address string) (webpage.Page, error) {
	text, ok := w[address]
	if !ok {
		return webpage.Page{}, fmt.Errorf("%w: %w", webpage.ErrUnreachable, webpage.ErrGone)
	}
	return webpage.Page{URL: address, ContentType: "text/html; charset=utf-8", Data: []byte("<main><p>" + text + "</p></main>")}, nil
}

func TestPagesReadAgain(t *testing.T) {
	hs := handles("ana", "ben", "cleo")
	ana, ben, cleo := hs[0], hs[1], hs[2]
	ctx, web := context.Background(), theWeb{}
	var st *store.Store
	h := devServerOf(t, func(s *Server) { st, s.Pages = s.Store, web })
	type reading struct {
		Outcome, Trouble, Passage, Finding, By, URL string
		Missing                                     []string
		ByPerson                                    bool `json:"by_person"`
	}
	type view struct {
		Facts []struct {
			ID, Kind, Text, URL string
			Reading             bool
			Readings            []reading
			Change              *reading
			ToReview            bool `json:"to_review"`
			Claims              []struct{ ID, Text, Why string }
			Sentences           []string
			Due                 *struct {
				On, Why string
				Past    bool
			}
			Rulings []struct {
				Holds    bool
				Note, By string
			}
		}
		MayRead bool   `json:"may_read"`
		MayFind bool   `json:"may_find"`
		By      string `json:"followed_by"`
	}
	var d idOnly
	call(t, h, ana, "POST", "/api/v1/debates", js(map[string]any{"title": "Trams", "question": "Should trams be free?", "kind": "DELIBERATION", "language": "en", "participants": "MODELS", "answers": []string{"Trams should be free"}}), 201, &d)
	base := "/api/v1/debates/" + d.ID
	see := func(user string) (v view) {
		t.Helper()
		call(t, h, user, "GET", base+"/watches", "", 200, &v)
		return v
	}
	if v := see(ana); v.Facts == nil || len(v.Facts) != 0 || v.MayRead || !v.MayFind {
		t.Errorf("no fact yet: %+v", v)
	}
	refused(t, h, refusedCase{ana, "POST", base + "/watches/readings", "", 409, "no_page"})

	var made struct {
		Exchange struct{ ID string }
		Secret   string
	}
	call(t, h, ana, "POST", base+"/exchanges", `{"model":"Model X","max_turns":6}`, 201, &made)
	const free, cost = "https://example.org/free", "https://example.org/cost"
	asModel(t, h, made.Secret, "POST", "/api/v1/llm/exchange/situation", js(map[string]any{"missing": []string{}, "facts": []map[string]string{
		{"kind": "SCALE", "text": "In 2025, 38 cities had free trams. The next count is due in June 2031.", "url": free, "source": "Transport office"}}}), 200, nil)
	debate, answer := uuid.MustParse(d.ID), uuid.MustParse(statementsOf(t, h, d.ID)[0])
	if err := st.Q.AddFactCheck(ctx, db.AddFactCheckParams{ID: uuid.New(), DebateID: debate, ExchangeID: uuid.MustParse(made.Exchange.ID), StatementID: answer, CheckedAs: answer, Turn: 1,
		Fact: "It costs 40 million", Verdict: "CONTRADICTED", Finding: "The page says 52 million.", SourceUrl: pg.Text(cost), SourceTitle: pg.Text("City accounts")}); err != nil {
		t.Fatal(err)
	}

	refused(t, h, refusedCase{ben, "POST", base + "/watches/readings", "", 403, "cannot_recheck"})
	call(t, h, "", "POST", base+"/watches/readings", "", 401, nil)
	if v := see(ben); len(v.Facts) != 2 || v.MayRead || v.MayFind || v.Facts[0].Kind != "STARTING_FACT" || v.Facts[1].Kind != "CHECK" || v.Facts[1].URL != cost {
		t.Fatalf("seen by another: %+v", v)
	}

	// again has the pages read, as the worker does; the hour that has to pass is taken away.
	reader := &pipeline.PageReader{Store: st, Reader: recheck.Reader{Pages: web}}
	again := func() view {
		t.Helper()
		if _, err := st.Pool.Exec(ctx, `UPDATE page_reading SET read_at = read_at - interval '2 hours' WHERE watch_id IN (SELECT id FROM page_watch WHERE debate_id = $1)`, debate); err != nil {
			t.Fatal(err)
		}
		var v view
		call(t, h, ana, "POST", base+"/watches/readings", "", 202, &v)
		for _, f := range v.Facts {
			if !f.Reading {
				t.Errorf("not on its way: %+v", f)
			}
			payload, _ := json.Marshal(pipeline.ReadingPayload{WatchID: uuid.MustParse(f.ID)})
			var jobs int
			if err := st.Pool.QueryRow(ctx, `SELECT count(*) FROM job WHERE kind = $1 AND payload->>'watch_id' = $2`, queue.KindReading, f.ID).Scan(&jobs); err != nil || jobs == 0 {
				t.Fatalf("jobs: %d %v", jobs, err)
			}
			refused(t, h, refusedCase{ana, "POST", base + "/watches/readings", "", 409, "read_lately"})
			if _, err := reader.Handle(ctx, db.Job{Payload: payload}); err != nil {
				t.Fatal(err)
			}
		}
		return see(ana)
	}
	web[free], web[cost] = "There are 38 cities with free trams.", "It cost 52 million."
	v := again()
	if a, b := v.Facts[0], v.Facts[1]; a.Reading || len(a.Readings) != 1 || a.Readings[0].Outcome != "SAME" || a.Readings[0].Passage != web[free] || a.Readings[0].ByPerson || b.Readings[0].Outcome != "SAME" {
		t.Fatalf("first: %+v", v)
	}
	refused(t, h, refusedCase{ana, "POST", base + "/watches/readings", "", 409, "read_lately"})
	web[free] = "There are 41 cities with free trams."
	delete(web, cost)
	v = again()
	if a, b := v.Facts[0].Readings[0], v.Facts[1].Readings[0]; a.Outcome != "MISSING" || len(a.Missing) != 1 || a.Missing[0] != "38" || b.Outcome != "UNVERIFIABLE" || b.Trouble != "GONE" {
		t.Errorf("later: %+v", v)
	}

	asModel(t, h, made.Secret, "POST", "/api/v1/llm/exchange/turns", `{"number":1}`, 200, nil)
	asModel(t, h, made.Secret, "POST", "/api/v1/llm/debates/"+d.ID+"/proposals", js(map[string]any{"kind": "REASON", "target": answer, "text": "More people take them in the 38 cities that tried"}), 201, nil)

	// The claims that give the same figures are found, and a person corrects that.
	v = see(ana)
	if a, b := v.Facts[0], v.Facts[1]; !a.ToReview || a.Change == nil || a.Change.Outcome != "MISSING" || len(a.Claims) != 1 || a.Claims[0].Why != "FIGURES" ||
		a.Due == nil || a.Due.On != "2031-06-01" || a.Due.Past || len(b.Claims) != 1 || b.Claims[0].Why != "CHECKED" || b.Due != nil {
		t.Fatalf("what rests on them: %+v", v)
	}
	reason := v.Facts[0].Claims[0].ID
	use := func(user, claim string, used bool, code int) {
		t.Helper()
		v = view{}
		call(t, h, user, "PUT", base+"/watches/"+see(ana).Facts[0].ID+"/claims/"+claim, js(map[string]bool{"used": used}), code, &v)
	}
	use(ben, reason, false, 403)
	use(ana, uuid.NewString(), true, 404)
	if use(ana, reason, false, 200); len(v.Facts[0].Claims) != 0 {
		t.Errorf("taken away: %+v", v.Facts[0].Claims)
	}
	if use(ana, answer.String(), true, 200); len(v.Facts[0].Claims) != 1 || v.Facts[0].Claims[0].Why != "PERSON" || v.Facts[0].Claims[0].ID != answer.String() {
		t.Errorf("added: %+v", v.Facts[0].Claims)
	}

	// Once the debate is concluded, its facts are still looked after, and nothing else changes in it.
	call(t, h, ana, "POST", base+"/conclusions", js(map[string]string{"snapshot_hash": synthesisOf(t, h, ana, d.ID, "").Hash}), 201, nil)
	hash := synthesisOf(t, h, ana, d.ID, "").Hash
	again()
	at := base + "/watches/" + v.Facts[0].ID + "/readings"
	found := func(more ...string) string {
		m := map[string]string{"outcome": "UPDATED", "finding": "41 cities now", "url": free, "value": "41 cities"}
		for i := 0; i < len(more); i += 2 {
			m[more[i]] = more[i+1]
		}
		return js(m)
	}
	refused(t, h, refusedCase{ben, "POST", at, found(), 403, "cannot_recheck"})
	refused(t, h, refusedCase{ana, "POST", at, found("url", "http://localhost/x"), 400, "not_a_page"})
	refused(t, h, refusedCase{ana, "POST", at, found("outcome", "MISSING"), 400, "invalid_request"})
	refused(t, h, refusedCase{ana, "POST", at, found("finding", "   "), 400, "invalid_text"})
	refused(t, h, refusedCase{ana, "POST", base + "/watches/" + uuid.NewString() + "/readings", found(), 404, "not_found"})
	call(t, h, ana, "POST", at, found(), 201, &v)
	if r := v.Facts[0].Readings[0]; r.Outcome != "UPDATED" || r.By != ana || !r.ByPerson || r.Finding != "41 cities now" {
		t.Errorf("found: %+v", r)
	}
	rule := base + "/watches/" + v.Facts[0].ID + "/rulings"
	refused(t, h, refusedCase{ben, "POST", rule, `{"holds":true}`, 403, "cannot_recheck"})
	if !v.Facts[0].ToReview {
		t.Error("nobody decided yet")
	}
	v = view{}
	call(t, h, ana, "POST", rule, `{"holds":true,"note":" Three more cities "}`, 201, &v)
	if f := v.Facts[0]; f.ToReview || f.Change == nil || len(f.Rulings) != 1 || !f.Rulings[0].Holds || f.Rulings[0].Note != "Three more cities" || f.Rulings[0].By != ana {
		t.Errorf("decided: %+v", f)
	}
	if v = again(); v.Facts[0].ToReview {
		t.Errorf("the same change is no news: %+v", v.Facts[0])
	}
	if synthesisOf(t, h, ana, d.ID, "").Hash != hash {
		t.Error("the debate changed")
	}

	// Who deletes their account takes their words with them.
	call(t, h, ana, "DELETE", "/api/v1/users/me", "", 202, nil)
	f := see(cleo).Facts[0]
	i := slices.IndexFunc(f.Readings, func(r reading) bool { return r.ByPerson })
	if r := f.Readings[i]; r.Outcome != "UPDATED" || r.By != "" || r.Finding != "" || len(f.Rulings) != 1 || f.Rulings[0].Note != "" || f.Rulings[0].By != "" {
		t.Errorf("after the account: %+v", f)
	}
}

// The pages of a private debate are not opened: the sites would learn what the group talks about.
func TestPrivatePagesStayClosed(t *testing.T) {
	ana := handles("ana")[0]
	h := devServerOf(t, func(s *Server) { s.Pages = theWeb{} })
	var g groupView
	call(t, h, ana, "POST", "/api/v1/groups", `{"name":"Class 4B","description":"Civics"}`, 201, &g)
	var d idOnly
	call(t, h, ana, "POST", "/api/v1/debates", js(map[string]string{"title": "Homework", "question": "Should homework be optional?", "kind": "DELIBERATION", "group_id": g.ID, "visibility": "PRIVATE"}), 201, &d)
	refused(t, h, refusedCase{ana, "POST", "/api/v1/debates/" + d.ID + "/watches/readings", "", 409, "private_debate"})
	h = devServer(t)
	refused(t, h, refusedCase{ana, "POST", "/api/v1/debates/" + d.ID + "/watches/readings", "", 503, "pages_off"})
}

// Who follows a debate is told once that a page changed, and when a fact comes to its day.
func TestDebateIsFollowed(t *testing.T) {
	hs := handles("ana", "ben")
	ana, ben := hs[0], hs[1]
	ctx, web := context.Background(), theWeb{}
	var st *store.Store
	h := devServerOf(t, func(s *Server) { st, s.Pages = s.Store, web })
	var d idOnly
	call(t, h, ana, "POST", "/api/v1/debates", js(map[string]any{"title": "Trams", "question": "Should trams be free?", "kind": "DELIBERATION", "language": "en", "participants": "MODELS", "answers": []string{"Trams should be free"}}), 201, &d)
	base := "/api/v1/debates/" + d.ID
	var made struct{ Secret string }
	call(t, h, ana, "POST", base+"/exchanges", `{"model":"Model X","max_turns":6}`, 201, &made)
	const page = "https://example.org/free"
	asModel(t, h, made.Secret, "POST", "/api/v1/llm/exchange/situation", js(map[string]any{"missing": []string{}, "facts": []map[string]string{
		{"kind": "SCALE", "text": "38 cities have free trams, until June 2031.", "url": page, "source": "Transport office"}}}), 200, nil)
	call(t, h, ben, "PUT", base+"/watches/plan", `{"monthly":true}`, 403, nil)
	var v struct {
		By string `json:"followed_by"`
	}
	call(t, h, ana, "PUT", base+"/watches/plan", `{"monthly":true}`, 200, &v)
	if v.By != ana {
		t.Errorf("followed by %q", v.By)
	}
	// The agent that writes a claim says which fact it rests on, even without its figures.
	type watches struct {
		Facts []struct {
			ID     string
			Claims []struct{ Text, Why string }
		}
	}
	var w watches
	call(t, h, ana, "GET", base+"/watches", "", 200, &w)
	asModel(t, h, made.Secret, "POST", "/api/v1/llm/exchange/turns", `{"number":1}`, 200, nil)
	reason := map[string]any{"kind": "REASON", "target": statementsOf(t, h, d.ID)[0], "text": "It works where it was tried", "facts": []string{uuid.NewString()}}
	if got := asModel(t, h, made.Secret, "POST", "/api/v1/llm/debates/"+d.ID+"/proposals", js(reason), 400, nil); got != "unknown_fact" {
		t.Errorf("a fact from elsewhere: %s", got)
	}
	reason["facts"] = []string{w.Facts[0].ID}
	asModel(t, h, made.Secret, "POST", "/api/v1/llm/debates/"+d.ID+"/proposals", js(reason), 201, nil)
	call(t, h, ana, "GET", base+"/watches", "", 200, &w)
	if c := w.Facts[0].Claims; len(c) != 1 || c[0].Why != "AGENT" || c[0].Text != "It works where it was tried" {
		t.Errorf("used by: %+v", c)
	}

	follower := &pipeline.Follower{Store: st, Pages: true, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	reader := &pipeline.PageReader{Store: st, Reader: recheck.Reader{Pages: web}}
	pass := func() (asked bool) { // a month
		t.Helper()
		for _, sql := range []string{`UPDATE page_plan SET next_at = next_at - interval '32 days' WHERE debate_id = $1`,
			`UPDATE page_reading SET read_at = read_at - interval '32 days' WHERE watch_id IN (SELECT id FROM page_watch WHERE debate_id = $1)`} {
			if _, err := st.Pool.Exec(ctx, sql, d.ID); err != nil {
				t.Fatal(err)
			}
		}
		if err := follower.Look(ctx); err != nil {
			t.Fatal(err)
		}
		var id uuid.UUID
		if err := st.Pool.QueryRow(ctx, `SELECT id, asked_at IS NOT NULL FROM page_watch WHERE debate_id = $1`, d.ID).Scan(&id, &asked); err != nil {
			t.Fatal(err)
		}
		if asked {
			payload, _ := json.Marshal(pipeline.ReadingPayload{WatchID: id})
			if _, err := reader.Handle(ctx, db.Job{Payload: payload}); err != nil {
				t.Fatal(err)
			}
		}
		return asked
	}
	told := func(what string, want int) {
		t.Helper()
		if n := notified(t, h, ana, what); n != want {
			t.Errorf("%s: %d, want %d", what, n, want)
		}
	}
	web[page] = "38 cities have free trams."
	if !pass() {
		t.Fatal("not read")
	}
	told("FACT_CHANGED", 0)
	if err := follower.Look(ctx); err != nil { // its month is not over
		t.Fatal(err)
	}
	web[page] = "41 cities have free trams."
	pass()
	told("FACT_CHANGED", 1)
	call(t, h, ana, "POST", "/api/v1/notifications/read", "{}", 204, nil)
	pass()
	told("FACT_CHANGED", 1) // it was known
	told("FACT_DUE", 0)
	if _, err := st.Pool.Exec(ctx, `UPDATE page_watch SET due_on = current_date WHERE debate_id = $1`, d.ID); err != nil {
		t.Fatal(err)
	}
	pass()
	pass()
	told("FACT_DUE", 1)

	call(t, h, ana, "PUT", base+"/watches/plan", `{"monthly":false}`, 200, nil)
	if pass() {
		t.Error("read while nobody follows it")
	}
}
