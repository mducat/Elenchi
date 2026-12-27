package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"elenchi/internal/db"
	"elenchi/internal/pipeline"
	"elenchi/internal/recheck"
	"elenchi/internal/store"
)

func TestPredictionPage(t *testing.T) {
	hs := handles("ana", "ben")
	ana, ben := hs[0], hs[1]
	const page = "https://example.org/figures"
	ctx, web := context.Background(), theWeb{page: "In 2027, 84,000 homes were renovated with public money."}
	var st *store.Store
	h := devServerOf(t, func(s *Server) { st, s.Pages = s.Store, web })
	type obj = map[string]any
	type view struct {
		Predictions []struct {
			ID    string
			Opens bool `json:"opens_page"`
			May   bool `json:"can_open_page"`
			Page  *struct{ URL, Passage, Trouble string }
		}
	}
	var x view
	do := func(who, method, path string, body any) {
		t.Helper()
		x = view{}
		call(t, h, who, method, path, js(body), 200, &x)
	}
	var d idOnly
	call(t, h, ana, "POST", "/api/v1/debates", js(obj{"title": "Homes", "question": "How to renovate homes?", "kind": "DELIBERATION", "language": "en"}), 201, &d)
	path := "/api/v1/debates/" + d.ID + "/predictions"
	due := time.Now().UTC().AddDate(0, 0, 200).Format(time.DateOnly)
	do(ana, "POST", path, obj{"past": false, "measure": "Homes renovated with public money in 2027", "unit": "homes", "margin": 0, "due": due, "void_if": "the help is over", "url": page})
	id := x.Predictions[0].ID
	one := path + "/" + id
	do(ana, "POST", one+"/forecasts", obj{"side": "Help", "low": 150000, "why": "it costs less"})
	do(ana, "POST", one+"/forecasts", obj{"side": "Oblige", "high": 90000, "why": "nobody has to"})
	refused(t, h, refusedCase{ana, "PUT", one + "/page", `{"on":true}`, 409, "nothing_awaited"})
	do(ana, "POST", one+"/seal", obj{})
	if p := x.Predictions[0]; !p.May || p.Opens || p.Page != nil {
		t.Fatalf("off unless somebody asks: %+v", p)
	}
	refused(t, h, refusedCase{ben, "PUT", one + "/page", `{"on":true}`, 403, "not_runner"})

	exec := func(sql string) {
		t.Helper()
		if _, err := st.Pool.Exec(ctx, sql, uuid.MustParse(id)); err != nil {
			t.Fatal(err)
		}
	}
	follower := &pipeline.Follower{Store: st, Pages: true, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	reader := &pipeline.PageReader{Store: st, Reader: recheck.Reader{Pages: web}}
	look := func(want bool) {
		t.Helper()
		if err := follower.Look(ctx); err != nil {
			t.Fatal(err)
		}
		var asked bool
		if err := st.Pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM page_watch WHERE id = $1 AND asked_at IS NOT NULL)`, uuid.MustParse(id)).Scan(&asked); err != nil {
			t.Fatal(err)
		}
		if asked != want {
			t.Fatalf("asked: %v, want %v", asked, want)
		}
		if asked {
			payload, _ := json.Marshal(pipeline.ReadingPayload{WatchID: uuid.MustParse(id)})
			if _, err := reader.Handle(ctx, db.Job{Payload: payload}); err != nil {
				t.Fatal(err)
			}
		}
		x = view{}
		call(t, h, ana, "GET", path, "", 200, &x)
	}

	do(ana, "PUT", one+"/page", obj{"on": true})
	if !x.Predictions[0].Opens {
		t.Fatal("asked for")
	}
	look(false) // its date has not come
	do(ana, "PUT", one+"/page", obj{"on": false})
	exec(`UPDATE prediction SET due = current_date WHERE id = $1`)
	look(false) // nobody asks any more
	do(ana, "PUT", one+"/page", obj{"on": true})
	look(true)
	if p := x.Predictions[0]; p.Page == nil || !strings.Contains(p.Page.Passage, "84,000") || p.Opens || p.May {
		t.Fatalf("opened: %+v", p)
	}
	if n := notified(t, h, ana, "PREDICTION_DUE"); n != 1 {
		t.Errorf("told %d times", n)
	}
	look(false) // once

	delete(web, page)
	exec(`UPDATE page_reading SET read_at = read_at - interval '2 hours' WHERE watch_id = $1`)
	do(ana, "PUT", one+"/page", obj{"on": true})
	look(true)
	if p := x.Predictions[0]; p.Page == nil || p.Page.Trouble != "GONE" {
		t.Fatalf("gone: %+v", p)
	}

	// A debate that became private: the sites would learn what it is about.
	exec(`UPDATE page_reading SET read_at = read_at - interval '2 hours' WHERE watch_id = $1`)
	do(ana, "PUT", one+"/page", obj{"on": true})
	var g idOnly
	call(t, h, ana, "POST", "/api/v1/groups", `{"name":"Class 4B"}`, 201, &g)
	if _, err := st.Pool.Exec(ctx, `UPDATE debate SET visibility = 'PRIVATE', group_id = $2 WHERE id = $1`, uuid.MustParse(d.ID), uuid.MustParse(g.ID)); err != nil {
		t.Fatal(err)
	}
	look(false)
	refused(t, h, refusedCase{ana, "PUT", one + "/page", `{"on":true}`, 409, "private_debate"})
}
