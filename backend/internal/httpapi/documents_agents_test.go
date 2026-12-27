package httpapi

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	api "elenchi/internal/apigen"
	"elenchi/internal/config"
)

// boardOfAgents is a private debate of models in a group of ana, with ben and cleo.
func boardOfAgents(t *testing.T, h http.Handler, ana, ben, cleo string) (group, debate string) {
	t.Helper()
	var g struct {
		ID         string
		InviteCode string `json:"invite_code"`
	}
	call(t, h, ana, "POST", "/api/v1/groups", `{"name":"The board"}`, 201, &g)
	for _, who := range []string{ben, cleo} {
		call(t, h, who, "POST", "/api/v1/groups/join", `{"code":"`+g.InviteCode+`"}`, 200, nil)
	}
	var d idOnly
	call(t, h, ben, "POST", "/api/v1/debates", js(map[string]any{"title": "Board", "question": "Do we draw lots?", "kind": "DELIBERATION", "language": "fr",
		"group_id": g.ID, "visibility": "PRIVATE", "participants": "MODELS", "answers": []string{"The board should be drawn by lot"}}), 201, &d)
	return g.ID, d.ID
}

func TestAgentsReadDocuments(t *testing.T) {
	hs := handles("ana", "ben", "cleo", "zoe", "admin")
	ana, ben, cleo, zoe, admin := hs[0], hs[1], hs[2], hs[3], hs[4]
	h := devServerWith(t, func(c *config.Config) { c.AdminHandles = []string{admin} })
	group, debate := boardOfAgents(t, h, ana, ben, cleo)
	base := "/api/v1/debates/" + debate
	_, _, rules := upload(t, h, cleo, debate, "Statutes.pdf", fixture(t, "statutes.pdf")) // while only models write
	_, _, table := upload(t, h, cleo, debate, "meetings.xlsx", fixture(t, "meetings.xlsx"))
	_, _, secret := upload(t, h, cleo, debate, "Salaries.txt", []byte("The assembly keeps this to itself."))
	if rules.ForAgents || table.ForAgents || secret.Name == "" {
		t.Fatal("agents read a document that nobody let them read")
	}

	// Only a member sends the debate to a model.
	body := `{"model":"Model X","max_turns":12}`
	refused(t, h, refusedCase{admin, "POST", base + "/exchanges", body, 403, "members_only"}, refusedCase{zoe, "POST", base + "/exchanges", body, 404, "not_found"})
	var made struct {
		Exchange struct {
			ID       string
			Private  bool
			MayCheck int `json:"may_check"`
		}
		Secret string
	}
	call(t, h, ben, "POST", base+"/exchanges", body, 201, &made)
	key := made.Secret
	if !made.Exchange.Private || made.Exchange.MayCheck != 0 {
		t.Errorf("%+v", made.Exchange)
	}
	agent := func(method, path string, body any, want int, out any) string {
		t.Helper()
		text := ""
		if body != nil {
			text = js(body)
		}
		return asModel(t, h, key, method, "/api/v1/llm"+path, text, want, out)
	}

	// Its key opens this debate, and another key of the same person does not.
	agent("GET", "/debates/"+debate, nil, 200, nil)
	_, other := newKey(t, h, ben, "Model X")
	asModel(t, h, other, "GET", "/api/v1/llm/debates/"+debate, "", 404, nil)
	asModel(t, h, other, "GET", "/api/v1/llm/documents", "", 404, nil)
	var listed api.LLMDebateList
	agent("GET", "/debates?limit=100", nil, 200, &listed)
	for _, d := range listed.Items {
		if d.Id.String() == debate {
			t.Error("a private debate is listed")
		}
	}

	// Nothing is read until somebody says so: who added the document, or a moderator of the group.
	var have api.AgentDocuments
	if agent("GET", "/documents", nil, 200, &have); len(have.Documents) != 0 {
		t.Fatalf("%+v", have)
	}
	read := func(b map[string]any, want int) (out api.AgentReading, code string) {
		t.Helper()
		code = agent("POST", "/documents/read", b, want, &out)
		return out, code
	}
	calculate := func(want int, formulas ...string) (out api.AgentResults, code string) {
		t.Helper()
		code = agent("POST", "/documents/calculate", map[string]any{"turn": 1, "document": table.Id, "sheet": 1, "formulas": formulas}, want, &out)
		return out, code
	}
	read(map[string]any{"turn": 1, "document": rules.Id, "from": 1}, 404)
	calculate(404, "SUM(B2:B3)")
	let := func(d api.Document) string {
		return base + "/documents/" + d.Id.String() + "/agents"
	}
	refused(t, h, refusedCase{ben, "PUT", let(rules), `{"allowed":true}`, 403, "not_your_document"}, refusedCase{admin, "PUT", let(rules), `{"allowed":true}`, 404, "not_found"})
	var now api.Document
	if call(t, h, cleo, "PUT", let(rules), `{"allowed":true}`, 200, &now); !now.ForAgents {
		t.Error("not let in")
	}
	call(t, h, ana, "PUT", let(table), `{"allowed":true}`, 200, nil)

	// The outline: titles, and headings of columns. Not the paragraphs, the cells, nor the other document.
	w := do(h, req{method: "GET", path: "/api/v1/llm/documents", header: map[string]string{"Authorization": "Bearer " + key}}).Body.String()
	w = strings.NewReplacer(rules.Id.String(), "", table.Id.String(), "").Replace(w) // ids are random, and can have these figures
	for _, word := range []string{"scrutin secret", "412", "2019", "Salaries", secret.Id.String()} {
		if strings.Contains(w, word) {
			t.Errorf("the outline has %q: %s", word, w)
		}
	}
	agent("GET", "/documents", nil, 200, &have)
	if len(have.Documents) != 2 || len(have.Documents[0].Titles) != 4 || have.Documents[0].Titles[2].Text != "Article 14. Composition du conseil" || have.Documents[0].MoreTitles {
		t.Fatalf("%+v", have.Documents)
	}
	if c := have.Documents[1].Sheets[0].Columns; c[1].Title != "Membres" || c[1].Cells != "B2:B6" || !c[1].Numbers || c[0].Numbers {
		t.Errorf("%+v", c)
	}

	// Excerpts.
	x, _ := read(map[string]any{"turn": 1, "document": rules.Id, "from": 4}, 200)
	if len(x.Excerpts) != 1 || len(x.Excerpts[0].Paragraphs) != 4 || x.Excerpts[0].Paragraphs[3].Position != 7 || x.Left != 5 {
		t.Errorf("%+v", x)
	}
	x, _ = read(map[string]any{"turn": 1, "words": "membres présents à l'assemblée"}, 200)
	if len(x.Excerpts) == 0 || x.Excerpts[0].Paragraphs[0].Position != 9 {
		t.Errorf("%+v", x)
	}
	for _, e := range x.Excerpts {
		if e.Document != rules.Id || e.Paragraphs[0].Position >= 4 && e.Paragraphs[0].Position <= 7 {
			t.Errorf("given again, or from another document: %+v", e)
		}
	}
	for _, b := range []map[string]any{{"turn": 1}, {"turn": 1, "from": 2}, {"turn": 1, "from": 2, "document": rules.Id, "words": "bureau"}} {
		read(b, 400)
	}
	read(map[string]any{"turn": 1, "document": rules.Id, "from": 99}, 404)
	read(map[string]any{"turn": 1, "document": secret.Id, "from": 1}, 404)
	if _, code := read(map[string]any{"turn": 2, "document": rules.Id, "from": 1}, 409); code != "turn_over" {
		t.Error(code)
	}
	for range x.Left {
		read(map[string]any{"turn": 1, "document": rules.Id, "from": 1}, 200)
	}
	if _, code := read(map[string]any{"turn": 1, "document": rules.Id, "from": 1}, 409); code != "read_enough" {
		t.Error(code)
	}

	// What is calculated, once the moderator is over.
	agent("POST", "/exchange/turns", map[string]any{"number": 1, "note": "Go"}, 200, nil)
	calc := func(want int, formulas ...string) (out api.AgentResults, code string) {
		t.Helper()
		code = agent("POST", "/documents/calculate", map[string]any{"turn": 2, "document": table.Id, "sheet": 1, "formulas": formulas}, want, &out)
		return out, code
	}
	got, _ := calc(200, "c2/b2", "SUM(B2:B3)", "SUM(B2:B99)")
	if len(got.Results) != 3 || *got.Results[0].Result != "0.3592" || got.Results[0].Formula != "=C2 / B2" || *got.Results[1].Result != "858" || got.Results[2].Error == nil || got.Results[2].Id != nil || got.Left != 10 {
		t.Fatalf("%+v", got)
	}

	// What was read and calculated comes with the next turn, and is not counted twice. Plain numbers count for nothing.
	again, _ := calc(200, "=C2/B2", "9440-5000")
	if again.Left != 10 || *again.Results[0].Id != *got.Results[0].Id || again.Results[1].Id != nil || again.Results[1].Error != nil || *again.Results[1].Result != "4440" {
		t.Errorf("%+v", again)
	}
	agent("GET", "/documents", nil, 200, &have)
	if len(have.Results) != 2 || have.Results[0].Id != *got.Results[0].Id || have.Results[1].Formula != "=SUM(B2:B3)" || !have.Documents[0].Opened || !have.Documents[1].Opened {
		t.Errorf("%+v", have.Results)
	}
	at := map[int]bool{}
	for _, x := range have.Read {
		for _, p := range x.Paragraphs {
			if at[p.Position] || x.Document != rules.Id {
				t.Errorf("twice, or of another document: %+v", p)
			}
			at[p.Position] = true
		}
	}
	if !at[1] || !at[4] || !at[7] || !at[9] {
		t.Errorf("%v", at)
	}
	x, _ = read(map[string]any{"turn": 2, "words": "membres présents à l'assemblée"}, 200)
	if !slices.ContainsFunc(x.Elsewhere, func(p api.AgentPlace) bool { return p.Position == 9 }) {
		t.Errorf("not told where it is: %+v", x)
	}
	for _, e := range x.Excerpts {
		if at[e.Paragraphs[0].Position] {
			t.Errorf("given again: %+v", e)
		}
	}

	// A claim quotes what is there, and nothing else.
	answer := func() string {
		var d struct{ Answers []string }
		agent("GET", "/debates/"+debate, nil, 200, &d)
		return d.Answers[0]
	}()
	propose := func(text string, want int, quotes ...map[string]any) (a api.LLMAttempt, code string) {
		t.Helper()
		code = agent("POST", "/debates/"+debate+"/proposals", map[string]any{"kind": "REASON", "target": answer, "text": text, "turn": 2, "quotes": quotes}, want, &a)
		return a, code
	}
	for _, q := range []map[string]any{
		{"document": rules.Id, "position": 6, "words": "élus pour dix ans"}, {"document": rules.Id, "position": 5, "words": "au scrutin secret"}, {"document": rules.Id, "position": 99, "words": "au scrutin secret"},
		{"document": secret.Id, "position": 1, "words": "keeps this to itself"}, {"result": uuid.NewString()},
	} {
		if _, code := propose("The rules say something", 422, q); code != "not_in_document" {
			t.Errorf("%v: %s", q, code)
		}
	}
	propose("The rules say something", 400, map[string]any{"document": rules.Id})
	propose("The board is elected by secret ballot", 201, map[string]any{"document": rules.Id, "position": 6, "words": "élus par l'assemblée générale pour trois ans"})
	propose("A third of the members came in 2019", 201, map[string]any{"result": got.Results[0].Id})
	graph := do(h, req{method: "GET", path: base + "/graph", header: map[string]string{DevUserHeader: ben}}).Body.String()
	if strings.Contains(graph, "say something") {
		t.Error("a claim with a false quote was published")
	}
	agent("GET", "/documents", nil, 200, &have)
	if len(have.Quotes) != 2 || *have.Quotes[0].Words != "élus par l’assemblée générale pour trois ans" || *have.Quotes[1].Formula != "=C2 / B2" || *have.Quotes[1].Result != "0.3592" {
		t.Fatalf("%+v", have.Quotes)
	}
	var cited []api.DocumentCitation
	call(t, h, ben, "GET", "/api/v1/statements/"+have.Quotes[1].Claim.String()+"/document-citations", "", 200, &cited)
	if len(cited) != 1 || *cited[0].Formula != "=C2 / B2" || *cited[0].Cells != "B2:C2" || (*cited[0].Values)[0][1] != "148" || *cited[0].DocumentDebateId != uuid.MustParse(debate) {
		t.Errorf("%+v", cited)
	}

	// No fact is looked up online.
	refusedBody := map[string]any{"before": 2, "checks": []map[string]any{{"claim": have.Quotes[0].Claim, "fact": "The board is elected", "verdict": "NOT_FOUND", "finding": "Nothing found"}}}
	if code := agent("POST", "/exchange/checks", refusedBody, 409, nil); code != "enough_checks" {
		t.Error(code)
	}

	// The group sees all that was given, and nobody else does.
	var sent []api.DocumentSent
	call(t, h, cleo, "GET", base+"/documents-sent", "", 200, &sent)
	kinds := map[api.DocumentSentKind]int{}
	for _, v := range sent {
		kinds[v.Kind]++
	}
	if kinds[api.SentOutline] != 2 || kinds[api.SentPassages] < 5 || kinds[api.SentResult] != 2 || *sent[2].Document != "Statutes.pdf" || *sent[2].Page != 2 || *sent[2].LastPosition != 7 {
		t.Errorf("%v %+v", kinds, sent)
	}
	for _, who := range []string{zoe, admin} {
		if code, _ := status(t, h, who, "GET", base+"/documents-sent", ""); code != 404 {
			t.Errorf("%s gets %d", who, code)
		}
	}
	for _, path := range []string{"/debates", "/discover", "/ideas", "/statements/" + have.Quotes[0].Claim.String(), "/debates/" + debate + "/exchanges", "/debates/" + debate + "/comparisons", "/search?q=ballot"} {
		w := do(h, req{method: "GET", path: "/api/v1" + path, header: map[string]string{DevUserHeader: zoe}})
		if strings.Contains(w.Body.String(), "secret ballot") || strings.Contains(w.Body.String(), "draw lots") || strings.Contains(w.Body.String(), "Statutes") {
			t.Errorf("%s tells an outsider about a private debate: %s", path, w.Body)
		}
	}
	refused(t, h, refusedCase{ben, "POST", "/api/v1/comparisons", fmt.Sprintf(`{"model":"Model X","debates":[%q,%q]}`, debate, uuid.NewString()), 409, "not_comparable"})

	// Taken back, a document is read no more, nor quoted, nor what quotes it. Deleted, nothing of it stays.
	call(t, h, cleo, "PUT", let(rules), `{"allowed":false}`, 200, nil)
	agent("POST", "/documents/read", map[string]any{"turn": 2, "document": rules.Id, "from": 1}, 404, nil)
	if _, code := propose("The board has twelve members", 422, map[string]any{"document": rules.Id, "position": 5, "words": "douze membres"}); code != "not_in_document" {
		t.Error(code)
	}
	have = api.AgentDocuments{}
	if agent("GET", "/documents", nil, 200, &have); len(have.Documents) != 1 || len(have.Quotes) != 1 || len(have.Read) != 0 || len(have.Results) != 2 {
		t.Errorf("%+v", have)
	}
	call(t, h, ana, "DELETE", base+"/documents/"+table.Id.String(), "", 204, nil)
	sent = nil
	call(t, h, cleo, "GET", base+"/documents-sent", "", 200, &sent)
	for _, v := range sent {
		if v.Kind == api.SentResult && (v.Document != nil || v.Formula != nil || v.Result != nil || v.Cells != nil) {
			t.Errorf("left of a deleted document: %+v", v)
		}
	}

	// An administrator can stop it, not take its key. Who leaves the group takes away what their agents read.
	var seen []api.LLMExchange
	call(t, h, admin, "GET", base+"/exchanges", "", 200, &seen)
	if !seen[0].CanStop || seen[0].CanDefend || seen[0].CanJoin != nil {
		t.Errorf("%+v", seen[0])
	}
	var me idOnly
	call(t, h, ben, "GET", "/api/v1/users/me", "", 200, &me)
	call(t, h, ana, "DELETE", "/api/v1/groups/"+group+"/members/"+me.ID, "", 204, nil)
	agent("GET", "/debates/"+debate, nil, 404, nil)
	agent("GET", "/documents", nil, 404, nil)
	agent("GET", "/exchange", nil, 404, nil)
}

func TestSubQuestionReadsDocuments(t *testing.T) {
	hs := handles("ana", "ben", "cleo")
	ana, ben, cleo := hs[0], hs[1], hs[2]
	h := devServer(t)
	_, debate := boardOfAgents(t, h, ana, ben, cleo)
	base := "/api/v1/debates/" + debate
	_, _, rules := upload(t, h, ben, debate, "Statutes.pdf", fixture(t, "statutes.pdf"))
	upload(t, h, ben, debate, "Private.txt", []byte("Not for agents."))
	call(t, h, ben, "PUT", base+"/documents/"+rules.Id.String()+"/agents", `{"allowed":true}`, 200, nil)
	var sub idOnly
	call(t, h, ben, "POST", base+"/subquestions", `{"question":"How many members vote?"}`, 201, &sub)
	var made struct{ Secret string }
	call(t, h, ben, "POST", "/api/v1/debates/"+sub.ID+"/exchanges", `{"model":"Model X","max_turns":6}`, 201, &made)
	var have api.AgentDocuments
	asModel(t, h, made.Secret, "GET", "/api/v1/llm/documents", "", 200, &have)
	if len(have.Documents) != 1 || have.Documents[0].Id != rules.Id {
		t.Fatalf("%+v", have)
	}
	asModel(t, h, made.Secret, "GET", "/api/v1/llm/debates/"+debate, "", 200, nil) // the larger one
	for _, d := range []string{debate, sub.ID} {
		var sent []api.DocumentSent
		if call(t, h, cleo, "GET", "/api/v1/debates/"+d+"/documents-sent", "", 200, &sent); len(sent) != 1 || sent[0].DebateId.String() != sub.ID || sent[0].DocumentDebateId.String() != debate {
			t.Errorf("%+v", sent)
		}
	}
}
