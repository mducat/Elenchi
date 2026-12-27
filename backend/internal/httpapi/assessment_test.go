package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	migrations "elenchi/db/migrations"
	"elenchi/internal/config"
	"elenchi/internal/store"
)

func devServer(t *testing.T) http.Handler { return devServerWith(t, nil) }

// devServerWith lets a test adjust the configuration (e.g. the review policy).
func devServerWith(t *testing.T, adjust func(*config.Config)) http.Handler {
	return devServerOf(t, func(s *Server) {
		if adjust != nil {
			adjust(&s.Cfg)
		}
	})
}

// oneConnection has a server work with a single connection to the database: what asks for a second one inside a transaction
// then waits for ever, as it would with a few connections and enough readers.
func oneConnection(dbURL string) string {
	if strings.Contains(dbURL, "?") {
		return dbURL + "&pool_max_conns=1"
	}
	return dbURL + "?pool_max_conns=1"
}

// devServerOf lets a test adjust the server itself.
func devServerOf(t *testing.T, adjust func(*Server)) http.Handler {
	dbURL := os.Getenv("ELENCHI_TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("set ELENCHI_TEST_DATABASE_URL to run database-backed tests")
	}
	ctx := context.Background()
	if _, err := migrations.Apply(ctx, dbURL); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(ctx, oneConnection(dbURL), false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	s := &Server{Store: st, Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Cfg: config.Config{AuthMode: "dev", PublicURL: "http://app.test", WritesPerMinute: 1000, WriteBurst: 1000, SessionTTL: time.Hour}}
	adjust(s)
	h, err := s.Router()
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// call performs a JSON request as `user` (dev mode) and decodes the response into out.
func call(t *testing.T, h http.Handler, user, method, path, body string, want int, out any) {
	t.Helper()
	w := do(h, req{method: method, path: path, body: body, header: map[string]string{DevUserHeader: user}})
	if w.Code != want {
		t.Fatalf("%s %s as %s: %d (want %d) %s", method, path, user, w.Code, want, w.Body)
	}
	if out != nil {
		if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
			t.Fatal(err)
		}
	}
}

type idOnly struct {
	ID string `json:"id"`
}

type cqView struct {
	ID               string `json:"id"`
	CatalogID        string `json:"catalog_id"`
	Status           string `json:"status"`
	AnswerAssessment string `json:"answer_assessment"`
	Verdicts         *struct {
		Settles, Partly int
		DoesNotSettle   int `json:"does_not_settle"`
	} `json:"verdicts"`
	MyVerdict string `json:"my_verdict"`
}

func TestAnswerAssessment(t *testing.T) {
	h := devServer(t)
	var d, p, c idOnly
	call(t, h, "martin", "POST", "/api/v1/debates", `{"title":"Assessment test","question":"Does the tax work?","kind":"INQUIRY"}`, 201, &d)
	call(t, h, "martin", "POST", "/api/v1/debates/"+d.ID+"/statements", `{"text":"Emissions fell after the tax","kind":"FACT","language":"en"}`, 201, &p)
	call(t, h, "martin", "POST", "/api/v1/debates/"+d.ID+"/statements", `{"text":"The tax reduced emissions","kind":"FACT","language":"en"}`, 201, &c)
	var inf idOnly
	call(t, h, "martin", "POST", "/api/v1/debates/"+d.ID+"/inferences",
		`{"scheme":"causal_reasoning","premise_ids":["`+p.ID+`"],"conclusion_id":"`+c.ID+`"}`, 201, &inf)

	var cqs []cqView
	call(t, h, "martin", "GET", "/api/v1/debates/"+d.ID+"/critical-questions", "", 200, &cqs)
	var q cqView
	for _, x := range cqs {
		if x.CatalogID == "cr_counterfactual" {
			q = x
		}
	}
	if q.ID == "" {
		t.Fatal("catalog question missing")
	}
	assess := func(user, verdict string, want int) cqView {
		var out cqView
		call(t, h, user, "POST", "/api/v1/critical-questions/"+q.ID+"/assessments", `{"verdict":"`+verdict+`"}`, want, &out)
		return out
	}

	// Nothing to assess yet.
	assess("leroy", "SETTLES", http.StatusConflict)

	call(t, h, "dubois", "POST", "/api/v1/critical-questions/"+q.ID+"/answers",
		`{"mode":"ANSWER","answer":{"text":"A synthetic-control study estimates an 11% reduction","kind":"FACT","language":"en"}}`, 200, &q)
	if q.Status != "ANSWERED" || q.AnswerAssessment != "UNASSESSED" {
		t.Fatalf("after answer: %+v", q)
	}

	assess("dubois", "SETTLES", http.StatusForbidden) // no self-assessment

	q = assess("leroy", "DOES_NOT_SETTLE", 200)
	if q.Status != "OPEN" || q.AnswerAssessment != "NOT_SETTLED" || q.MyVerdict != "DOES_NOT_SETTLE" {
		t.Fatalf("a unanimous 'does not settle' should reopen: %+v", q)
	}

	q = assess("martin", "SETTLES", 200)
	if q.Status != "ANSWERED" || q.AnswerAssessment != "DISPUTED" || q.Verdicts.Settles != 1 || q.Verdicts.DoesNotSettle != 1 {
		t.Fatalf("disagreement should be DISPUTED: %+v", q)
	}

	q = assess("leroy", "SETTLES", 200) // a person can change their verdict
	if q.AnswerAssessment != "SETTLED" || q.Verdicts.Settles != 2 || q.Verdicts.DoesNotSettle != 0 {
		t.Fatalf("agreement should be SETTLED: %+v", q)
	}

	// Others see the counts but not someone else's verdict as theirs.
	call(t, h, "zoe", "GET", "/api/v1/debates/"+d.ID+"/critical-questions", "", 200, &cqs)
	for _, x := range cqs {
		if x.ID == q.ID && (x.MyVerdict != "" || x.Verdicts == nil || x.Verdicts.Settles != 2) {
			t.Fatalf("viewer sees %+v", x)
		}
	}
}
