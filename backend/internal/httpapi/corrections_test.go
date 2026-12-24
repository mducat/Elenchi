package httpapi

import (
	"net/http"
	"slices"
	"testing"

	"elenchi/internal/config"
)

type reviewView struct {
	Reviewer, Decision, Reason, Reply string
	Outdated                          bool
}

type graphView struct {
	t     *testing.T
	Nodes []struct {
		ID, Type, Label, Status string
		CreatedBy               string `json:"created_by"`
		Reviews                 []reviewView
	}
	Edges []struct {
		ID, Type, Source, Target, Status, Rationale string
		CreatedBy                                   string `json:"created_by"`
		Reviews                                     []reviewView
	}
	Withdrawn []struct {
		ID, Kind    string
		Claims      []struct{ ID, Text string }
		About       *struct{ ID, Text string }
		WithdrawnBy string `json:"withdrawn_by"`
	}
}

func readGraph(t *testing.T, h http.Handler, user, debate string) graphView {
	t.Helper()
	g := graphView{t: t}
	call(t, h, user, "GET", "/api/v1/debates/"+debate+"/graph", "", 200, &g)
	return g
}

// status gives where a claim, an argument or an objection stands: WITHDRAWN when it is listed as
// such, and nothing when it is not in the graph.
func (g graphView) status(id string) string {
	for _, w := range g.Withdrawn {
		if w.ID == id {
			return "WITHDRAWN"
		}
	}
	for _, n := range g.Nodes {
		if n.ID == id {
			return n.Status
		}
	}
	for _, e := range g.Edges {
		if e.ID == "x:"+id {
			return e.Status
		}
	}
	return ""
}

func (g graphView) want(when string, want map[string]string) {
	g.t.Helper()
	for id, st := range want {
		if got := g.status(id); got != st {
			g.t.Errorf("%s: %s is %q, want %q", when, id, got, st)
		}
	}
}

func (g graphView) reviews(id string) []reviewView {
	for _, n := range g.Nodes {
		if n.ID == id {
			return n.Reviews
		}
	}
	for _, e := range g.Edges {
		if e.ID == "x:"+id {
			return e.Reviews
		}
	}
	return nil
}

// refused checks requests that must fail: who asks, for what, and the error.
type refusedCase struct {
	who, method, path, body string
	status                  int
	code                    string
}

func refused(t *testing.T, h http.Handler, cases ...refusedCase) {
	t.Helper()
	for _, c := range cases {
		if code, what := status(t, h, c.who, c.method, c.path, c.body); code != c.status || what != c.code {
			t.Errorf("%s %s %s: %d %s, want %d %s", c.method, c.path, c.body, code, what, c.status, c.code)
		}
	}
}

func awaiting(t *testing.T, h http.Handler, user, debate string) int {
	t.Helper()
	var n notifList
	call(t, h, user, "GET", "/api/v1/notifications", "", 200, &n)
	for _, a := range n.AwaitingReview {
		if a.DebateID == debate {
			return a.Count
		}
	}
	return 0
}

func TestRefusalAndSecondOpinion(t *testing.T) {
	hs := handles("ana", "ben", "cleo", "dan")
	ana, ben, cleo, dan := hs[0], hs[1], hs[2], hs[3]
	h := devServer(t)
	d, concl, inf := newArgument(t, h, ana)
	for _, u := range []string{ben, cleo} { // taking part, they are told what awaits a review
		call(t, h, u, "POST", "/api/v1/debates/"+d+"/statements", `{"text":"I live in the area","kind":"FACT","language":"en"}`, 201, nil)
	}
	review, appeal := "/api/v1/inferences/"+inf+"/review", "/api/v1/inferences/"+inf+"/appeal"

	// A refusal says why, to everyone.
	refused(t, h,
		refusedCase{ben, "POST", review, `{"decision":"REJECT"}`, 422, "reason_required"},
		refusedCase{ben, "POST", review, `{"decision":"REJECT","reason":"   no.     "}`, 422, "reason_required"},
		refusedCase{ana, "POST", appeal, `{"text":"Nobody refused it so far"}`, 409, "not_refused"},
	)
	readGraph(t, h, ben, d).want("without a reason", map[string]string{inf: "PROPOSED"})
	call(t, h, ben, "POST", review, `{"decision":"REJECT","reason":" The weather changed too. "}`, 200, nil)
	g := readGraph(t, h, "", d)
	g.want("refused", map[string]string{inf: "REJECTED"})
	if r := g.reviews(inf); len(r) != 1 || r[0] != (reviewView{Reviewer: ben, Decision: "REJECTED", Reason: "The weather changed too."}) {
		t.Errorf("reviews = %+v", r)
	}
	var notes struct {
		Items []struct{ Type, Reason string }
	}
	call(t, h, ana, "GET", "/api/v1/notifications", "", 200, &notes)
	if len(notes.Items) == 0 || notes.Items[0].Type != "PROPOSAL_REJECTED" || notes.Items[0].Reason != "The weather changed too." {
		t.Errorf("notification = %+v", notes.Items)
	}

	// Its author asks for another opinion: somebody else's.
	refused(t, h,
		refusedCase{cleo, "POST", appeal, `{"text":"It was the same weather"}`, 403, "not_author"},
		refusedCase{ana, "POST", appeal, `{"text":"             no           "}`, 422, "reason_required"},
	)
	if n := awaiting(t, h, cleo, d); n != 0 {
		t.Errorf("awaiting a review once refused: %d", n)
	}
	call(t, h, ana, "POST", appeal, `{"text":"The weather was the same all year"}`, 204, nil)
	g = readGraph(t, h, ana, d)
	g.want("contested", map[string]string{inf: "PROPOSED"})
	if r := g.reviews(inf); len(r) != 1 || r[0].Reply != "The weather was the same all year" {
		t.Errorf("reviews = %+v", r)
	}
	refused(t, h, refusedCase{ben, "POST", review, `{"decision":"VALIDATE"}`, 403, "second_reviewer"})
	if b, c := awaiting(t, h, ben, d), awaiting(t, h, cleo, d); b != 0 || c != 1 {
		t.Errorf("awaiting ben: %d, cleo: %d", b, c)
	}

	// Two refusals settle it, until its words change.
	call(t, h, cleo, "POST", review, `{"decision":"REJECT","reason":"Nothing shows that it was the same"}`, 200, nil)
	refused(t, h, refusedCase{ana, "POST", appeal, `{"text":"You are both wrong about it"}`, 409, "refused_twice"})
	call(t, h, ana, "POST", "/api/v1/statements/"+concl+"/revisions", `{"text":"The measure reduced traffic emissions","reason":"narrower"}`, 201, nil)
	g = readGraph(t, h, ana, d)
	g.want("reworded", map[string]string{inf: "REJECTED"})
	if r := g.reviews(inf); len(r) != 2 || !r[0].Outdated || !r[1].Outdated {
		t.Errorf("reviews = %+v", r)
	}
	call(t, h, ana, "POST", appeal, `{"text":"Now it only speaks of the traffic"}`, 204, nil)
	call(t, h, ben, "POST", review, `{"decision":"VALIDATE"}`, 200, nil)
	readGraph(t, h, ana, d).want("corrected", map[string]string{inf: "VALIDATED"})

	// Refusals that led to a correction do not count against its author.
	var prof struct {
		Reputation []struct {
			Task                                  string
			Proposed, Accepted, Rejected, Pending int
		}
	}
	tasks := func(who string) map[string][3]int {
		call(t, h, dan, "GET", "/api/v1/users/"+who+"/profile", "", 200, &prof)
		out := map[string][3]int{}
		for _, r := range prof.Reputation {
			out[r.Task] = [3]int{r.Proposed, r.Accepted, r.Rejected}
		}
		return out
	}
	if got := tasks(ana)["ARGUMENTS"]; got != [3]int{1, 1, 0} {
		t.Errorf("arguments of the author = %v", got)
	}
	if b, c := tasks(ben)["REVIEWS"], tasks(cleo)["REVIEWS"]; b[0] != 2 || c[0] != 1 {
		t.Errorf("reviews of ben: %v, cleo: %v", b, c)
	}
}

func TestRewordingAReviewedClaim(t *testing.T) {
	hs := handles("ana", "ben", "cleo", "rev")
	ana, ben, cleo, rev := hs[0], hs[1], hs[2], hs[3]
	h := devServerWith(t, func(c *config.Config) { c.AdminHandles = []string{cleo} })
	d, concl, inf := newArgument(t, h, ana)
	reviewed := func() []reviewView { return readGraph(t, h, ana, d).reviews(inf) }
	revise := func(who, text string) string {
		t.Helper()
		var st idOnly
		call(t, h, who, "POST", "/api/v1/statements/"+concl+"/revisions", js(map[string]any{"text": text, "reason": "clearer"}), 201, &st)
		concl = st.ID
		return st.ID
	}
	review := "/api/v1/inferences/" + inf + "/review"
	call(t, h, ben, "POST", review, `{"decision":"VALIDATE","reason":"Well formed"}`, 200, nil)
	refused(t, h, refusedCase{cleo, "POST", review, `{"decision":"VALIDATE"}`, 409, "already_reviewed"})

	// What was validated stands, and says that the words changed since.
	revise(ana, "the measure « reduced » emissions.")
	if r := reviewed(); len(r) != 1 || r[0].Outdated {
		t.Errorf("after a change of punctuation: %+v", r)
	}
	revise(ana, "The measure halved emissions")
	g := readGraph(t, h, ana, d)
	g.want("reworded", map[string]string{inf: "VALIDATED"})
	if r := g.reviews(inf); len(r) != 1 || !r[0].Outdated {
		t.Errorf("after other words: %+v", r)
	}
	// Whoever validated it can look again, or change their mind.
	call(t, h, ben, "POST", review, `{"decision":"VALIDATE"}`, 200, nil)
	if r := reviewed(); len(r) != 2 || r[1].Outdated {
		t.Errorf("checked again: %+v", r)
	}
	revise(ana, "The measure stopped emissions")
	call(t, h, ben, "POST", review, `{"decision":"REJECT","reason":"They did not stop, they fell"}`, 200, nil)
	readGraph(t, h, ana, d).want("refused now", map[string]string{inf: "REJECTED"})

	// A reviewer can reword the claim of somebody else, whose it stays.
	call(t, h, rev, "GET", "/api/v1/users/me", "", 200, nil)
	call(t, h, cleo, "POST", "/api/v1/admin/roles", js(map[string]any{"handle": rev, "role": "REVIEWER"}), 200, nil)
	refused(t, h, refusedCase{ben, "POST", "/api/v1/statements/" + concl + "/revisions", `{"text":"It did nothing","reason":"I say so"}`, 403, "not_author"})
	revise(rev, "The measure reduced emissions by half")
	var me struct{ ID string }
	call(t, h, ana, "GET", "/api/v1/users/me", "", 200, &me)
	var detail struct{ Author string }
	call(t, h, ana, "GET", "/api/v1/statements/"+concl, "", 200, &detail)
	if detail.Author != me.ID {
		t.Errorf("author = %s, want %s", detail.Author, me.ID)
	}
	for _, n := range readGraph(t, h, ana, d).Nodes {
		if n.ID == concl && n.CreatedBy != me.ID {
			t.Errorf("author in the graph = %s, want %s", n.CreatedBy, me.ID)
		}
	}
	revise(ana, "The measure reduced emissions")
}

func TestWithdrawAnArgumentOrAnObjection(t *testing.T) {
	hs := handles("ana", "ben", "cleo", "mod")
	ana, ben, cleo, mod := hs[0], hs[1], hs[2], hs[3]
	d := newDiscussion(t, ana, map[string]any{"question": "Faut-il fermer le centre aux voitures ?", "answers": []string{"Il faut fermer le centre aux voitures"}})
	d.s.Cfg.AdminHandles = []string{mod}
	base := "/api/v1/debates/" + d.debate
	read := func() (v answersView) {
		t.Helper()
		call(t, d.h, ana, "GET", base+"/answers", "", 200, &v)
		return
	}
	answer := read().Answers[0].StatementID
	link := func(who, side, text string) (out linkView) {
		t.Helper()
		call(t, d.h, who, "POST", base+"/answers/"+answer+"/claims", js(map[string]any{"side": side, "text": text}), 201, &out)
		return
	}
	reason, objection := link(ana, "FOR", "Le bruit empêche de dormir"), link(ben, "AGAINST", "Les commerces perdraient des clients")
	arg, obj := "/api/v1/inferences/"+reason.InferenceID, "/api/v1/conflicts/"+objection.ConflictID
	for _, p := range []string{arg, obj} {
		call(t, d.h, cleo, "POST", p+"/review", `{"decision":"VALIDATE"}`, 200, nil)
	}
	if a := read().Answers[0]; a.Standing != "REJECTED" {
		t.Fatalf("answer = %+v", a)
	}

	// Without its objection, the answer holds. The claims stay, for others to use.
	refused(t, d.h,
		refusedCase{"", "PUT", obj + "/withdrawal", "", 401, "unauthenticated"},
		refusedCase{ana, "PUT", obj + "/withdrawal", "", 403, "not_author"},
		refusedCase{ben, "PUT", arg + "/withdrawal", "", 403, "not_author"},
	)
	call(t, d.h, ben, "PUT", obj+"/withdrawal", "", 204, nil)
	call(t, d.h, ben, "PUT", obj+"/withdrawal", "", 204, nil)
	g := readGraph(t, d.h, "", d.debate)
	g.want("objection withdrawn", map[string]string{objection.ConflictID: "WITHDRAWN", objection.StatementID: "UNVERIFIED", reason.InferenceID: "VALIDATED"})
	if w := g.Withdrawn[0]; w.Kind != "OBJECTION" || len(w.Claims) != 1 || w.Claims[0].ID != objection.StatementID || w.About == nil || w.About.ID != answer || w.WithdrawnBy == "" {
		t.Errorf("withdrawn = %+v", w)
	}
	if a := read().Answers[0]; a.Standing != "ACCEPTED" || len(a.Objections) != 0 || len(a.Reasons) != 1 {
		t.Errorf("answer without its objection = %+v", a)
	}
	refused(t, d.h, refusedCase{ana, "POST", obj + "/review", `{"decision":"VALIDATE"}`, 409, "already_reviewed"})

	call(t, d.h, ana, "PUT", arg+"/withdrawal", "", 204, nil)
	g = readGraph(t, d.h, ana, d.debate)
	g.want("argument withdrawn", map[string]string{reason.InferenceID: "WITHDRAWN", reason.StatementID: "UNVERIFIED"})
	if slices.ContainsFunc(g.Nodes, func(n struct {
		ID, Type, Label, Status string
		CreatedBy               string `json:"created_by"`
		Reviews                 []reviewView
	}) bool {
		return n.Type == "CRITICAL_QUESTION"
	}) {
		t.Error("the questions of an argument that was withdrawn are still asked")
	}
	if a := read().Answers[0]; a.Standing != "UNARGUED" || len(a.Reasons)+len(a.Objections) != 0 {
		t.Errorf("answer without either = %+v", a)
	}
	if n := awaiting(t, d.h, ben, d.debate); n != 0 {
		t.Errorf("awaiting a review = %d", n)
	}

	// Put back, they are where the last review left them.
	refused(t, d.h, refusedCase{ben, "DELETE", arg + "/withdrawal", "", 403, "not_author"})
	for who, p := range map[string]string{ana: arg, ben: obj} {
		call(t, d.h, who, "DELETE", p+"/withdrawal", "", 204, nil)
		call(t, d.h, who, "DELETE", p+"/withdrawal", "", 204, nil)
	}
	g = readGraph(t, d.h, ana, d.debate)
	g.want("put back", map[string]string{reason.InferenceID: "VALIDATED", objection.ConflictID: "VALIDATED"})
	if a := read().Answers[0]; a.Standing != "REJECTED" || len(g.Withdrawn) != 0 {
		t.Errorf("answer = %+v, withdrawn = %+v", a, g.Withdrawn)
	}

	// One that nobody reviewed awaits a review again.
	other := link(ana, "FOR", "Les rues seraient plus sûres")
	path := "/api/v1/inferences/" + other.InferenceID
	call(t, d.h, ana, "PUT", path+"/withdrawal", "", 204, nil)
	call(t, d.h, ana, "DELETE", path+"/withdrawal", "", 204, nil)
	readGraph(t, d.h, ana, d.debate).want("put back", map[string]string{other.InferenceID: "PROPOSED"})

	// A refused one is out already, and what moderation retracts stays out.
	call(t, d.h, cleo, "POST", path+"/review", `{"decision":"REJECT","reason":"Rien ne le montre ici"}`, 200, nil)
	refused(t, d.h, refusedCase{ana, "PUT", path + "/withdrawal", "", 409, "refused"})
	var rude, report idOnly
	call(t, d.h, ben, "POST", "/api/v1/conflicts", js(map[string]any{"debate_id": d.debate, "kind": "REBUT", "source_statement_id": objection.StatementID,
		"target_statement_id": reason.StatementID, "rationale": "Il faut être sourd pour le croire"}), 201, &rude)
	said := func() string {
		g := readGraph(t, d.h, ana, d.debate)
		for _, e := range g.Edges {
			if e.ID == "x:"+rude.ID {
				return e.Rationale
			}
		}
		return "nothing in the graph"
	}
	if got := said(); got != "Il faut être sourd pour le croire" {
		t.Errorf("reason of the objection = %q", got)
	}
	obj = "/api/v1/conflicts/" + rude.ID
	call(t, d.h, ben, "PUT", obj+"/withdrawal", "", 204, nil)
	call(t, d.h, ana, "POST", "/api/v1/reports", js(map[string]any{"target_type": "conflict", "target_id": rude.ID, "reason": "HARASSMENT"}), 201, &report)
	call(t, d.h, mod, "POST", "/api/v1/moderation/reports/"+report.ID+"/actions", `{"action":"RETRACT","reason":"une attaque personnelle"}`, 201, nil)
	call(t, d.h, ben, "DELETE", obj+"/withdrawal", "", 204, nil)
	readGraph(t, d.h, ben, d.debate).want("retracted by moderation", map[string]string{rude.ID: "RETRACTED"})
	if got := said(); got != "" {
		t.Errorf("reason that moderation took out = %q", got)
	}
	refused(t, d.h, refusedCase{ben, "PUT", obj + "/withdrawal", "", 409, "retracted"})
}

func TestWithdrawAClaim(t *testing.T) {
	hs := handles("ana", "ben", "cleo")
	ana, ben, cleo := hs[0], hs[1], hs[2]
	d := newDiscussion(t, ana, map[string]any{"question": "Faut-il fermer le centre aux voitures ?", "answers": []string{"Il faut fermer le centre aux voitures"}})
	base := "/api/v1/debates/" + d.debate
	read := func() (v answersView) {
		t.Helper()
		call(t, d.h, ana, "GET", base+"/answers", "", 200, &v)
		return
	}
	answer := read().Answers[0].StatementID
	run := ana[len(ana)-6:]
	var out linkView
	call(t, d.h, ana, "POST", base+"/answers/"+answer+"/claims", js(map[string]any{"side": "FOR", "text": "Le bruit empêche de dormir rue " + run}), 201, &out)
	call(t, d.h, cleo, "POST", "/api/v1/inferences/"+out.InferenceID+"/review", `{"decision":"VALIDATE"}`, 200, nil)
	claim := "/api/v1/statements/" + out.StatementID
	say := func(who, text string) string {
		t.Helper()
		var st idOnly
		call(t, d.h, who, "POST", base+"/statements", js(map[string]any{"text": text, "kind": "FACT", "language": "fr"}), 201, &st)
		return st.ID
	}
	argue := func(who, premise, conclusion string) string {
		t.Helper()
		var inf idOnly
		call(t, d.h, who, "POST", base+"/inferences", js(map[string]any{"scheme": "causal_reasoning", "premise_ids": []string{premise}, "conclusion_id": conclusion}), 201, &inf)
		return inf.ID
	}

	// Somebody objects to it: it is still its author's. Somebody rests on it: it is not only theirs.
	var objection idOnly
	call(t, d.h, ben, "POST", "/api/v1/conflicts", js(map[string]any{"debate_id": d.debate, "kind": "REBUT", "source_statement_id": say(ben, "La rue est calme"),
		"target_statement_id": out.StatementID, "rationale": "La mairie a mesuré le bruit"}), 201, &objection)
	tired := say(ben, "Les habitants sont fatigués")
	theirs := argue(ben, out.StatementID, tired)
	refused(t, d.h,
		refusedCase{ben, "PUT", claim + "/withdrawal", "", 403, "not_author"},
		refusedCase{ana, "PUT", claim + "/withdrawal", "", 409, "claim_in_use"},
		refusedCase{ana, "POST", claim + "/revisions", `{"status":"RETRACTED","reason":"sans objet"}`, 409, "claim_in_use"},
	)
	call(t, d.h, ben, "PUT", "/api/v1/inferences/"+theirs+"/withdrawal", "", 204, nil)
	call(t, d.h, ana, "PUT", claim+"/withdrawal", "", 204, nil)
	call(t, d.h, ana, "PUT", claim+"/withdrawal", "", 204, nil)

	g := readGraph(t, d.h, "", d.debate)
	i := slices.IndexFunc(g.Withdrawn, func(w struct {
		ID, Kind    string
		Claims      []struct{ ID, Text string }
		About       *struct{ ID, Text string }
		WithdrawnBy string `json:"withdrawn_by"`
	}) bool {
		return w.Kind == "CLAIM"
	})
	if len(g.Withdrawn) != 1 || i < 0 || g.Withdrawn[i].Claims[0].Text != "Le bruit empêche de dormir rue "+run {
		t.Errorf("withdrawn = %+v", g.Withdrawn) // its links are not told one by one
	}
	g.want("claim withdrawn", map[string]string{out.InferenceID: "", objection.ID: "", out.StatementID: "", answer: "UNVERIFIED"})
	if a := read().Answers[0]; a.Standing != "UNARGUED" || len(a.Reasons) != 0 {
		t.Errorf("answer = %+v", a)
	}
	if n := awaiting(t, d.h, cleo, d.debate); n != 0 {
		t.Errorf("awaiting a review = %d", n)
	}
	gone := g.Withdrawn[i].ID
	refused(t, d.h,
		refusedCase{ben, "POST", base + "/inferences", js(map[string]any{"scheme": "causal_reasoning", "premise_ids": []string{out.StatementID}, "conclusion_id": tired}), 409, "claim_withdrawn"},
		refusedCase{ben, "POST", "/api/v1/conflicts", js(map[string]any{"debate_id": d.debate, "kind": "REBUT", "source_statement_id": tired, "target_statement_id": gone, "rationale": "Encore une autre raison"}), 409, "claim_withdrawn"},
		refusedCase{ben, "POST", base + "/answers/" + answer + "/claims", js(map[string]any{"side": "FOR", "statement_id": gone}), 409, "claim_withdrawn"},
		refusedCase{ben, "POST", base + "/contributions", js(map[string]any{"text": "Non.", "language": "fr", "reply_to": map[string]string{"statement_id": gone}}), 409, "claim_withdrawn"},
		refusedCase{ben, "DELETE", claim + "/withdrawal", "", 403, "not_author"},
		refusedCase{ana, "POST", "/api/v1/statements/" + gone + "/revisions", `{"text":"Le bruit est fort","reason":"plus clair"}`, 409, "claim_withdrawn"},
	)
	search := func() bool {
		t.Helper()
		var res struct {
			Statements []struct{ Text string }
		}
		call(t, d.h, cleo, "GET", "/api/v1/search?q="+run, "", 200, &res)
		return len(res.Statements) > 0
	}
	if search() {
		t.Error("a search finds a claim that was withdrawn")
	}

	// Back, with its links and what was decided about them.
	call(t, d.h, ana, "DELETE", claim+"/withdrawal", "", 204, nil)
	call(t, d.h, ana, "DELETE", claim+"/withdrawal", "", 204, nil)
	g = readGraph(t, d.h, ana, d.debate)
	g.want("claim put back", map[string]string{out.InferenceID: "VALIDATED", objection.ID: "PROPOSED", theirs: "WITHDRAWN"})
	if r := g.reviews(out.InferenceID); len(r) != 1 || r[0].Outdated {
		t.Errorf("reviews = %+v", r)
	}
	if a := read().Answers[0]; a.Standing != "ACCEPTED" || !search() {
		t.Errorf("answer = %+v", a)
	}
	var detail struct {
		Versions []struct {
			Status, Text string
			Reason       string `json:"revision_reason"`
		}
	}
	call(t, d.h, ana, "GET", claim, "", 200, &detail)
	if v := detail.Versions; len(v) != 3 || v[1].Status != "RETRACTED" || v[2].Status != "UNVERIFIED" || v[0].Text != v[2].Text {
		t.Errorf("history = %+v", v)
	}
}

// A question is open again as long as its answer is withdrawn.
func TestWithdrawAnAnswerToAQuestion(t *testing.T) {
	hs := handles("ana", "ben")
	ana, ben := hs[0], hs[1]
	h := devServer(t)
	d, _, inf := newArgument(t, h, ana)
	type question struct {
		ID, Status  string
		InferenceID string `json:"inference_id"`
		Answer      string `json:"answer_statement_id"`
		Assessment  string `json:"answer_assessment"`
	}
	open := func() []question {
		t.Helper()
		var qs []question
		call(t, h, ana, "GET", "/api/v1/debates/"+d+"/critical-questions", "", 200, &qs)
		return slices.DeleteFunc(qs, func(q question) bool { return q.InferenceID != inf })
	}
	qs := open()
	if len(qs) < 2 {
		t.Fatalf("questions = %+v", qs)
	}
	answered := func(id string) question {
		t.Helper()
		i := slices.IndexFunc(open(), func(q question) bool { return q.ID == id })
		return open()[i]
	}
	answer := func(who string, q question, body map[string]any) string {
		t.Helper()
		call(t, h, who, "POST", "/api/v1/critical-questions/"+q.ID+"/answers", js(body), 200, nil)
		return answered(q.ID).Answer
	}
	saying := func(text string) map[string]any {
		return map[string]any{"mode": "ANSWER", "answer": map[string]any{"text": text, "kind": "FACT", "language": "en"}}
	}
	mine := answer(ana, qs[0], saying("Traffic was counted before and after"))
	answer(ana, qs[1], map[string]any{"mode": "ANSWER", "answer_statement_id": mine})
	call(t, h, ben, "POST", "/api/v1/critical-questions/"+qs[0].ID+"/assessments", `{"verdict":"SETTLES"}`, 200, nil)
	call(t, h, ana, "PUT", "/api/v1/statements/"+mine+"/withdrawal", "", 204, nil)
	for _, q := range qs[:2] {
		if got := answered(q.ID); got.Status != "OPEN" || got.Answer != "" || got.Assessment != "UNASSESSED" {
			t.Errorf("without its answer: %+v", got)
		}
	}
	theirs := answer(ben, qs[1], saying("The counts were made by the city"))
	call(t, h, ana, "DELETE", "/api/v1/statements/"+mine+"/withdrawal", "", 204, nil)
	if got := answered(qs[0].ID); got.Status != "ANSWERED" || got.Answer != mine || got.Assessment != "SETTLED" {
		t.Errorf("with its answer back: %+v", got)
	}
	if got := answered(qs[1].ID); got.Answer != theirs {
		t.Errorf("answered by somebody else meanwhile: %+v", got)
	}
}

// The posts of others are read without a claim that was withdrawn, which they can make again.
func TestSayingAWithdrawnClaim(t *testing.T) {
	hs := handles("ana", "ben")
	ana, ben := hs[0], hs[1]
	d := newDiscussion(t, ana, nil)
	first := d.post(ana, "Il faut construire un tramway.", nil)
	mine := d.publish(ana, first, keep("s1")).Claims["s1"]
	call(t, d.h, ana, "PUT", "/api/v1/statements/"+mine+"/withdrawal", "", 204, nil)
	if c := d.feed(ana).Items[0].Claims; len(c) != 0 {
		t.Errorf("claims of the post = %+v", c)
	}
	again, gone := d.post(ben, "Il faut construire un tramway.", nil), readGraph(t, d.h, ana, d.debate).Withdrawn[0].ID
	for _, p := range d.proposals(ben, again) {
		if p.Payload.Candidate == mine || p.Payload.Candidate == gone {
			t.Errorf("proposed as the same: %+v", p)
		}
	}
	theirs := d.publish(ben, again, keep("s1")).Claims["s1"]
	readGraph(t, d.h, ben, d.debate).want("said again", map[string]string{theirs: "UNVERIFIED"})
	call(t, d.h, ana, "DELETE", "/api/v1/statements/"+mine+"/withdrawal", "", 204, nil)
	if c := d.feed(ana).Items[1].Claims; len(c) != 1 || c[0].ID == theirs {
		t.Errorf("claims of the first post = %+v", c)
	}

	// Answered before its author came to it, withdrawn, then kept after all.
	post := d.post(ana, "Il faut élargir les trottoirs.", nil)
	reply := d.post(ben, "Élargir les trottoirs coûte trop cher.", map[string]string{"contribution_id": post})
	early := d.publish(ben, reply, keep("s1"), linkOf("AGAINST", "s0", "s1"))
	call(t, d.h, ana, "PUT", "/api/v1/statements/"+early.Claims["s0"]+"/withdrawal", "", 204, nil)
	readGraph(t, d.h, ana, d.debate).want("withdrawn", map[string]string{early.Conflicts[0]: ""})
	kept := d.publish(ana, post, keep("s1")).Claims["s1"]
	readGraph(t, d.h, ana, d.debate).want("kept after all", map[string]string{kept: "UNVERIFIED", early.Conflicts[0]: "PROPOSED"})
	post = d.post(ana, "Il faut planter des arbres.", nil)
	reply = d.post(ben, "Planter des arbres coûte trop cher.", map[string]string{"contribution_id": post})
	early = d.publish(ben, reply, keep("s1"), linkOf("AGAINST", "s0", "s1"))
	call(t, d.h, ana, "PUT", "/api/v1/statements/"+early.Claims["s0"]+"/withdrawal", "", 204, nil)
	d.publish(ana, post, keep())
	var detail struct{ Versions []struct{ Status string } }
	call(t, d.h, ana, "GET", "/api/v1/statements/"+early.Claims["s0"], "", 200, &detail)
	if len(detail.Versions) != 2 {
		t.Errorf("withdrawn twice: %+v", detail.Versions)
	}
}

func TestSameWords(t *testing.T) {
	for _, c := range []struct {
		a, b string
		same bool
	}{
		{"Il faut fermer le centre.", "il faut fermer  le centre", true},
		{"« Il faut » fermer, le centre !", "Il faut fermer le centre", true},
		{"L’air est pollué", "L'air est pollué", true},
		{"Le tram coûte 1,5 million", "Le tram coûte 1.5 million", true},
		{"Le tram coûte 1,5 million", "Le tram coûte 15 millions", false},
		{"Le tram coûte 1,5 million", "Le tram coûte 1 5 million", false},
		{"Il fait -5 degrés", "Il fait 5 degrés", false},
		{"Le centre-ville", "Le centre ville", true},
		{"10 % des trajets", "10 € des trajets", false},
		{"Il faut fermer le centre", "Il ne faut pas fermer le centre", false},
	} {
		if got := sameWords(c.a, c.b); got != c.same {
			t.Errorf("sameWords(%q, %q) = %v", c.a, c.b, got)
		}
	}
}
