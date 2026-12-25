package httpapi

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"strings"
	"testing"

	"elenchi/internal/config"
)

type gapView struct {
	Kind, Target, Question, Argument string
	Claim                            struct{ ID, Text string }
	Attempts                         []struct{ ID, Text, Status string }
}

type llmDebateView struct {
	Claims     []struct{ ID, Text string }
	Answers    []string
	Unlinked   []string
	Arguments  []struct{ ID, Conclusion string }
	Objections []idOnly
	Gaps       []gapView
}

func (d llmDebateView) gap(kind, claim string) *gapView {
	for i, g := range d.Gaps {
		if g.Kind == kind && g.Claim.ID == claim {
			return &d.Gaps[i]
		}
	}
	return nil
}

type modelProposal struct {
	ID, Kind, Text, Note, Model, By, Question string
	Claim                                     struct{ ID string }
	InDebate                                  bool `json:"in_debate"`
}

// asModel sends a request with a key, and nothing else that says who sends it.
func asModel(t *testing.T, h http.Handler, key, method, path, body string, want int, out any) string {
	t.Helper()
	w := do(h, req{method: method, path: path, body: body, header: map[string]string{"Authorization": "Bearer " + key}})
	if w.Code != want {
		t.Fatalf("%s %s: %d (want %d) %s", method, path, w.Code, want, w.Body)
	}
	if out != nil {
		if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
			t.Fatal(err)
		}
	}
	var e struct{ Code string }
	_ = json.Unmarshal(w.Body.Bytes(), &e)
	return e.Code
}

func newKey(t *testing.T, h http.Handler, who, model string) (id, secret string) {
	t.Helper()
	var k struct {
		Key    idOnly
		Secret string
	}
	call(t, h, who, "POST", "/api/v1/users/me/llm-keys", js(map[string]string{"model": model}), 201, &k)
	return k.Key.ID, k.Secret
}

func TestLLMAccess(t *testing.T) {
	hs := handles("ana", "ben")
	ana, ben := hs[0], hs[1]
	s, h := platformServer(t, func(c *config.Config) { c.AdminHandles = nil })
	d, claim, _ := newArgument(t, h, ana)
	debate := "/api/v1/llm/debates/" + d
	id, key := newKey(t, h, ana, "Model X")

	if w := do(h, req{method: "GET", path: "/api/v1/llm/guide"}); w.Code != 200 || !strings.Contains(w.Body.String(), "/debates/{id}/proposals") {
		t.Errorf("guide: %d %s", w.Code, w.Body)
	}
	// A key opens the routes of models only, and they take nothing else.
	refused(t, h, refusedCase{ana, "GET", debate, "", 401, "llm_key_required"})
	for _, path := range []string{"/debates/" + d, "/users/me", "/users/me/acceptances", "/debates/" + d + "/position", "/users/me/llm-keys", "/jobs/" + d + "/events"} {
		if code := asModel(t, h, key, "GET", "/api/v1"+path, "", 403, nil); code != "llm_key_elsewhere" {
			t.Errorf("%s: %s", path, code)
		}
	}
	asModel(t, h, key, "POST", "/api/v1/debates/"+d+"/statements", `{"text":"Written by a model","kind":"FACT","language":"en"}`, 403, nil)
	asModel(t, h, "elk_wrong", "GET", debate, "", 401, nil)
	asModel(t, h, key, "GET", debate, "", 200, nil)
	var stored int
	if err := s.Store.Pool.QueryRow(context.Background(), `SELECT count(*) FROM llm_key WHERE key_hash = $1`, key).Scan(&stored); err != nil || stored != 0 {
		t.Errorf("the key itself is stored: %v", err)
	}
	// Nor is it with the answers kept for requests sent twice.
	w := do(h, req{method: "POST", path: "/api/v1/users/me/llm-keys", body: `{"model":"Y"}`, header: map[string]string{DevUserHeader: ana, "Idempotency-Key": d}})
	if w.Code != 201 {
		t.Fatalf("key: %d %s", w.Code, w.Body)
	}
	if err := s.Store.Pool.QueryRow(context.Background(), `SELECT count(*) FROM idempotency_key WHERE key = $1`, d).Scan(&stored); err != nil || stored != 0 {
		t.Errorf("the answer that holds the key is stored: %d %v", stored, err)
	}

	// Private debates are out of reach, even for the key of a member.
	var g groupView
	var private idOnly
	call(t, h, ana, "POST", "/api/v1/groups", `{"name":"Class","description":""}`, 201, &g)
	call(t, h, ana, "POST", "/api/v1/debates", js(map[string]string{"title": "Homework", "question": "Should homework be optional?", "kind": "DELIBERATION", "group_id": g.ID, "visibility": "PRIVATE"}), 201, &private)
	asModel(t, h, key, "GET", "/api/v1/llm/debates/"+private.ID, "", 404, nil)
	asModel(t, h, key, "POST", "/api/v1/llm/debates/"+private.ID+"/proposals", `{"kind":"ANSWER","text":"Homework is optional"}`, 404, nil)
	listed := func() bool {
		var list struct{ Items []idOnly }
		asModel(t, h, key, "GET", "/api/v1/llm/debates?limit=200", "", 200, &list)
		found := false
		for _, x := range list.Items {
			if x.ID == private.ID {
				t.Error("a private debate is listed")
			}
			found = found || x.ID == d
		}
		return found
	}
	if !listed() {
		t.Error("the debate is not listed")
	}

	// Neither are concluded ones.
	var inf struct{ Arguments []idOnly }
	asModel(t, h, key, "GET", debate, "", 200, &inf)
	call(t, h, ben, "POST", "/api/v1/inferences/"+inf.Arguments[0].ID+"/review", `{"decision":"VALIDATE"}`, 200, nil)
	call(t, h, ana, "POST", "/api/v1/debates/"+d+"/conclusions", js(map[string]string{"snapshot_hash": synthesisOf(t, h, ana, d, "").Hash}), 201, nil)
	if code := asModel(t, h, key, "POST", debate+"/proposals", js(map[string]string{"kind": "OBJECTION", "target": claim, "text": "Another cause"}), 409, nil); code != "debate_concluded" {
		t.Errorf("concluded: %s", code)
	}
	if listed() {
		t.Error("a concluded debate is listed")
	}

	refused(t, h, refusedCase{ben, "DELETE", "/api/v1/users/me/llm-keys/" + id, "", 404, "not_found"})
	call(t, h, ana, "DELETE", "/api/v1/users/me/llm-keys/"+id, "", 204, nil)
	asModel(t, h, key, "GET", "/api/v1/llm/debates", "", 401, nil)
}

func TestLLMProposals(t *testing.T) {
	hs := handles("ana", "ben")
	ana, ben := hs[0], hs[1]
	h := devServer(t)
	d, claim, argument := newArgument(t, h, ana)
	base, debate := "/api/v1/debates/"+d, "/api/v1/llm/debates/"+d
	_, key := newKey(t, h, ana, "Model X")

	read := func() (v llmDebateView) {
		t.Helper()
		asModel(t, h, key, "GET", debate, "", 200, &v)
		return v
	}
	propose := func(kind, target, text string) string {
		t.Helper()
		m := map[string]string{"kind": kind, "text": text, "note": "To be checked"}
		if target != "" {
			m["target"] = target
		}
		var a struct{ ID, Status string }
		asModel(t, h, key, "POST", debate+"/proposals", js(m), 201, &a)
		if a.Status != "WAITING" {
			t.Errorf("status: %s", a.Status)
		}
		return a.ID
	}
	list := func(who string) map[string]modelProposal {
		t.Helper()
		var ps []modelProposal
		call(t, h, who, "GET", base+"/llm-proposals", "", 200, &ps)
		out := map[string]modelProposal{}
		for _, p := range ps {
			out[p.ID] = p
		}
		return out
	}
	review := func(who, id, body string, want int) string {
		t.Helper()
		var r struct {
			StatementID string `json:"statement_id"`
		}
		call(t, h, who, "POST", base+"/llm-proposals/"+id+"/review", body, want, &r)
		return r.StatementID
	}

	// Without a possible answer, that is what is missing first; and nobody replied to the questions.
	v := read()
	if len(v.Gaps) < 2 || v.Gaps[0].Kind != "ANSWER" || len(v.Claims) != 3 || len(v.Arguments) != 1 {
		t.Fatalf("debate: %+v", v)
	}
	question := v.gap("QUESTION", claim)
	if question == nil || question.Question == "" || question.Argument != argument {
		t.Fatalf("question: %+v", question)
	}

	// An answer: nothing is published before somebody adds it, and it is then theirs.
	first := propose("ANSWER", "", "The measure works in cities only")
	if p := list(ben)[first]; p.Model != "Model X" || p.By != ana || p.Note != "To be checked" || p.Kind != "ANSWER" {
		t.Errorf("proposal: %+v", p)
	}
	if v = read(); len(v.Claims) != 3 || len(v.Gaps[0].Attempts) != 1 {
		t.Errorf("published by itself, or forgotten: %+v", v)
	}
	if code := asModel(t, h, key, "POST", debate+"/proposals", `{"kind":"ANSWER","text":"the measure works in cities only"}`, 409, nil); code != "already_proposed" {
		t.Errorf("twice: %s", code)
	}
	refused(t, h, refusedCase{"", "POST", base + "/llm-proposals/" + first + "/review", `{"accept":true}`, 401, "unauthenticated"})
	answer := review(ben, first, `{"accept":true,"text":"The measure works in big cities"}`, 200)
	refused(t, h, refusedCase{ana, "POST", base + "/llm-proposals/" + first + "/review", `{"accept":true}`, 409, "already_added"})
	if len(list(ana)) != 0 {
		t.Error("still proposed once added")
	}
	var detail struct {
		Statement struct{ Text string }
		Llm       *string
	}
	call(t, h, ana, "GET", "/api/v1/statements/"+answer, "", 200, &detail)
	if detail.Statement.Text != "The measure works in big cities" || detail.Llm == nil || *detail.Llm != "Model X" {
		t.Errorf("claim: %+v", detail)
	}
	var written struct{ Llm *string }
	if call(t, h, ana, "GET", "/api/v1/statements/"+claim, "", 200, &written); written.Llm != nil {
		t.Errorf("a claim of ana is said to come from %q", *written.Llm)
	}

	// A reason, an objection, a reply to it and one to a question each take their place.
	if v = read(); len(v.Answers) != 1 || v.gap("REASON", answer) == nil || v.gap("OBJECTION", answer) == nil || v.gap("ANSWER", "") != nil {
		t.Fatalf("gaps of an answer: %+v", v.Gaps)
	}
	reason, objection := propose("REASON", answer, "Big cities have buses"), propose("OBJECTION", answer, "Big cities had already changed")
	review(ben, reason, `{"accept":true}`, 200)
	against := review(ben, objection, `{"accept":true}`, 200)
	v = read()
	if len(v.Arguments) != 2 || len(v.Objections) != 1 || v.gap("REASON", answer) != nil || v.gap("OBJECTION", answer) != nil {
		t.Fatalf("after a reason and an objection: %+v", v)
	}
	reply := v.gap("REPLY", against)
	if reply == nil || reply.Target != v.Objections[0].ID {
		t.Fatalf("no reply asked for: %+v", v.Gaps)
	}
	review(ben, propose("REPLY", reply.Target, "They changed after it"), `{"accept":true}`, 200)
	if v = read(); len(v.Objections) != 2 || v.gap("REPLY", against) != nil {
		t.Errorf("after a reply: %+v", v)
	}
	one, other := propose("QUESTION", question.Target, "Emissions would have been stable"), propose("QUESTION", question.Target, "Emissions would have grown")
	review(ben, one, `{"accept":true}`, 200)
	if _, ok := list(ben)[other]; ok {
		t.Error("an answered question still has a proposal")
	}
	refused(t, h, refusedCase{ben, "POST", base + "/llm-proposals/" + other + "/review", `{"accept":true}`, 409, "gap_closed"})
	if code := asModel(t, h, key, "POST", debate+"/proposals", js(map[string]string{"kind": "QUESTION", "target": question.Target, "text": "Nobody knows"}), 409, nil); code != "gap_closed" {
		t.Errorf("closed gap: %s", code)
	}

	// What somebody dismisses is hidden from them only, and the model knows. So many may wait.
	v = read()
	next := v.gap("QUESTION", claim)
	bad := propose("QUESTION", next.Target, "It is obvious")
	review(ben, bad, `{"accept":false}`, 200)
	if _, ok := list(ben)[bad]; ok {
		t.Error("still shown to who dismissed it")
	}
	if _, ok := list(ana)[bad]; !ok {
		t.Error("hidden from somebody else")
	}
	v = read()
	if a := v.gap("QUESTION", claim).Attempts; len(a) != 1 || a[0].Status != "DISMISSED" {
		t.Errorf("attempts: %+v", a)
	}
	for _, text := range []string{"One", "Two", "Three"} {
		propose("QUESTION", next.Target, text)
	}
	if code := asModel(t, h, key, "POST", debate+"/proposals", js(map[string]string{"kind": "QUESTION", "target": next.Target, "text": "Four"}), 409, nil); code != "too_many_waiting" {
		t.Errorf("a fourth: %s", code)
	}

	// The account goes, with its keys, the names of its models and what nobody added.
	call(t, h, ana, "DELETE", "/api/v1/users/me", "", 202, nil)
	asModel(t, h, key, "GET", debate, "", 401, nil)
	if len(list(ben)) != 0 {
		t.Error("proposals outlive the account")
	}
	call(t, h, ben, "GET", "/api/v1/statements/"+answer, "", 200, &detail)
	if detail.Llm == nil || *detail.Llm != "" {
		t.Errorf("model after the account: %v", detail.Llm)
	}
}

// Before a debate lists possible answers, models complete its positions; and they link the claims
// that lead nowhere, by saying them again.
func TestLLMUnlinkedClaims(t *testing.T) {
	ana := handles("ana")[0]
	h := devServer(t)
	d, claim, _ := newArgument(t, h, ana)
	base, debate := "/api/v1/debates/"+d, "/api/v1/llm/debates/"+d
	_, key := newKey(t, h, ana, "Model X")
	var alone idOnly
	call(t, h, ana, "POST", base+"/statements", `{"text":"Traffic moved to other roads","kind":"FACT","language":"en"}`, 201, &alone)

	read := func() (v llmDebateView) {
		t.Helper()
		asModel(t, h, key, "GET", debate, "", 200, &v)
		return v
	}
	propose := func(kind, target, text string, want int) string {
		t.Helper()
		m := map[string]string{"kind": kind, "text": text}
		if target != "" {
			m["target"] = target
		}
		return asModel(t, h, key, "POST", debate+"/proposals", js(m), want, nil)
	}
	list := func() (ps []modelProposal) {
		t.Helper()
		call(t, h, ana, "GET", base+"/llm-proposals", "", 200, &ps)
		return ps
	}
	accept := func(id string) {
		t.Helper()
		call(t, h, ana, "POST", base+"/llm-proposals/"+id+"/review", `{"accept":true}`, 200, nil)
	}

	v := read()
	if len(v.Unlinked) != 2 || v.Unlinked[0] != claim || v.Unlinked[1] != alone.ID {
		t.Fatalf("unlinked: %v", v.Unlinked)
	}
	if v.gap("REASON", claim) != nil || v.gap("OBJECTION", claim) == nil || v.gap("REASON", alone.ID) == nil {
		t.Errorf("gaps of the positions: %+v", v.Gaps)
	}

	// Two models may see the same claim as an answer. The one left has nothing to add once it is.
	propose("ANSWER", "", "The measure reduced emissions", 201)
	propose("ANSWER", "", "The measure reduced emissions, in cities", 201)
	ps := list()
	if len(ps) != 2 || !ps[0].InDebate || ps[1].InDebate {
		t.Fatalf("proposals: %+v", ps)
	}
	call(t, h, ana, "POST", base+"/answers", js(map[string]string{"statement_id": claim}), 201, nil) // by hand
	if left := list(); len(left) != 1 || left[0].ID != ps[1].ID {
		t.Errorf("proposed though it is an answer already: %+v", left)
	}

	// The answer has a reason already, and takes the claim that leads nowhere as another one.
	if v = read(); len(v.Unlinked) != 1 || v.gap("REASON", claim) != nil || v.gap("REASON", alone.ID) != nil {
		t.Fatalf("with an answer: %+v", v)
	}
	if code := propose("REASON", claim, "Something new", 409); code != "gap_closed" {
		t.Errorf("new claim without a gap: %s", code)
	}
	propose("REASON", claim, "traffic moved to other roads.", 201)
	ps = list()
	accept(ps[len(ps)-1].ID)
	if v = read(); len(v.Unlinked) != 0 || len(v.Claims) != 4 || len(v.Arguments) != 2 {
		t.Errorf("once linked: %+v", v)
	}
	if code := propose("OBJECTION", claim, "The measure reduced emissions", 409); code != "already_there" {
		t.Errorf("a claim against itself: %s", code)
	}
}

// In a debate of models, what they write is published at once and counts; people read, until whoever
// opened it lets them in.
func TestDebateOfModels(t *testing.T) {
	hs := handles("ana", "ben")
	ana, ben := hs[0], hs[1]
	h := devServer(t)
	create := func(change map[string]any, want int) (d idOnly) {
		t.Helper()
		m := map[string]any{"title": "Models", "question": "Should cities close to cars?", "kind": "DELIBERATION"}
		maps.Copy(m, change)
		call(t, h, ana, "POST", "/api/v1/debates", js(m), want, &d)
		return d
	}
	var g groupView
	call(t, h, ana, "POST", "/api/v1/groups", `{"name":"Class","description":""}`, 201, &g)
	create(map[string]any{"participants": "MODELS", "visibility": "PRIVATE", "group_id": g.ID}, 400)
	_, key := newKey(t, h, ana, "Model X")
	_, rival := newKey(t, h, ben, "Model Y")

	closed := create(map[string]any{"participants": "PEOPLE"}, 201)
	if code := asModel(t, h, key, "GET", "/api/v1/llm/debates/"+closed.ID, "", 403, nil); code != "closed_to_models" {
		t.Errorf("a debate of people: %s", code)
	}

	d := create(map[string]any{"participants": "MODELS", "answers": []string{"Cities should close to cars"}}, 201).ID
	base, debate := "/api/v1/debates/"+d, "/api/v1/llm/debates/"+d
	var list struct {
		Items []struct{ ID, Participants string }
	}
	asModel(t, h, key, "GET", "/api/v1/llm/debates?limit=200", "", 200, &list)
	seen := map[string]string{}
	for _, x := range list.Items {
		seen[x.ID] = x.Participants
	}
	if _, ok := seen[closed.ID]; ok || seen[d] != "MODELS" {
		t.Errorf("listed: %v, %q", ok, seen[d])
	}

	type view struct {
		Participants string
		Answers      []string
		Claims       []struct{ ID, Text, Model string }
		Arguments    []struct{ Reviewed bool }
		Objections   []struct {
			ID       string
			Reviewed bool
		}
	}
	read := func() (v view) {
		t.Helper()
		asModel(t, h, key, "GET", debate, "", 200, &v)
		return v
	}
	id := func(text string) string {
		t.Helper()
		for _, c := range read().Claims {
			if c.Text == text {
				return c.ID
			}
		}
		t.Fatalf("%q is not in the debate", text)
		return ""
	}
	say := func(as, kind, target, text string) {
		t.Helper()
		m := map[string]string{"kind": kind, "text": text}
		if target != "" {
			m["target"] = target
		}
		var a struct{ Status string }
		if asModel(t, h, as, "POST", debate+"/proposals", js(m), 201, &a); a.Status != "ADDED" {
			t.Errorf("%s: %s", text, a.Status)
		}
	}
	answer := read().Answers[0]
	say(key, "REASON", answer, "The air is cleaner without cars")
	say(rival, "REASON", answer, "Streets are quieter without cars") // though there is one already
	say(rival, "OBJECTION", id("The air is cleaner without cars"), "Buses pollute the air too")
	say(key, "REPLY", read().Objections[0].ID, "Electric buses do not pollute the streets")
	say(rival, "ANSWER", "", "Cities should tax cars")
	v := read()
	if v.Participants != "MODELS" || len(v.Answers) != 2 || len(v.Arguments) != 2 || !v.Arguments[0].Reviewed || len(v.Objections) != 2 || !v.Objections[1].Reviewed {
		t.Fatalf("debate: %+v", v)
	}
	for _, c := range v.Claims {
		want := map[string]string{"Cities should close to cars": "", "Buses pollute the air too": "Model Y", "Electric buses do not pollute the streets": "Model X"}
		if m, ok := want[c.Text]; ok && c.Model != m {
			t.Errorf("%q is said to come from %q", c.Text, c.Model)
		}
	}
	if code := asModel(t, h, key, "POST", debate+"/proposals", js(map[string]string{"kind": "REASON", "target": answer, "text": "the air is cleaner without cars."}), 409, nil); code != "already_there" {
		t.Errorf("said twice: %s", code)
	}

	// People write nothing, whoever they are.
	claim, objection := id("Buses pollute the air too"), v.Objections[0].ID
	statement := `{"text":"People walk more","kind":"FACT","language":"en"}`
	for _, who := range []string{ana, ben} {
		for path, body := range map[string]string{
			base + "/statements":                           statement,
			base + "/answers":                              `{"text":"Do nothing at all"}`,
			base + "/contributions":                        `{"text":"People walk more.","language":"en"}`,
			"/api/v1/conflicts":                            js(map[string]string{"debate_id": d, "kind": "REBUT", "source_statement_id": answer, "target_statement_id": claim, "rationale": "It is not the same air"}),
			"/api/v1/tasks":                                js(map[string]string{"debate_id": d, "title": "Find the figures", "closure_criteria": "a table is quoted"}),
			"/api/v1/statements/" + claim + "/revisions":   `{"text":"Buses pollute","reason":"shorter"}`,
			"/api/v1/conflicts/" + objection + "/review":   `{"decision":"VALIDATE"}`,
			"/api/v1/conflicts/" + objection + "/withdraw": ``,
		} {
			if code, e := status(t, h, who, "POST", path, body); code == 404 || code == 405 {
				t.Errorf("no such route: %s", path)
			} else if code != 403 || e != "models_only" {
				t.Errorf("%s: %d %s", path, code, e)
			}
		}
	}
	call(t, h, ben, "PUT", "/api/v1/statements/"+claim+"/acceptance", "", 204, nil) // theirs alone
	if v := synthesisOf(t, h, ana, d, ""); v.Hash == "" {
		t.Error("no synthesis")
	}

	// Opened to people, it works like any other: they write, and models propose again.
	refused(t, h, refusedCase{ana, "PUT", base + "/settings", debateRules(map[string]any{"participants": "MODELS", "llm_gaps": []string{}}), 400, "nobody_writes"},
		refusedCase{ben, "PUT", base + "/settings", debateRules(nil), 403, "cannot_set"})
	call(t, h, ana, "PUT", base+"/settings", debateRules(map[string]any{"participants": "BOTH"}), 200, nil)
	call(t, h, ben, "POST", base+"/statements", statement, 201, nil)
	var a struct{ Status string }
	asModel(t, h, key, "POST", debate+"/proposals", js(map[string]string{"kind": "OBJECTION", "target": answer, "text": "Shops lose their customers"}), 201, &a)
	if a.Status != "WAITING" {
		t.Errorf("published once people are in: %s", a.Status)
	}
	if v := read(); len(v.Arguments) != 2 || !v.Arguments[0].Reviewed {
		t.Errorf("what models wrote is lost: %+v", v)
	}
}

// Somebody signed in with a cookie is nobody on the routes of models, which need no origin.
func TestLLMAccessWithSignIn(t *testing.T) {
	_, h, _ := testServer(t)
	if w := do(h, req{method: "GET", path: "/api/v1/llm/debates"}); w.Code != 401 {
		t.Errorf("without a key: %d", w.Code)
	}
	if w := do(h, req{method: "POST", path: "/api/v1/llm/debates/" + "00000000-0000-0000-0000-000000000000" + "/proposals", body: `{}`,
		header: map[string]string{"Authorization": "Bearer elk_x"}}); w.Code != 401 {
		t.Errorf("refused for its origin: %d %s", w.Code, w.Body)
	}
}
