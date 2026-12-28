package httpapi

import (
	"fmt"
	"strings"
	"testing"

	api "elenchi/internal/apigen"
	"elenchi/internal/db"
	"elenchi/internal/pg"
)

// Once an exchange is over, however it went, bringing its summary up to date takes one turn of each side, then the
// moderator's. So it does when it goes on after somebody stopped it.
func TestUpdatingASummaryTakesOneTurnOfEach(t *testing.T) {
	for camps := 2; camps <= 4; camps++ {
		sides := []side{}
		for i := range camps {
			sides = append(sides, side{api.RoleCamp, string(rune('A' + i))})
		}
		play := func(turns []db.LlmTurn, limit, stopAfter int) (string, []db.LlmTurn) {
			out := ""
			for {
				n := nextTurn(turns, sides, limit, false, false, false)
				if n.Number > limit {
					t.Fatalf("%d camps: turn %d of %d", camps, n.Number, limit)
				}
				v := db.LlmTurn{Role: string(n.Role), Camp: pg.TextPtr(n.Camp)}
				switch turns = append(turns, v); {
				case n.Last:
					return out + "M", turns
				case n.Camp == nil:
					out += "m"
				case n.Closing:
					out += *n.Camp
				default:
					out += strings.ToLower(*n.Camp)
				}
				if len(out) == stopAfter {
					return out, turns
				}
				if limit == 12+camps { // they had something to say when they debated
					turns[len(turns)-1].Written = 1
				}
			}
		}
		all := "ABCD"[:camps]
		_, over := play(nil, 12+camps, 0)
		got, again := play(over, len(over)+camps+1, 0)
		if got != all+"M" {
			t.Errorf("%d camps: %s", camps, got)
		}
		if got, _ = play(again, len(again)+camps+1, 0); got != all+"M" {
			t.Errorf("%d camps, a second time: %s", camps, got)
		}
		for stop := 1; stop <= camps; stop++ {
			_, half := play(over, len(over)+camps+1, stop)
			if got, _ = play(half, len(half)+camps+1, 0); got != all[stop:]+"M" {
				t.Errorf("%d camps, stopped after %d: %s", camps, stop, got)
			}
		}
	}
}

type subsView struct {
	Opened []struct {
		ID, Question, State, Summary string
		Camps                        []struct{ Name, Text string }
		Turns                        int
		Counted                      bool
		ByModerator                  bool `json:"by_moderator"`
		Why                          string
	}
	Proposed    []struct{ ID, Question, Why string }
	Camps       []string
	CanOpen     bool `json:"can_open"`
	CanUpdate   bool `json:"can_update"`
	UpdateTurns int  `json:"update_turns"`
}

type agentView struct {
	campsView
	UpdatesAfter int `json:"updates_after"`
	Parent       *struct {
		Question, Summary string
		Camps             []struct{ Name, Text string }
		Granted           []struct {
			Text string
			By   []string
		}
	}
	SubQuestions []struct {
		Question, Summary string
		Granted           []struct {
			Text string
			By   []string
		}
		Checks []struct{ Fact string }
	} `json:"sub_questions"`
	MayAsk  *int `json:"may_ask"`
	Asked   []string
	MayOpen bool `json:"may_open"`
	Led     bool
	CanRun  bool `json:"can_run"`
	Aside   *struct {
		DebateID string `json:"debate_id"`
		Question string
	}
}

func TestSubQuestions(t *testing.T) {
	hs := handles("ana", "ben")
	ana, ben := hs[0], hs[1]
	h := devServer(t)
	type started struct {
		Exchange agentView
		Secret   string
	}
	open := func(who, url string, body map[string]any) (id string) {
		t.Helper()
		var d idOnly
		call(t, h, who, "POST", url, js(body), 201, &d)
		return d.ID
	}
	d := open(ana, "/api/v1/debates", map[string]any{"title": "Richesse", "question": "Comment limiter la concentration ?", "kind": "DELIBERATION", "language": "fr", "participants": "MODELS"})
	debate := "/api/v1/debates/" + d
	subs := func(who string) (v subsView) {
		t.Helper()
		call(t, h, who, "GET", debate+"/subquestions", "", 200, &v)
		return v
	}
	start := func(debate string) (s started) {
		t.Helper()
		call(t, h, ana, "POST", "/api/v1/debates/"+debate+"/exchanges", `{"model":"Model X","max_turns":6,"camps":true}`, 201, &s)
		return s
	}
	// play has the agents of an exchange end their turns until it is over, or `until` turns are.
	camps := []any{map[string]any{"name": "Taxer", "text": "Taxer le stock"}, map[string]any{"name": "Partager", "text": "Partager à la source"}}
	play := func(key string, until int, last map[string]any) (x agentView) {
		t.Helper()
		for {
			x = agentView{}
			asModel(t, h, key, "GET", "/api/v1/llm/exchange", "", 200, &x)
			if x.Next == nil || len(x.Turns) == until {
				return x
			}
			body := map[string]any{"note": x.Next.Role + x.Next.Camp}
			if len(x.Turns) == 0 {
				body["camps"] = camps
			}
			if x.Next.Last {
				body = last
			}
			body["number"] = len(x.Turns) + 1
			asModel(t, h, key, "POST", "/api/v1/llm/exchange/turns", js(body), 200, nil)
		}
	}
	if v := subs(ana); !v.CanOpen || v.CanUpdate || len(v.Opened)+len(v.Proposed)+len(v.Camps) != 0 {
		t.Errorf("before any exchange: %+v", v)
	}

	// The moderator proposes some with its summary: three at most, each once.
	ask := func(q string) any { return map[string]any{"question": q, "why": "Pas tranché"} }
	first := start(d)
	asModel(t, h, first.Secret, "POST", "/api/v1/llm/exchange/situation", `{"facts":[{"kind":"SCALE","text":"10 % détiennent 54 %","url":"https://example.org/parts","source":"Institut, Parts"}],"missing":[]}`, 200, nil)
	x := play(first.Secret, 0, nil)
	if x.MayAsk == nil || *x.MayAsk != 3 || x.Parent != nil {
		t.Errorf("what its agents know: %+v", x)
	}
	if x = play(first.Secret, 2, nil); x.Turns[1].Note != "" {
		t.Errorf("a camp leaves a note outside an update: %+v", x.Turns[1])
	}
	play(first.Secret, -1, map[string]any{"note": "Premier bilan.\n\nLa suite.", "questions": []any{ask("Faut-il un impôt mondial ?"), ask("faut-il un impôt  mondial ?"), ask("Comment limiter la concentration ?")}})
	v := subs(ana)
	if len(v.Proposed) != 1 || v.Proposed[0].Why != "Pas tranché" || len(v.Camps) != 2 || v.CanUpdate {
		t.Fatalf("proposed: %+v", v)
	}
	if v := subs(ben); v.CanOpen {
		t.Error("somebody else can open one")
	}

	// A person opens it, maybe in other words.
	url := debate + "/subquestions"
	body := func(more ...any) map[string]any {
		b := map[string]any{"question": "Un impôt mondial est-il possible ?", "camps": v.Camps}
		for i := 0; i < len(more); i += 2 {
			b[more[i].(string)] = more[i+1]
		}
		return b
	}
	call(t, h, ben, "POST", url, js(body()), 403, nil)
	call(t, h, ana, "POST", url, js(body("camps", []string{"Taxer"})), 400, nil)
	call(t, h, ana, "POST", url, js(body("camps", []string{"Taxer", "Inconnus"})), 400, nil)
	child := open(ana, url, body("proposed", v.Proposed[0].ID))
	call(t, h, ana, "POST", url, js(body("proposed", v.Proposed[0].ID)), 409, nil)
	v = subs(ana)
	if len(v.Opened) != 1 || len(v.Proposed) != 0 || v.Opened[0].State != "WAITING" || v.Opened[0].ID != child {
		t.Fatalf("opened: %+v", v)
	}
	var read struct {
		Parent   struct{ ID, Title string }
		Settings struct{ Participants string }
	}
	call(t, h, ben, "GET", "/api/v1/debates/"+child, "", 200, &read)
	if read.Parent.ID != d || read.Settings.Participants != "MODELS" {
		t.Errorf("the sub-question: %+v", read)
	}
	var home struct{ Items []idOnly }
	call(t, h, ana, "GET", "/api/v1/debates?limit=100", "", 200, &home)
	there := map[string]bool{}
	for _, i := range home.Items {
		there[i.ID] = true
	}
	if !there[d] || there[child] {
		t.Errorf("listed at home: the debate %v, its sub-question %v", there[d], there[child])
	}
	call(t, h, ana, "POST", "/api/v1/debates/"+child+"/subquestions", js(map[string]any{"question": "Et encore ?"}), 403, nil)

	// Its agents know where it comes from, and propose nothing below.
	second := start(child)
	var same struct { // the facts that the larger debate starts from, that its sides can contest too
		Situation []struct {
			ID, Text string
			Disputes []struct{ Side string }
		}
		MaySituate bool `json:"may_situate"`
	}
	asModel(t, h, second.Secret, "GET", "/api/v1/llm/exchange", "", 200, &same)
	if len(same.Situation) != 1 || same.Situation[0].Text != "10 % détiennent 54 %" || same.MaySituate {
		t.Fatalf("where things stand: %+v", same)
	}
	call(t, h, ana, "POST", "/api/v1/debates/"+child+"/situation/"+same.Situation[0].ID+"/contest", `{"text":"Année trop ancienne"}`, 204, nil)
	if asModel(t, h, first.Secret, "GET", "/api/v1/llm/exchange", "", 200, &same); len(same.Situation[0].Disputes) != 1 {
		t.Errorf("contested in the sub-question: %+v", same)
	}
	x = play(second.Secret, 1, nil)
	if x.Parent == nil || x.Parent.Summary != "Premier bilan.\n\nLa suite." || len(x.Parent.Camps) != 2 || x.Parent.Camps[0].Text != "Taxer le stock" || x.MayAsk != nil {
		t.Errorf("what its agents know: %+v", x)
	}
	if v = subs(ana); v.Opened[0].State != "RUNNING" || v.Opened[0].Turns != 1 || v.CanUpdate {
		t.Errorf("running: %+v", v)
	}
	update := debate + "/exchanges/" + first.Exchange.ID + "/update"
	call(t, h, ana, "POST", update, "", 409, nil)
	play(second.Secret, -1, map[string]any{"note": "Possible à quelques-uns.\n\nDétails.", "questions": []any{ask("Une question de trop ?")}})
	v = subs(ana)
	if o := v.Opened[0]; o.State != "OVER" || o.Summary != "Possible à quelques-uns." || o.Counted || !v.CanUpdate || v.UpdateTurns != 3 || len(v.Proposed) != 0 {
		t.Errorf("over: %+v", v)
	}

	// The summary takes it up when somebody asks: each camp has one turn, then the moderator.
	call(t, h, ben, "POST", update, "", 403, nil)
	var more started
	call(t, h, ana, "POST", update, "", 200, &more)
	before := len(more.Exchange.Turns)
	if more.Exchange.UpdatesAfter != before || more.Exchange.EndReason != "" {
		t.Errorf("going on: %+v", more.Exchange)
	}
	asModel(t, h, first.Secret, "GET", "/api/v1/llm/exchange", "", 401, nil)
	x = play(more.Secret, before+1, nil)
	if len(x.SubQuestions) != 1 || x.SubQuestions[0].Summary != "Possible à quelques-uns.\n\nDétails." || *x.MayAsk != 3 || len(x.Asked) != 2 {
		t.Errorf("what its agents know then: %+v", x)
	}
	if v = subs(ana); v.CanUpdate || v.Opened[0].Counted {
		t.Errorf("meanwhile: %+v", v)
	}
	x = play(more.Secret, -1, map[string]any{"note": "Second bilan.", "questions": []any{ask("Q un ?"), ask("Q deux ?"), ask("Un impôt mondial est-il possible ?")}})
	if len(x.Turns) != before+3 || x.Turns[before].Note != "CAMPTaxer" || x.Turns[before+1].Note != "CAMPPartager" || x.Turns[before+2].Note != "Second bilan." {
		t.Errorf("each has a word: %+v", x.Turns[before:])
	}
	if v = subs(ana); v.CanUpdate || !v.Opened[0].Counted || len(v.Proposed) != 2 {
		t.Errorf("up to date: %+v", v)
	}
	call(t, h, ana, "POST", update, "", 409, nil)

	// One that is put aside is not proposed again.
	aside := url + "/" + v.Proposed[0].ID + "/dismiss"
	call(t, h, ben, "POST", aside, "", 403, nil)
	call(t, h, ana, "POST", aside, "", 204, nil)
	call(t, h, ana, "POST", aside, "", 409, nil)
	if v = subs(ana); len(v.Proposed) != 1 {
		t.Errorf("put aside: %+v", v.Proposed)
	}
	asModel(t, h, more.Secret, "GET", "/api/v1/llm/exchange", "", 200, &x)
	if *x.MayAsk != 2 || len(x.Asked) != 4 {
		t.Errorf("room left: %d, asked: %v", *x.MayAsk, x.Asked)
	}
}

// The moderator opens one sub-question by itself: the exchange waits for it, then goes on with what it came to.
func TestModeratorOpensASubQuestion(t *testing.T) {
	ana := handles("ana")[0]
	h := devServer(t)
	type started struct {
		Exchange agentView
		Secret   string
	}
	const turns, mine = "/api/v1/llm/exchange/turns", "/api/v1/llm/exchange"
	// begin has the camps of a new debate speak until the moderator can open a sub-question.
	begin := func(opens bool) (debate, key string, x agentView) {
		t.Helper()
		var d idOnly
		call(t, h, ana, "POST", "/api/v1/debates", js(map[string]any{"title": "Richesse", "question": "Comment limiter la concentration ?", "kind": "DELIBERATION", "language": "fr", "participants": "MODELS"}), 201, &d)
		var s started
		call(t, h, ana, "POST", "/api/v1/debates/"+d.ID+"/exchanges", js(map[string]any{"model": "Model X", "max_turns": 12, "camps": true, "opens_questions": opens}), 201, &s)
		for n := 1; n < 9; n++ {
			body := map[string]any{"number": n, "opens": map[string]any{"question": "Trop tôt ?"}} // at turn 4, it chooses what to go into
			if n == 1 {
				body["camps"] = []any{map[string]any{"name": "Taxer", "text": "Taxer le stock"}, map[string]any{"name": "Partager", "text": "Partager à la source"}}
			}
			if n > 1 && x.Next.Camp != "" {
				for _, c := range x.Camps {
					if c.Name == x.Next.Camp {
						asModel(t, h, s.Secret, "POST", "/api/v1/llm/debates/"+d.ID+"/proposals", js(map[string]any{"kind": "REASON", "target": c.Answer.ID, "text": fmt.Sprintf("Raison %d", n)}), 201, nil)
					}
				}
			}
			x = agentView{}
			asModel(t, h, s.Secret, "POST", turns, js(body), 200, &x)
			if x.Aside != nil || x.MayOpen != (opens && n == 8) {
				t.Fatalf("after turn %d: %+v", n, x)
			}
		}
		return d.ID, s.Secret, x
	}
	ask := func(number int, q string) string {
		return js(map[string]any{"number": number, "opens": map[string]any{"question": q, "why": "Tout en dépend"}, "done": true})
	}
	subs := func(d string) (v subsView) {
		t.Helper()
		call(t, h, ana, "GET", "/api/v1/debates/"+d+"/subquestions", "", 200, &v)
		return v
	}

	d, key, _ := begin(false) // who started it did not let it
	x := agentView{}
	asModel(t, h, key, "POST", turns, js(map[string]any{"number": 9, "opens": map[string]any{"question": "Faut-il un accord mondial ?"}, "not_opened": "Rien n’en dépend"}), 200, &x)
	if v := subs(d); len(v.Opened) != 0 || x.Turns[8].NotOpened != "" {
		t.Errorf("opened without being let: %+v", v)
	}
	asModel(t, h, key, "POST", mine+"/aside", "", 409, nil)

	_, key, _ = begin(true) // it says why it opens none
	asModel(t, h, key, "POST", turns, `{"number":9,"not_opened":"Rien n’en dépend"}`, 200, &x)
	if x.Aside != nil || x.Turns[8].NotOpened != "Rien n’en dépend" {
		t.Errorf("why not: %+v", x)
	}

	d, key, _ = begin(true)
	x = agentView{}
	asModel(t, h, key, "POST", turns, ask(9, "Faut-il un accord mondial ?"), 200, &x)
	if x.Aside == nil || x.Aside.Question != "Faut-il un accord mondial ?" || x.MayOpen || x.Next == nil || x.Next.Last {
		t.Fatalf("waits: %+v", x)
	}
	v := subs(d)
	if len(v.Opened) != 1 || !v.Opened[0].ByModerator || v.Opened[0].Why != "Tout en dépend" || v.Opened[0].State != "RUNNING" || len(v.Proposed) != 0 {
		t.Fatalf("opened: %+v", v)
	}
	asModel(t, h, key, "POST", turns, `{"number":10}`, 409, nil) // it waits
	var old, below started
	asModel(t, h, key, "POST", mine+"/aside", "", 200, &old)
	asModel(t, h, key, "POST", mine+"/aside", "", 200, &below) // taken up again after a stop
	asModel(t, h, old.Secret, "GET", mine, "", 401, nil)
	x = agentView{}
	asModel(t, h, below.Secret, "GET", mine, "", 200, &x)
	if !x.Led || x.Aside != nil || x.CanRun || x.Parent == nil || len(x.Parent.Camps) != 2 || x.MayOpen {
		t.Errorf("what its agents know: %+v", x)
	}
	var there []agentView
	call(t, h, ana, "GET", "/api/v1/debates/"+v.Opened[0].ID+"/exchanges", "", 200, &there)
	if len(there) != 1 || !there[0].Led || there[0].CanRun {
		t.Errorf("read on its page: %+v", there)
	}
	for {
		x = agentView{}
		asModel(t, h, below.Secret, "GET", mine, "", 200, &x)
		if x.Next == nil {
			break
		}
		body := map[string]any{"number": len(x.Turns) + 1, "note": "Quelques pays suffisent."}
		if len(x.Turns) == 0 {
			body["camps"] = []any{map[string]any{"name": "Taxer", "text": "Non"}, map[string]any{"name": "Partager", "text": "Oui"}}
		}
		asModel(t, h, below.Secret, "POST", turns, js(body), 200, nil)
	}

	// The turns that follow have what it came to, and the summary took it up without being asked to.
	x = agentView{}
	asModel(t, h, key, "GET", mine, "", 200, &x)
	if x.Aside != nil || len(x.SubQuestions) != 1 || x.SubQuestions[0].Summary != "Quelques pays suffisent." || x.SubQuestions[0].Granted == nil || x.SubQuestions[0].Checks == nil {
		t.Fatalf("goes on: %+v", x)
	}
	if v = subs(d); v.Opened[0].Counted || v.CanUpdate {
		t.Errorf("before the summary: %+v", v)
	}
	for x.Next != nil {
		n := len(x.Turns) + 1
		if x.MayOpen {
			t.Errorf("turn %d opens a second one", n)
		}
		x = agentView{}
		asModel(t, h, key, "POST", turns, js(map[string]any{"number": n, "note": "Bilan"}), 200, &x)
	}
	if v = subs(d); !v.Opened[0].Counted || v.CanUpdate {
		t.Errorf("after the summary: %+v", v)
	}

	// Whoever stops the exchange stops what it waits for.
	d, key, x = begin(true)
	asModel(t, h, key, "POST", turns, ask(9, "Faut-il un accord mondial ?"), 200, &x)
	call(t, h, ana, "POST", "/api/v1/debates/"+d+"/exchanges/"+x.ID+"/stop", "", 204, nil)
	if v = subs(d); v.Opened[0].State != "STOPPED" {
		t.Errorf("stopped: %+v", v)
	}

	// Stopped alone, the exchange goes on without it.
	d, key, x = begin(true)
	asModel(t, h, key, "POST", turns, ask(9, "Faut-il un accord mondial ?"), 200, &x)
	asModel(t, h, key, "POST", mine+"/aside", "", 200, &below)
	call(t, h, ana, "POST", "/api/v1/debates/"+subs(d).Opened[0].ID+"/exchanges/"+below.Exchange.ID+"/stop", "", 204, nil)
	x = agentView{}
	asModel(t, h, key, "POST", turns, `{"number":10}`, 200, &x)
	if x.Aside != nil || len(x.SubQuestions) != 0 {
		t.Errorf("without it: %+v", x)
	}
}
