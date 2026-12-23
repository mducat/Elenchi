package httpapi

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"elenchi/db/migrations"
	"elenchi/internal/config"
	"elenchi/internal/live"
	"elenchi/internal/store"
)

// platformServer is devServerWith plus live updates and metrics.
func platformServer(t *testing.T, adjust func(*config.Config)) (*Server, http.Handler) {
	t.Helper()
	dbURL := os.Getenv("ELENCHI_TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("set ELENCHI_TEST_DATABASE_URL to run database-backed tests")
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	if _, err := migrations.Apply(ctx, dbURL); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(ctx, dbURL, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	hub := &live.Hub{URL: dbURL, Log: log, Coalesce: 50 * time.Millisecond}
	go hub.Run(ctx)
	s := &Server{Store: st, Log: log, Live: hub,
		Cfg: config.Config{AuthMode: "dev", PublicURL: "http://app.test", WritesPerMinute: 1000, WriteBurst: 1000, SessionTTL: time.Hour}}
	if adjust != nil {
		adjust(&s.Cfg)
	}
	s.Metrics = NewAPIMetrics(s)
	h, err := s.Router()
	if err != nil {
		t.Fatal(err)
	}
	return s, h
}

type groupView struct {
	ID         string `json:"id"`
	InviteCode string `json:"invite_code"`
	MyRole     string `json:"my_role"`
}

type debateView struct {
	ID          string `json:"id"`
	Visibility  string `json:"visibility"`
	GroupName   string `json:"group_name"`
	MyGroupRole string `json:"my_group_role"`
}

func TestPrivateGroupDebates(t *testing.T) {
	hs := handles("teacher", "pupil", "outsider", "helper")
	teacher, pupil, outsider, helper := hs[0], hs[1], hs[2], hs[3]
	_, h := platformServer(t, nil)

	var g groupView
	call(t, h, teacher, "POST", "/api/v1/groups", `{"name":"Class 4B","description":"Civics"}`, 201, &g)
	if g.MyRole != "OWNER" || len(g.InviteCode) < 10 {
		t.Fatalf("creator owns the group and sees its invite: %+v", g)
	}
	if code, e := status(t, h, teacher, "POST", "/api/v1/debates", `{"title":"Private","question":"Is it private?","kind":"INQUIRY","visibility":"PRIVATE"}`); code != 400 || e != "group_required" {
		t.Fatalf("private without a group: %d %s", code, e)
	}
	if code, _ := status(t, h, outsider, "POST", "/api/v1/debates", `{"title":"Intrusion","question":"Can I?","kind":"INQUIRY","group_id":"`+g.ID+`"}`); code != 404 {
		t.Fatalf("non-member creating in a group: %d", code)
	}
	var d debateView
	call(t, h, teacher, "POST", "/api/v1/debates", `{"title":"Class debate","question":"Should homework be optional?","kind":"DELIBERATION","group_id":"`+g.ID+`","visibility":"PRIVATE"}`, 201, &d)
	if d.Visibility != "PRIVATE" || d.GroupName != "Class 4B" || d.MyGroupRole != "OWNER" {
		t.Fatalf("debate view: %+v", d)
	}
	var st idOnly
	call(t, h, teacher, "POST", "/api/v1/debates/"+d.ID+"/statements", `{"text":"Homework widens inequalities","kind":"FACT","language":"en"}`, 201, &st)

	// An outsider learns nothing: not listed, every path 404.
	var list struct{ Items []debateView }
	call(t, h, outsider, "GET", "/api/v1/debates?limit=200", "", 200, &list)
	for _, x := range list.Items {
		if x.ID == d.ID {
			t.Fatal("private debate listed to an outsider")
		}
	}
	for _, p := range []string{"/api/v1/debates/" + d.ID, "/api/v1/debates/" + d.ID + "/graph", "/api/v1/statements/" + st.ID,
		"/api/v1/debates/" + d.ID + "/export", "/api/v1/groups/" + g.ID} {
		if code, _ := status(t, h, outsider, "GET", p, ""); code != 404 {
			t.Fatalf("outsider GET %s: %d", p, code)
		}
	}
	if code, _ := status(t, h, "", "GET", "/api/v1/debates/"+d.ID, ""); code != 404 {
		t.Fatalf("anonymous: %d", code)
	}
	if code, _ := status(t, h, outsider, "POST", "/api/v1/debates/"+d.ID+"/contributions", `{"text":"hi","language":"en"}`); code != 404 {
		t.Fatalf("outsider post: %d", code)
	}
	if code, _ := status(t, h, outsider, "POST", "/api/v1/reports", `{"target_type":"statement","target_id":"`+st.ID+`","reason":"SPAM"}`); code != 404 {
		t.Fatalf("outsider report: %d", code)
	}

	// Joining with the invite code opens it.
	call(t, h, pupil, "POST", "/api/v1/groups/join", `{"code":"`+strings.ToUpper(g.InviteCode)+`"}`, 200, nil)
	call(t, h, pupil, "GET", "/api/v1/debates/"+d.ID, "", 200, nil)
	call(t, h, pupil, "GET", "/api/v1/statements/"+st.ID, "", 200, nil)
	var detail struct {
		Group   groupView
		Members []struct{ Handle, Role string }
		Debates []debateView
	}
	call(t, h, pupil, "GET", "/api/v1/groups/"+g.ID, "", 200, &detail)
	if detail.Group.InviteCode != "" || len(detail.Members) != 2 || len(detail.Debates) != 1 {
		t.Fatalf("member view (no invite for plain members): %+v", detail)
	}
	if code, e := status(t, h, pupil, "POST", "/api/v1/groups/"+g.ID+"/invite", ""); code != 403 || e != "group_moderators_only" {
		t.Fatalf("member rotating invite: %d %s", code, e)
	}
	// The last owner cannot leave.
	var me struct{ ID string }
	call(t, h, teacher, "GET", "/api/v1/users/me", "", 200, &me)
	if code, e := status(t, h, teacher, "DELETE", "/api/v1/groups/"+g.ID+"/members/"+me.ID, ""); code != 409 || e != "last_owner" {
		t.Fatalf("last owner leaving: %d %s", code, e)
	}

	// Group moderation: a helper made moderator handles reports on the group's debates only.
	call(t, h, helper, "POST", "/api/v1/groups/join", `{"code":"`+g.InviteCode+`"}`, 200, nil)
	var helperMe struct {
		ID           string
		Capabilities struct {
			Moderate      bool
			ModerateScope string `json:"moderate_scope"`
		}
	}
	call(t, h, helper, "GET", "/api/v1/users/me", "", 200, &helperMe)
	call(t, h, teacher, "POST", "/api/v1/groups/"+g.ID+"/members/"+helperMe.ID, `{"role":"MODERATOR"}`, 204, nil)
	call(t, h, helper, "GET", "/api/v1/users/me", "", 200, &helperMe)
	if !helperMe.Capabilities.Moderate || helperMe.Capabilities.ModerateScope != "groups" {
		t.Fatalf("group moderator capabilities: %+v", helperMe.Capabilities)
	}
	var post struct {
		ContributionID string `json:"contribution_id"`
	}
	call(t, h, pupil, "POST", "/api/v1/debates/"+d.ID+"/contributions", `{"text":"You are all idiots","language":"en"}`, 202, &post)
	var rep idOnly
	call(t, h, teacher, "POST", "/api/v1/reports", `{"target_type":"contribution","target_id":"`+post.ContributionID+`","reason":"HARASSMENT"}`, 201, &rep)
	// A report about a public debate elsewhere is not theirs to see.
	pubD, _, _ := newArgument(t, h, outsider)
	var pubPost struct {
		ContributionID string `json:"contribution_id"`
	}
	call(t, h, outsider, "POST", "/api/v1/debates/"+pubD+"/contributions", `{"text":"spam spam","language":"en"}`, 202, &pubPost)
	var other idOnly
	call(t, h, pupil, "POST", "/api/v1/reports", `{"target_type":"contribution","target_id":"`+pubPost.ContributionID+`","reason":"SPAM"}`, 201, &other)
	var queue []struct{ ID string }
	call(t, h, helper, "GET", "/api/v1/moderation/reports", "", 200, &queue)
	seen := map[string]bool{}
	for _, r := range queue {
		seen[r.ID] = true
	}
	if !seen[rep.ID] || seen[other.ID] {
		t.Fatalf("group moderator queue must hold their group's reports only: %v", seen)
	}
	if code, e := status(t, h, helper, "POST", "/api/v1/moderation/reports/"+rep.ID+"/actions", `{"action":"SUSPEND","reason":"abusive"}`); code != 403 || e != "platform_moderators_only" {
		t.Fatalf("group moderator suspending: %d %s", code, e)
	}
	if code, _ := status(t, h, helper, "POST", "/api/v1/moderation/reports/"+other.ID+"/actions", `{"action":"HIDE","reason":"spam"}`); code != 404 {
		t.Fatalf("group moderator acting outside the group: %d", code)
	}
	call(t, h, helper, "POST", "/api/v1/moderation/reports/"+rep.ID+"/actions", `{"action":"HIDE","reason":"insult"}`, 201, nil)
}

func TestExportAndClaimReviewImport(t *testing.T) {
	hs := handles("author", "critic")
	author, critic := hs[0], hs[1]
	_, h := platformServer(t, nil)
	d, concl, inf := newArgument(t, h, author)
	var obj idOnly
	call(t, h, critic, "POST", "/api/v1/debates/"+d+"/statements", `{"text":"A recession hit at the same time","kind":"FACT","language":"en"}`, 201, &obj)
	call(t, h, critic, "POST", "/api/v1/conflicts", `{"debate_id":"`+d+`","kind":"UNDERCUT","source_statement_id":"`+obj.ID+`","target_inference_id":"`+inf+`","rationale":"another cause explains the fall"}`, 201, nil)

	var aif struct {
		Nodes []struct{ NodeID, Text, Type string }
		Edges []struct{ FromID, ToID string }
	}
	call(t, h, critic, "GET", "/api/v1/debates/"+d+"/export?format=aif", "", 200, &aif)
	types := map[string]int{}
	for _, n := range aif.Nodes {
		types[n.Type]++
	}
	if types["I"] != 4 || types["RA"] != 1 || types["CA"] != 1 || len(aif.Edges) != 5 {
		t.Fatalf("AIF shape: %v, %d edges", types, len(aif.Edges))
	}
	var ld struct {
		Context map[string]any   `json:"@context"`
		Graph   []map[string]any `json:"@graph"`
	}
	call(t, h, critic, "GET", "/api/v1/debates/"+d+"/export?format=jsonld", "", 200, &ld)
	if ld.Context["aif"] == nil || len(ld.Graph) < 7 {
		t.Fatalf("JSON-LD: %d nodes, context %v", len(ld.Graph), ld.Context)
	}

	review := `{"@context":"https://schema.org","@type":"ClaimReview","url":"https://factcheck.example/emissions",
	  "claimReviewed":"The measure reduced emissions","author":{"@type":"Organization","name":"Example Checks"},
	  "datePublished":"2026-03-01","reviewRating":{"@type":"Rating","ratingValue":1,"bestRating":5,"worstRating":1,"alternateName":"Mostly false"}}`
	var res struct {
		StatementID string `json:"statement_id"`
		Role        string
		Rating      string
		Created     bool
	}
	call(t, h, critic, "POST", "/api/v1/debates/"+d+"/import/claimreview", review, 201, &res)
	if res.StatementID != concl || res.Role != "CONTESTS" || res.Created || res.Rating != "Mostly false" {
		t.Fatalf("existing claim matched and contested: %+v (conclusion %s)", res, concl)
	}
	graph := `{"@graph":[{"@type":"WebPage"},{"@type":["ClaimReview"],"claimReviewed":"Bus ridership doubled in 2025",
	  "reviewRating":{"ratingValue":"5","bestRating":"5"}}]}`
	call(t, h, critic, "POST", "/api/v1/debates/"+d+"/import/claimreview", graph, 201, &res)
	if !res.Created || res.Role != "SUPPORTS" || res.Rating != "5/5" {
		t.Fatalf("new claim from @graph, numeric rating: %+v", res)
	}
	if code, e := status(t, h, critic, "POST", "/api/v1/debates/"+d+"/import/claimreview", `{"@type":"NewsArticle"}`); code != 422 || e != "not_a_claimreview" {
		t.Fatalf("not a ClaimReview: %d %s", code, e)
	}
	if code, _ := status(t, h, critic, "POST", "/api/v1/debates/"+d+"/import/claimreview",
		`{"@type":"ClaimReview","claimReviewed":"x y z","url":"javascript:alert(1)"}`); code != 400 {
		t.Fatalf("unsafe url accepted: %d", code)
	}
}

func TestRatingRole(t *testing.T) {
	for _, c := range []struct {
		label string
		v, b  any
		want  string
	}{
		{"False", nil, nil, "CONTESTS"}, {"Pants on Fire!", nil, nil, "CONTESTS"}, {"Half True", nil, nil, "CONTEXT"},
		{"Mostly True", nil, nil, "SUPPORTS"}, {"Faux", nil, nil, "CONTESTS"}, {"Vrai", nil, nil, "SUPPORTS"},
		{"Trompeur", nil, nil, "CONTESTS"}, {"Missing context", nil, nil, "CONTEXT"}, {"Not true", nil, nil, "CONTESTS"},
		{"", 1.0, 5.0, "CONTESTS"}, {"", "4.5", "5", "SUPPORTS"}, {"", 3.0, 5.0, "CONTEXT"}, {"", nil, nil, "CONTEXT"},
	} {
		if got := ratingRole(c.label, c.v, c.b, nil); got != c.want {
			t.Errorf("%q %v/%v: %s, want %s", c.label, c.v, c.b, got, c.want)
		}
	}
}

func TestLiveDebateEvents(t *testing.T) {
	author := handles("live")[0]
	_, h := platformServer(t, nil)
	var d idOnly
	call(t, h, author, "POST", "/api/v1/debates", `{"title":"Live","question":"Does it stream?","kind":"INQUIRY"}`, 201, &d)
	srv := httptest.NewServer(h)
	defer srv.Close()
	req, _ := http.NewRequest("GET", srv.URL+"/api/v1/debates/"+d.ID+"/events", nil)
	req.Header.Set(DevUserHeader, author)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	resp, err := http.DefaultClient.Do(req.WithContext(ctx))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Fatalf("content type %q", ct)
	}
	lines := bufio.NewScanner(resp.Body)
	waitFor := func(prefix string) string {
		for lines.Scan() {
			if strings.HasPrefix(lines.Text(), prefix) {
				return lines.Text()
			}
		}
		t.Fatalf("stream ended before %q: %v", prefix, lines.Err())
		return ""
	}
	waitFor("event: ready")
	time.Sleep(200 * time.Millisecond) // the listener is up before the write
	call(t, h, author, "POST", "/api/v1/debates/"+d.ID+"/statements", `{"text":"A live claim","kind":"FACT","language":"en"}`, 201, nil)
	waitFor("event: change")
	data := waitFor("data: ")
	var c struct {
		Debate string
		What   []string
	}
	if err := json.Unmarshal([]byte(strings.TrimPrefix(data, "data: ")), &c); err != nil || c.Debate != d.ID || len(c.What) == 0 {
		t.Fatalf("change payload %q: %+v %v", data, c, err)
	}
}

func TestMetricsEndpoints(t *testing.T) {
	hs := handles("admin", "user")
	admin, user := hs[0], hs[1]
	_, h := platformServer(t, func(c *config.Config) {
		c.AdminHandles, c.MetricsToken = []string{admin}, "s3cret"
		c.LLMPrices = map[string][2]float64{"heuristic-v1": {1, 2}}
	})
	call(t, h, user, "GET", "/api/v1/debates", "", 200, nil)
	if w := do(h, req{method: "GET", path: "/metrics"}); w.Code != 401 {
		t.Fatalf("metrics without the token: %d", w.Code)
	}
	w := do(h, req{method: "GET", path: "/metrics", header: map[string]string{"Authorization": "Bearer s3cret"}})
	body := w.Body.String()
	for _, want := range []string{`elenchi_http_requests_total{route="/api/v1/debates",method="GET",code="200"}`,
		"# TYPE elenchi_http_request_duration_seconds histogram", "elenchi_extraction_acceptance_ratio", "elenchi_metrics_collection_errors 0"} {
		if !strings.Contains(body, want) {
			t.Fatalf("metrics missing %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, "/api/v1/debates/") {
		t.Fatal("raw paths (with ids) must not become labels")
	}
	if code, e := status(t, h, user, "GET", "/api/v1/admin/metrics", ""); code != 403 || e != "admins_only" {
		t.Fatalf("non-admin metrics: %d %s", code, e)
	}
	var pm struct {
		Extraction struct{ Reviewed int }
		Queue      []struct{ Kind string }
	}
	call(t, h, admin, "GET", "/api/v1/admin/metrics", "", 200, &pm)
	if w.Header().Get("traceparent") == "" && do(h, req{method: "GET", path: "/healthz"}).Header().Get("traceparent") == "" {
		t.Fatal("responses carry a traceparent")
	}
}
