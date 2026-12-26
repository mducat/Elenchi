package httpapi

import (
	"fmt"
	"net/http"
	"testing"
)

type wordingsView struct {
	Question []struct {
		Number                      int
		Text, Reason, Author, Model string
		Arguments, Objections       int
	}
	Proposals []struct {
		ID, Text, Reason, Author, Model string
		Answer                          *struct{ ID, Text string }
		CanAdopt                        bool `json:"can_adopt"`
		CanDismiss                      bool `json:"can_dismiss"`
	}
	Answers []string
}

func reword(t *testing.T, h http.Handler, who, debate string, body map[string]string) (v wordingsView) {
	t.Helper()
	call(t, h, who, "POST", "/api/v1/debates/"+debate+"/wordings", js(body), 200, &v)
	return v
}

// The question of a debate gets clearer: its former words stay, and tell what was written under them.
func TestRewordQuestion(t *testing.T) {
	hs := handles("ana", "ben", "cleo")
	ana, ben, cleo := hs[0], hs[1], hs[2]
	h := devServer(t)
	d, claim, argument := newArgument(t, h, ana)
	base := "/api/v1/debates/" + d
	var was struct{ Question string }
	call(t, h, "", "GET", base, "", 200, &was)
	read := func(who string) (v wordingsView) {
		t.Helper()
		call(t, h, who, "GET", base+"/wordings", "", 200, &v)
		return v
	}
	if v := read(""); len(v.Question) != 1 || v.Question[0].Text != was.Question || v.Question[0].Arguments != 1 || len(v.Proposals) != 0 {
		t.Fatalf("at first: %+v", v)
	}
	call(t, h, ben, "POST", "/api/v1/inferences/"+argument+"/review", `{"decision":"VALIDATE"}`, 200, nil)
	hash := synthesisOf(t, h, ana, d, "").Hash
	call(t, h, ana, "POST", base+"/conclusions", js(map[string]string{"snapshot_hash": hash}), 201, nil)
	refused(t, h, refusedCase{ana, "POST", base + "/wordings", js(map[string]string{"was": was.Question, "text": "Too late?"}), 409, "debate_concluded"})
	call(t, h, ana, "POST", base+"/reopening", `{"reason":"The question is unclear"}`, 204, nil)

	// Others propose, once each.
	clearer := "Should it be done within ten years?"
	refused(t, h, refusedCase{"", "POST", base + "/wordings", js(map[string]string{"was": was.Question, "text": clearer}), 401, "unauthenticated"},
		refusedCase{ben, "POST", base + "/wordings", js(map[string]string{"was": "Something else", "text": clearer}), 409, "wording_changed"},
		refusedCase{ben, "POST", base + "/wordings", js(map[string]string{"was": was.Question, "text": " " + was.Question}), 422, "same_words"})
	reword(t, h, ben, d, map[string]string{"was": was.Question, "text": "Should it be done soon?"})
	v := reword(t, h, ben, d, map[string]string{"was": was.Question, "text": clearer, "reason": "By when?"})
	if len(v.Question) != 1 || len(v.Proposals) != 1 || v.Proposals[0].Text != clearer || v.Proposals[0].Author != ben || v.Proposals[0].CanAdopt || !v.Proposals[0].CanDismiss {
		t.Fatalf("proposed: %+v", v)
	}
	if n := notified(t, h, ana, "WORDING_PROPOSED"); n != 2 {
		t.Errorf("ana is told %d times", n)
	}
	path := base + "/wordings/" + v.Proposals[0].ID
	refused(t, h, refusedCase{cleo, "DELETE", path, "", 403, "cannot_dismiss"})
	call(t, h, ben, "DELETE", path, "", 204, nil)
	refused(t, h, refusedCase{ben, "DELETE", path, "", 404, "not_found"})
	reword(t, h, ben, d, map[string]string{"was": was.Question, "text": clearer, "reason": "By when?"})

	// Who runs the debate takes it up, in its words or not.
	id := read(ana).Proposals[0].ID
	v = reword(t, h, ana, d, map[string]string{"was": was.Question, "text": clearer, "reason": "By when?", "proposal": id})
	if len(v.Question) != 2 || len(v.Proposals) != 0 || v.Question[0].Text != was.Question || v.Question[1].Text != clearer || v.Question[1].Reason != "By when?" ||
		v.Question[0].Arguments != 1 || v.Question[1].Arguments != 0 {
		t.Fatalf("reworded: %+v", v)
	}
	if n := notified(t, h, ben, "QUESTION_REWORDED"); n != 1 {
		t.Errorf("ben is told %d times", n)
	}
	var now struct{ Question string }
	if call(t, h, "", "GET", base, "", 200, &now); now.Question != clearer {
		t.Errorf("the question: %q", now.Question)
	}

	// What was written before says so; the synthesis of that day keeps its question.
	var after idOnly
	call(t, h, ben, "POST", base+"/statements", `{"text":"Ten years are enough","kind":"FACT","language":"en"}`, 201, &after)
	var g struct {
		Nodes []struct {
			ID       string
			Question int
		}
	}
	call(t, h, "", "GET", base+"/graph", "", 200, &g)
	for _, n := range g.Nodes {
		if want := map[string]int{claim: 1, after.ID: 0}; n.ID == claim || n.ID == after.ID {
			if n.Question != want[n.ID] {
				t.Errorf("%s was written under wording %d", n.ID, n.Question)
			}
		}
	}
	var old, draft struct{ Question string }
	call(t, h, "", "GET", base+"/synthesis?number=1", "", 200, &old)
	call(t, h, "", "GET", base+"/synthesis", "", 200, &draft)
	if old.Question != was.Question || draft.Question != clearer {
		t.Errorf("the synthesis asks %q, then %q", old.Question, draft.Question)
	}

	// The rules of the debate can let anybody do it.
	call(t, h, ana, "PUT", base+"/settings", debateRules(map[string]any{"reword": "ANYONE"}), 200, nil)
	if v = reword(t, h, cleo, d, map[string]string{"was": clearer, "text": "Should it be done by 2040?"}); len(v.Question) != 3 || v.Question[2].Author != cleo {
		t.Errorf("by anybody: %+v", v)
	}
}

// An answer gets clearer too. Nobody else rewrites what a person said, but a model has no say.
func TestRewordAnswer(t *testing.T) {
	hs := handles("ana", "ben")
	ana, ben := hs[0], hs[1]
	h := devServer(t)
	var d, answer idOnly
	call(t, h, ana, "POST", "/api/v1/debates", `{"title":"Cars","question":"Should cities close to cars?","kind":"DELIBERATION","language":"en"}`, 201, &d)
	base := "/api/v1/debates/" + d.ID
	vague := "Cities should close to cars when it is necessary"
	var added struct {
		ID string `json:"statement_id"`
	}
	call(t, h, ben, "POST", base+"/answers", js(map[string]string{"text": vague}), 201, &added)
	answer.ID = added.ID
	call(t, h, ana, "POST", base+"/answers/"+answer.ID+"/claims", `{"side":"AGAINST","text":"Nobody knows when it is necessary"}`, 201, nil)
	clear := "Cities should close to cars when the air is unsafe"
	v := reword(t, h, ana, d.ID, map[string]string{"answer": answer.ID, "was": vague, "text": clear, "reason": "Necessary for what?"})
	if len(v.Proposals) != 1 || v.Proposals[0].Answer == nil || v.Proposals[0].CanAdopt || len(v.Answers) != 0 || notified(t, h, ben, "WORDING_PROPOSED") != 1 {
		t.Fatalf("ana proposes it to ben: %+v", v)
	}
	refused(t, h, refusedCase{ana, "POST", base + "/wordings", js(map[string]string{"answer": d.ID, "was": vague, "text": clear}), 400, "not_an_answer"})
	v = reword(t, h, ben, d.ID, map[string]string{"answer": answer.ID, "was": vague, "text": clear, "reason": "Necessary for what?", "proposal": v.Proposals[0].ID})
	if len(v.Proposals) != 0 || len(v.Answers) != 1 || len(v.Question) != 1 {
		t.Fatalf("ben takes it up: %+v", v)
	}
	var g struct {
		Edges []struct{ Type, Former string }
	}
	call(t, h, "", "GET", base+"/graph", "", 200, &g)
	if len(g.Edges) != 1 || g.Edges[0].Former != vague {
		t.Errorf("the objection was made to %+v", g.Edges)
	}
}

func TestModeratorRewords(t *testing.T) {
	hs := handles("ana", "ben")
	ana, ben := hs[0], hs[1]
	h := devServer(t)
	var d idOnly
	question, vague := "Should cities close to cars?", "Cities should close to cars when it is necessary"
	call(t, h, ana, "POST", "/api/v1/debates", js(map[string]any{"title": "Cars", "question": question, "kind": "DELIBERATION", "language": "en", "participants": "MODELS"}), 201, &d)
	var made struct {
		Exchange exchangeView
		Secret   string
	}
	call(t, h, ben, "POST", "/api/v1/debates/"+d.ID+"/exchanges", `{"model":"Model X","max_turns":6}`, 201, &made)
	proposals := "/debates/" + d.ID + "/proposals"
	llm := func(method, path, body string, out any) {
		t.Helper()
		want := 200
		if path == proposals {
			want = 201
		}
		asModel(t, h, made.Secret, method, "/api/v1/llm"+path, body, want, out)
	}
	llm("POST", proposals, js(map[string]string{"kind": "ANSWER", "text": vague}), nil)
	var x exchangeView
	llm("GET", "/exchange", "", &x)
	clear := "Cities should close to cars when the air is unsafe"
	llm("POST", "/exchange/turns", fmt.Sprintf(`{"number":1,"wordings":[{"text":"Should cities ban private cars?","reason":"Which cars?"},{"answer":%q,"text":%q}]}`, x.Answer.ID, clear), nil)

	refused(t, h, refusedCase{ben, "POST", "/api/v1/debates/" + d.ID + "/wordings", js(map[string]string{"was": question, "text": "Which cars?"}), 403, "models_only"})
	var v wordingsView
	call(t, h, ana, "GET", "/api/v1/debates/"+d.ID+"/wordings", "", 200, &v)
	if len(v.Proposals) != 2 || v.Proposals[0].Model != "Model X" || !v.Proposals[0].CanAdopt || !v.Proposals[1].CanAdopt || v.Proposals[1].Answer == nil {
		t.Fatalf("the moderator proposes: %+v", v)
	}
	var read struct {
		Question string
		Former   []string                `json:"former_questions"`
		Proposed []struct{ Text string } `json:"proposed_wordings"`
		Claims   []struct{ Text, Former string }
	}
	if llm("GET", "/debates/"+d.ID, "", &read); read.Question != question || len(read.Former) != 0 || len(read.Proposed) != 2 {
		t.Errorf("nothing changes before a person takes it up: %+v", read)
	}
	for _, p := range v.Proposals {
		b := map[string]string{"was": question, "text": p.Text, "proposal": p.ID}
		if p.Answer != nil {
			b["was"], b["answer"] = vague, p.Answer.ID
		}
		reword(t, h, ana, d.ID, b)
	}
	if llm("GET", "/debates/"+d.ID, "", &read); len(read.Former) != 1 || read.Former[0] != question || len(read.Proposed) != 0 || len(read.Claims) != 1 || read.Claims[0].Text != clear || read.Claims[0].Former != vague {
		t.Errorf("then the agents read it: %+v", read)
	}
	call(t, h, "", "GET", "/api/v1/debates/"+d.ID+"/wordings", "", 200, &v)
	if len(v.Question) != 2 || v.Question[1].Model != "Model X" {
		t.Errorf("the model that suggested it is named: %+v", v.Question)
	}
	if llm("GET", "/exchange", "", &x); x.Answer == nil || x.Answer.Text != clear || x.Next == nil {
		t.Errorf("the exchange goes on: %+v", x)
	}
}
