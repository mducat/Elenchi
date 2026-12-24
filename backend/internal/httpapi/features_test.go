package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"elenchi/internal/config"
)

// Handles unique to one test run (the test database persists between runs).
func handles(names ...string) []string {
	sfx := strings.ReplaceAll(uuid.New().String()[:6], "-", "")
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = n + sfx
	}
	return out
}

// status performs a request and returns the HTTP status and decoded error code.
func status(t *testing.T, h http.Handler, user, method, path, body string) (int, string) {
	t.Helper()
	w := do(h, req{method: method, path: path, body: body, header: map[string]string{DevUserHeader: user}})
	var e struct{ Code string }
	_ = json.Unmarshal(w.Body.Bytes(), &e)
	return w.Code, e.Code
}

type capsView struct {
	Capabilities struct {
		Review       bool
		ReviewReason string `json:"review_reason"`
		Moderate     bool
		Admin        bool
	}
}

// newArgument creates a debate with a proposed argument (two premises → conclusion).
func newArgument(t *testing.T, h http.Handler, author string) (debate, conclusion, inference string) {
	t.Helper()
	var d, p1, p2, c, inf idOnly
	call(t, h, author, "POST", "/api/v1/debates", `{"title":"Feature test","question":"Does the measure work?","kind":"INQUIRY"}`, 201, &d)
	call(t, h, author, "POST", "/api/v1/debates/"+d.ID+"/statements", `{"text":"Emissions fell after the measure","kind":"FACT","language":"en"}`, 201, &p1)
	call(t, h, author, "POST", "/api/v1/debates/"+d.ID+"/statements", `{"text":"Nothing else changed in that period","kind":"FACT","language":"en"}`, 201, &p2)
	call(t, h, author, "POST", "/api/v1/debates/"+d.ID+"/statements", `{"text":"The measure reduced emissions","kind":"FACT","language":"en"}`, 201, &c)
	call(t, h, author, "POST", "/api/v1/debates/"+d.ID+"/inferences",
		`{"scheme":"causal_reasoning","premise_ids":["`+p1.ID+`","`+p2.ID+`"],"conclusion_id":"`+c.ID+`"}`, 201, &inf)
	return d.ID, c.ID, inf.ID
}

func TestReviewPolicy(t *testing.T) {
	hs := handles("author", "newbie", "admin")
	author, newbie, admin := hs[0], hs[1], hs[2]
	h := devServerWith(t, func(c *config.Config) {
		c.ReviewPolicy, c.ReviewMinStatements, c.AdminHandles = "trusted", 2, []string{admin}
	})
	_, _, inf := newArgument(t, h, author)

	var me capsView
	call(t, h, newbie, "GET", "/api/v1/users/me", "", 200, &me)
	if me.Capabilities.Review || !strings.Contains(me.Capabilities.ReviewReason, "2") {
		t.Fatalf("a new account must not review yet, with a reason: %+v", me.Capabilities)
	}
	if code, e := status(t, h, newbie, "POST", "/api/v1/inferences/"+inf+"/review", `{"decision":"VALIDATE"}`); code != 403 || e != "review_not_allowed" {
		t.Fatalf("newbie review: %d %s", code, e)
	}
	// Admin bootstrap by handle, then role assignment.
	call(t, h, admin, "GET", "/api/v1/users/me", "", 200, &me)
	if !me.Capabilities.Admin || !me.Capabilities.Moderate {
		t.Fatalf("bootstrap admin: %+v", me.Capabilities)
	}
	if code, e := status(t, h, newbie, "POST", "/api/v1/admin/roles", `{"handle":"`+newbie+`","role":"ADMIN"}`); code != 403 || e != "admins_only" {
		t.Fatalf("self-promotion: %d %s", code, e)
	}
	call(t, h, admin, "POST", "/api/v1/admin/roles", `{"handle":"`+newbie+`","role":"REVIEWER"}`, 200, nil)
	call(t, h, newbie, "POST", "/api/v1/inferences/"+inf+"/review", `{"decision":"VALIDATE"}`, 200, nil)

	// "reviewers" policy: an active participant without the role is refused.
	h2 := devServerWith(t, func(c *config.Config) { c.ReviewPolicy = "reviewers" })
	_, _, inf2 := newArgument(t, h2, author)
	if code, e := status(t, h2, admin+"x", "POST", "/api/v1/inferences/"+inf2+"/review", `{"decision":"VALIDATE"}`); code != 403 || e != "review_not_allowed" {
		t.Fatalf("reviewers policy: %d %s", code, e)
	}
}

type notifList struct {
	Items []struct {
		ID          string `json:"id"`
		Type        string `json:"type"`
		SubjectID   string `json:"subject_id"`
		StatementID string `json:"statement_id"`
		Text        string `json:"text"`
		ActorHandle string `json:"actor_handle"`
	} `json:"items"`
	Unread         int `json:"unread"`
	AwaitingReview []struct {
		DebateID string `json:"debate_id"`
		Count    int    `json:"count"`
	} `json:"awaiting_review"`
}

func TestNotifications(t *testing.T) {
	h := devServer(t)
	hs := handles("author", "critic", "peer", "watcher")
	author, critic, peer, watcher := hs[0], hs[1], hs[2], hs[3]
	d, concl, inf := newArgument(t, h, author)
	call(t, h, peer, "POST", "/api/v1/inferences/"+inf+"/review", `{"decision":"VALIDATE"}`, 200, nil)

	var src, cf idOnly
	call(t, h, critic, "POST", "/api/v1/debates/"+d+"/statements", `{"text":"Fuel prices doubled in the same period","kind":"FACT","language":"en"}`, 201, &src)
	call(t, h, critic, "POST", "/api/v1/conflicts", `{"debate_id":"`+d+`","kind":"REBUT","source_statement_id":"`+src.ID+
		`","target_statement_id":"`+concl+`","rationale":"Another cause explains the fall"}`, 201, &cf)

	var n notifList
	call(t, h, author, "GET", "/api/v1/notifications", "", 200, &n)
	var objection, validated bool
	for _, it := range n.Items {
		if it.Type == "OBJECTION" && it.SubjectID == cf.ID {
			objection = it.StatementID == concl && it.Text == "Fuel prices doubled in the same period" && it.ActorHandle == critic
		}
		if it.Type == "PROPOSAL_VALIDATED" && it.SubjectID == inf {
			validated = true
		}
	}
	if !objection || !validated || n.Unread < 2 {
		t.Fatalf("author notifications: %+v", n)
	}
	call(t, h, critic, "GET", "/api/v1/notifications", "", 200, &n)
	for _, it := range n.Items {
		if it.SubjectID == cf.ID {
			t.Fatal("people are never notified of their own actions")
		}
	}
	if n.AwaitingReview == nil || len(n.AwaitingReview) > 0 {
		t.Errorf("nothing awaits their review: %+v, want an empty list", n.AwaitingReview)
	}

	// Someone taking part in the debate sees the objection awaiting review.
	call(t, h, watcher, "POST", "/api/v1/debates/"+d+"/statements", `{"text":"I live in the area","kind":"FACT","language":"en"}`, 201, nil)
	call(t, h, watcher, "GET", "/api/v1/notifications", "", 200, &n)
	if len(n.AwaitingReview) == 0 || n.AwaitingReview[0].DebateID != d || n.AwaitingReview[0].Count != 1 {
		t.Fatalf("awaiting review: %+v", n.AwaitingReview)
	}
	call(t, h, peer, "POST", "/api/v1/conflicts/"+cf.ID+"/review", `{"decision":"VALIDATE"}`, 200, nil)
	call(t, h, critic, "GET", "/api/v1/notifications", "", 200, &n)
	if len(n.Items) == 0 || n.Items[0].Type != "PROPOSAL_VALIDATED" {
		t.Fatalf("critic should learn the objection was validated: %+v", n.Items)
	}

	call(t, h, author, "POST", "/api/v1/notifications/read", `{}`, 204, nil)
	call(t, h, author, "GET", "/api/v1/notifications", "", 200, &n)
	if n.Unread != 0 {
		t.Fatalf("unread after marking all read: %d", n.Unread)
	}
}

func TestModeration(t *testing.T) {
	hs := handles("admin", "modone", "modtwo", "author", "reporter")
	admin, mod1, mod2, author, reporter := hs[0], hs[1], hs[2], hs[3], hs[4]
	h := devServerWith(t, func(c *config.Config) { c.AdminHandles = []string{admin} })
	for _, m := range []string{mod1, mod2} {
		call(t, h, m, "GET", "/api/v1/users/me", "", 200, nil) // create the account
		call(t, h, admin, "POST", "/api/v1/admin/roles", `{"handle":"`+m+`","role":"MODERATOR"}`, 200, nil)
	}
	var d, st idOnly
	call(t, h, author, "POST", "/api/v1/debates", `{"title":"Moderation test","question":"Is this fine?","kind":"INQUIRY"}`, 201, &d)
	call(t, h, author, "POST", "/api/v1/debates/"+d.ID+"/statements", `{"text":"An insulting statement","kind":"FACT","language":"en"}`, 201, &st)

	var rep idOnly
	call(t, h, reporter, "POST", "/api/v1/reports", `{"target_type":"statement","target_id":"`+st.ID+`","reason":"HARASSMENT"}`, 201, &rep)
	if code, _ := status(t, h, reporter, "GET", "/api/v1/moderation/reports", ""); code != 403 {
		t.Fatalf("participants cannot see the queue: %d", code)
	}
	var queue []struct {
		ID           string `json:"id"`
		TargetText   string `json:"target_text"`
		TargetAuthor string `json:"target_author"`
	}
	call(t, h, mod1, "GET", "/api/v1/moderation/reports", "", 200, &queue)
	found := false
	for _, r := range queue {
		found = found || (r.ID == rep.ID && r.TargetText == "An insulting statement" && r.TargetAuthor == author)
	}
	if !found {
		t.Fatal("the report and its target are in the queue")
	}

	// Hide: masked everywhere it is shown, structure kept.
	var action struct {
		ID           string `json:"id"`
		AppealStatus string `json:"appeal_status"`
	}
	call(t, h, mod1, "POST", "/api/v1/moderation/reports/"+rep.ID+"/actions", `{"action":"HIDE","reason":"insults another participant"}`, 201, &action)
	label := func() string {
		var g struct{ Nodes []struct{ ID, Label string } }
		call(t, h, reporter, "GET", "/api/v1/debates/"+d.ID+"/graph", "", 200, &g)
		for _, n := range g.Nodes {
			if n.ID == st.ID {
				return n.Label
			}
		}
		return "(missing)"
	}
	if label() != "[Hidden by moderation]" {
		t.Fatalf("hidden statement shown as %q", label())
	}
	var detail struct{ Statement struct{ Text string } }
	call(t, h, reporter, "GET", "/api/v1/statements/"+st.ID, "", 200, &detail)
	if detail.Statement.Text != "[Hidden by moderation]" {
		t.Fatalf("statement page shows %q", detail.Statement.Text)
	}
	var answers answersView
	call(t, h, reporter, "GET", "/api/v1/debates/"+d.ID+"/answers", "", 200, &answers)
	if len(answers.Unlinked) != 0 {
		t.Fatalf("a hidden claim is listed to be linked: %+v", answers.Unlinked)
	}
	call(t, h, mod1, "GET", "/api/v1/moderation/reports", "", 200, &queue)
	for _, r := range queue {
		if r.ID == rep.ID {
			t.Fatal("an actioned report leaves the open queue")
		}
	}
	var n notifList
	call(t, h, author, "GET", "/api/v1/notifications", "", 200, &n)
	if len(n.Items) == 0 || n.Items[0].Type != "MODERATION" || n.Items[0].SubjectID != action.ID {
		t.Fatalf("the author is told: %+v", n.Items)
	}

	// Appeal, decided by a second moderator.
	call(t, h, author, "POST", "/api/v1/moderation/actions/"+action.ID+"/appeal", `{"text":"It was a quotation, not an insult."}`, 200, &action)
	if action.AppealStatus != "PENDING" {
		t.Fatalf("appeal: %+v", action)
	}
	if code, e := status(t, h, author, "POST", "/api/v1/moderation/actions/"+action.ID+"/appeal", `{"text":"Again, please look at it."}`); code != 409 || e != "already_appealed" {
		t.Fatalf("second appeal: %d %s", code, e)
	}
	if code, e := status(t, h, mod1, "POST", "/api/v1/moderation/actions/"+action.ID+"/decision", `{"decision":"REVERSE","reason":"looks fine"}`); code != 403 || e != "second_moderator" {
		t.Fatalf("the acting moderator cannot decide the appeal: %d %s", code, e)
	}
	call(t, h, mod2, "POST", "/api/v1/moderation/actions/"+action.ID+"/decision", `{"decision":"REVERSE","reason":"a quotation in context"}`, 200, &action)
	if action.AppealStatus != "REVERSED" || label() != "An insulting statement" {
		t.Fatalf("reversal restores the text: %+v %q", action, label())
	}

	// Suspension: the account can only read its notifications and appeal.
	var urep idOnly
	var me struct{ ID string }
	call(t, h, author, "GET", "/api/v1/users/me", "", 200, &me)
	call(t, h, reporter, "POST", "/api/v1/reports", `{"target_type":"user","target_id":"`+me.ID+`","reason":"SPAM"}`, 201, &urep)
	call(t, h, mod1, "POST", "/api/v1/moderation/reports/"+urep.ID+"/actions", `{"action":"SUSPEND","reason":"repeated spam"}`, 201, &action)
	if code, e := status(t, h, author, "POST", "/api/v1/debates/"+d.ID+"/statements", `{"text":"Still posting","kind":"FACT","language":"en"}`); code != 403 || e != "account_unavailable" {
		t.Fatalf("a suspended account cannot post: %d %s", code, e)
	}
	call(t, h, author, "GET", "/api/v1/notifications", "", 200, nil)
	call(t, h, author, "POST", "/api/v1/moderation/actions/"+action.ID+"/appeal", `{"text":"I posted twice by mistake."}`, 200, nil)
	call(t, h, mod2, "POST", "/api/v1/moderation/actions/"+action.ID+"/decision", `{"decision":"REVERSE","reason":"accidental duplicate"}`, 200, nil)
	call(t, h, author, "POST", "/api/v1/debates/"+d.ID+"/statements", `{"text":"Back again","kind":"FACT","language":"en"}`, 201, nil)

	var log []struct{ Action string }
	call(t, h, mod2, "GET", "/api/v1/moderation/actions", "", 200, &log)
	if len(log) < 2 {
		t.Fatalf("audit log: %+v", log)
	}
}

func TestCrucialQuestionsEndpoint(t *testing.T) {
	h := devServer(t)
	hs := handles("author", "peer")
	d, concl, inf := newArgument(t, h, hs[0])
	call(t, h, hs[1], "POST", "/api/v1/inferences/"+inf+"/review", `{"decision":"VALIDATE"}`, 200, nil)
	var ranked []struct {
		InferenceID      string   `json:"inference_id"`
		WouldChange      []string `json:"would_change"`
		AffectsMainClaim bool     `json:"affects_main_claim"`
		Prompt           string   `json:"prompt"`
	}
	call(t, h, hs[1], "GET", "/api/v1/debates/"+d+"/crucial-questions", "", 200, &ranked)
	if len(ranked) == 0 || ranked[0].InferenceID != inf || !ranked[0].AffectsMainClaim ||
		len(ranked[0].WouldChange) != 1 || ranked[0].WouldChange[0] != concl || ranked[0].Prompt == "" {
		t.Fatalf("ranked = %+v", ranked)
	}
}
