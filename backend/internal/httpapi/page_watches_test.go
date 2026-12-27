package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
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
		}
		MayRead bool `json:"may_read"`
		MayFind bool `json:"may_find"`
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
		{"kind": "SCALE", "text": "In 2025, 38 cities had free trams.", "url": free, "source": "Transport office"}}}), 200, nil)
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
	asModel(t, h, made.Secret, "POST", "/api/v1/llm/debates/"+d.ID+"/proposals", js(map[string]any{"kind": "REASON", "target": answer, "text": "More people would take them"}), 201, nil)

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
	if synthesisOf(t, h, ana, d.ID, "").Hash != hash {
		t.Error("the debate changed")
	}

	// Who deletes their account takes their words with them.
	call(t, h, ana, "DELETE", "/api/v1/users/me", "", 202, nil)
	if r := see(cleo).Facts[0].Readings[0]; r.Outcome != "UPDATED" || r.By != "" || r.Finding != "" || !r.ByPerson {
		t.Errorf("after the account: %+v", r)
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
