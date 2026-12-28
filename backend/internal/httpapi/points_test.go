package httpapi

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	api "elenchi/internal/apigen"
)

type pointSaying struct {
	ID, Text, Author, Llm, Camp string
	Accepted                    bool
}

type pointView struct {
	Key, Text, Reason, Author, Answer string
	Stand                             *bool
	Camps                             []string
	For, Against                      []pointSaying
}

type pointSeen struct {
	ID, Kind, Text, Result, Choice string
	Settled                        bool
	Views                          []pointView
	Posts                          []struct {
		ID, Author, Text string
		Mine, Adds       bool
		Claim            *pointSaying
		Place            struct {
			View, Answers string
			Limits        bool
		}
	}
}

type pointsSeen struct {
	Points []pointSeen
	More   int
	News   *struct {
		Replies []struct {
			To      struct{ ID, Text string }
			Saying  pointSaying
			Objects bool
			Point   string
		}
		Moved   []struct{ Camp, Point, Before, After string }
		Views   []struct{ Point, Text, Author string }
		Settled []struct{ ID string }
		Others  int
	}
}

func pointsAs(t *testing.T, h http.Handler, who, debate string) (v pointsSeen) {
	t.Helper()
	call(t, h, who, "GET", debate+"/points", "", 200, &v)
	return v
}

func (v pointsSeen) of(t *testing.T, id string) pointSeen {
	t.Helper()
	for _, p := range v.Points {
		if p.ID == id {
			return p
		}
	}
	t.Fatalf("no point %s in %+v", id, v.Points)
	return pointSeen{}
}

func (p pointSeen) view(t *testing.T, key string) pointView {
	t.Helper()
	for _, v := range p.Views {
		if v.Key == key {
			return v
		}
	}
	t.Fatalf("no view %s in %+v", key, p.Views)
	return pointView{}
}

func TestPointsBetweenPeople(t *testing.T) {
	hs := handles("ana", "ben", "cleo")
	ana, ben, cleo := hs[0], hs[1], hs[2]
	h := devServer(t)
	debate, answer, reason, _ := ownScene(t, h, ana, ben, nil)
	id := strings.TrimPrefix(debate, "/api/v1/debates/")
	at := debate + "/points/" + id

	v := pointsAs(t, h, "", debate) // anybody can read it
	question := v.of(t, id)
	toll := question.view(t, answer)
	if len(v.Points) != 1 || question.Kind != "QUESTION" || len(question.Views) != 2 || toll.Text != "Il faut un péage" || toll.Author != ana ||
		len(toll.For) != 1 || toll.For[0].Text != "Un péage réduit les bouchons" || len(toll.Against) != 1 || v.News != nil {
		t.Fatalf("the question: %+v", v)
	}

	// A view that is theirs alone.
	refused(t, h, refusedCase{"", "PUT", at + "/choice", js(map[string]string{"view": answer}), 401, "unauthenticated"},
		refusedCase{cleo, "PUT", at + "/choice", `{"view":"YES"}`, 404, "not_found"},
		refusedCase{cleo, "PUT", debate + "/points/" + uuid.NewString() + "/choice", `{"view":"UNSURE"}`, 404, "not_found"})
	call(t, h, cleo, "PUT", at+"/choice", js(map[string]string{"view": answer}), 204, nil)
	if got := pointsAs(t, h, cleo, debate).of(t, id).Choice; got != answer {
		t.Errorf("chose %q", got)
	}
	if got := pointsAs(t, h, ben, debate).of(t, id).Choice; got != "" {
		t.Errorf("somebody else reads the view of cleo: %q", got)
	}

	// None of the views is theirs: they add one, with why.
	mine := `{"text":"Il faut livrer la nuit","reason":"Les camions bloquent les rues le matin"}`
	var added struct {
		ID   string `json:"contribution_id"`
		View string
	}
	call(t, h, cleo, "POST", at+"/views", mine, 201, &added)
	refused(t, h, refusedCase{ben, "POST", at + "/views", mine, 409, "already_view"}, refusedCase{ben, "POST", at + "/views", `{"text":"   "}`, 400, "invalid_text"})
	question = pointsAs(t, h, cleo, debate).of(t, id)
	if w := question.view(t, added.View); question.Choice != added.View || len(question.Views) != 3 || w.Author != cleo || len(w.For) != 1 || w.For[0].Text != "Les camions bloquent les rues le matin" ||
		len(question.Posts) != 1 || !question.Posts[0].Adds || !question.Posts[0].Mine {
		t.Errorf("with a third answer: %+v", question)
	}
	var as answersView
	call(t, h, ben, "GET", debate+"/answers", "", 200, &as)
	if len(as.Answers) != 3 {
		t.Errorf("answers of the debate: %+v", as.Answers)
	}

	// A message is a reason for the view taken, at once, and its author can place it otherwise.
	send := func(who, point, text string, place map[string]any) string {
		t.Helper()
		var out struct {
			ID string `json:"contribution_id"`
		}
		call(t, h, who, "POST", debate+"/points/"+point+"/posts", js(map[string]any{"text": text, "place": place}), 201, &out)
		return out.ID
	}
	msg := send(ben, id, "La nuit, les rues sont vides", map[string]any{"view": added.View})
	question = pointsAs(t, h, cleo, debate).of(t, id)
	if w := question.view(t, added.View); len(w.For) != 2 || w.For[1].Author != ben || question.Posts[1].Mine {
		t.Errorf("a reason for the view of somebody else: %+v", question)
	}
	refused(t, h, refusedCase{cleo, "PUT", "/api/v1/contributions/" + msg + "/place", `{}`, 403, "not_author"},
		refusedCase{ben, "PUT", "/api/v1/contributions/" + msg + "/place", js(map[string]any{"view": answer, "answers": reason.StatementID}), 400, "invalid_place"},
		refusedCase{ben, "PUT", "/api/v1/contributions/" + msg + "/place", `{"limits":true}`, 400, "invalid_place"},
		refusedCase{cleo, "PUT", "/api/v1/contributions/" + added.ID + "/place", `{}`, 409, "adds_a_view"})
	place := func(to map[string]any) pointSeen {
		t.Helper()
		call(t, h, ben, "PUT", "/api/v1/contributions/"+msg+"/place", js(to), 204, nil)
		return pointsAs(t, h, ben, debate).of(t, id)
	}
	if p := place(map[string]any{"view": answer}); len(p.view(t, added.View).For) != 1 || len(p.view(t, answer).For) != 2 {
		t.Errorf("placed under another view: %+v", p)
	}
	if p := place(map[string]any{}); len(p.view(t, answer).For) != 1 || p.Posts[1].Claim != nil || p.Posts[1].Place.View != "" {
		t.Errorf("as a remark: %+v", p)
	}
	if p := place(map[string]any{"answers": reason.StatementID, "limits": true}); p.Posts[1].Claim == nil || p.Posts[1].Place.Answers != reason.StatementID || !p.Posts[1].Place.Limits {
		t.Errorf("as a limit: %+v", p.Posts[1])
	}

	// A limit leaves the claim out of dispute. An objection makes a point of it, on which one can hold or refuse the claim.
	if v := pointsAs(t, h, ana, debate); len(v.Points) != 1 {
		t.Errorf("a limit is no dispute: %+v", v.Points)
	}
	place(map[string]any{"answers": reason.StatementID})
	disputed := pointsAs(t, h, ana, debate).of(t, reason.StatementID)
	if disputed.Kind != "CLAIM" || disputed.Settled || !*disputed.view(t, "YES").Stand || len(disputed.view(t, "NO").For) != 1 {
		t.Fatalf("the reason is disputed: %+v", disputed)
	}
	send(ana, reason.StatementID, "Un péage n’y fait rien", map[string]any{"view": "NO"})
	if got := pointsAs(t, h, ana, debate).of(t, reason.StatementID).view(t, "NO").For; len(got) != 2 || got[0].Author != ana && got[1].Author != ana {
		t.Errorf("against it: %+v", got)
	}
	call(t, h, cleo, "POST", debate+"/points/"+reason.StatementID+"/views", `{"text":"Cela dépend de son prix"}`, 201, &added)
	if w := pointsAs(t, h, ben, debate).of(t, reason.StatementID).view(t, added.View); w.Text != "Cela dépend de son prix" {
		t.Errorf("a third view: %+v", w)
	}
	call(t, h, cleo, "PUT", "/api/v1/contributions/"+added.ID+"/withdrawal", "", 204, nil)
	if n := len(pointsAs(t, h, ben, debate).of(t, reason.StatementID).Views); n != 2 {
		t.Errorf("%d views once it is withdrawn", n)
	}

	var said []struct{ Kind, Author, Text, Answers string }
	call(t, h, "", "GET", debate+"/in-order", "", 200, &said)
	if len(said) != 4 || said[1].Author != ben || said[1].Answers != "" || said[0].Text != "Il faut livrer la nuit\n\nLes camions bloquent les rues le matin" {
		t.Errorf("in order: %+v", said)
	}

	// What they keep is theirs: it is exported and erased with their account.
	call(t, h, cleo, "PUT", debate+"/visit", `{}`, 204, nil)
	var out struct {
		Choices []struct{ View string } `json:"point_choices"`
		Visits  []any
	}
	call(t, h, cleo, "GET", "/api/v1/users/me/export", "", 200, &out)
	if len(out.Choices) != 2 || len(out.Visits) != 1 {
		t.Errorf("exported: %+v", out)
	}
}

func TestNewsSinceTheLastVisit(t *testing.T) {
	hs := handles("ana", "ben")
	ana, ben := hs[0], hs[1]
	h := devServer(t)
	debate, answer, reason, _ := ownScene(t, h, ana, ben, nil)
	id := strings.TrimPrefix(debate, "/api/v1/debates/")
	visit := func(body string) *pointsSeen {
		t.Helper()
		call(t, h, ana, "PUT", debate+"/visit", body, 204, nil)
		v := pointsAs(t, h, ana, debate)
		return &v
	}
	refused(t, h, refusedCase{"", "PUT", debate + "/visit", `{}`, 401, "unauthenticated"})
	if v := visit(`{}`); v.News != nil {
		t.Errorf("a first visit has no news: %+v", v.News)
	}
	if v := visit(`{"read":true}`); v.News != nil {
		t.Errorf("nothing happened: %+v", v.News)
	}
	call(t, h, ben, "POST", debate+"/points/"+id+"/posts", js(map[string]any{"text": "Les bouchons se déplacent", "place": map[string]any{"answers": reason.StatementID}}), 201, nil)
	call(t, h, ben, "POST", debate+"/points/"+id+"/views", `{"text":"Il faut des vélos"}`, 201, nil)
	call(t, h, ana, "POST", debate+"/points/"+id+"/posts", js(map[string]any{"text": "Londres l’a fait", "place": map[string]any{"view": answer}}), 201, nil)
	v := visit(`{}`) // the same visit goes on
	if n := v.News; n == nil || n.Others != 2 || len(n.Replies) != 1 || !n.Replies[0].Objects || n.Replies[0].Saying.Author != ben || n.Replies[0].To.ID != reason.StatementID ||
		n.Replies[0].Point != reason.StatementID || len(n.Views) != 1 || n.Views[0].Author != ben || n.Views[0].Point != id {
		t.Errorf("news: %+v", n)
	}
	if v := visit(`{"read":true}`); v.News != nil {
		t.Errorf("once read: %+v", v.News)
	}
}

func TestPointsBetweenCamps(t *testing.T) {
	hs := handles("ana", "ben")
	ana, ben := hs[0], hs[1]
	h := devServer(t)
	var d idOnly
	call(t, h, ana, "POST", "/api/v1/debates", js(map[string]any{"title": "Médecins", "question": "Comment avoir assez de médecins ?", "kind": "DELIBERATION", "language": "fr", "participants": "MODELS"}), 201, &d)
	var made struct {
		Exchange campsView
		Secret   string
	}
	debate := "/api/v1/debates/" + d.ID
	call(t, h, ana, "POST", debate+"/exchanges", `{"model":"Model X","max_turns":16,"camps":true}`, 201, &made)
	x := made.Exchange
	end := func(rest map[string]any) {
		t.Helper()
		rest["number"] = len(x.Turns) + 1
		into := &campsView{}
		if got := asModel(t, h, made.Secret, "POST", "/api/v1/llm/exchange/turns", js(rest), 200, into); got != "" {
			t.Fatalf("ending with %v: %s", rest, got)
		}
		x = *into
	}
	const comes = "Obliger fait venir des médecins"
	for _, c := range []struct {
		outcome      api.LLMIssueOutcome
		agreed, want bool
	}{{"", true, true}, {"", false, false}, {api.IssueNarrowed, true, true}, {api.IssueOpen, true, true}, {api.IssueOpen, false, false}, {api.IssueChoice, true, false}, {api.IssueSettled, false, true}} {
		i := api.LLMIssue{}
		if c.outcome != "" {
			i.Outcome = &c.outcome
		}
		if got := isSettled(i, c.agreed); got != c.want {
			t.Errorf("settled %+v: %v", c, got)
		}
	}
	end(map[string]any{"issues": []string{comes, "La liberté passe avant l’égalité"}, "camps": []any{
		map[string]any{"name": "Régulateurs", "text": "Limiter les cabinets en ville"}, map[string]any{"name": "Attractivité", "text": "Payer mieux à la campagne"}}})
	why := "Un refus pousse à s’installer ailleurs"
	if got := asModel(t, h, made.Secret, "POST", "/api/v1/llm/debates/"+d.ID+"/proposals", js(map[string]any{"kind": "REASON", "target": x.Camps[0].Answer.ID, "text": why, "issues": []string{x.Issues[0].ID}}), 201, nil); got != "" {
		t.Fatal(got)
	}
	stance := func(issue int, holds bool, reason string) map[string]any {
		return map[string]any{"issue": x.Issues[issue].ID, "holds": holds, "reason": reason}
	}
	end(map[string]any{"stances": []any{stance(0, true, "Le choix se réduit"), stance(1, false, "Tous paient")}})
	end(map[string]any{"stances": []any{stance(0, false, "Ils iront à l’hôpital"), stance(1, false, "Chacun y perd")}})

	v := pointsAs(t, h, ben, debate)
	p := v.of(t, x.Issues[0].ID)
	yes, no := p.view(t, "CAMP-1"), p.view(t, "CAMP-2")
	if len(v.Points) != 2 || v.Points[0].ID != p.ID || !v.of(t, x.Issues[1].ID).Settled || !*yes.Stand || *no.Stand || no.Reason != "Ils iront à l’hôpital" ||
		no.Answer != "Payer mieux à la campagne" || len(yes.For) != 1 || yes.For[0].Camp != "Régulateurs" || len(no.Against) != 1 {
		t.Fatalf("the issues: %+v", v)
	}

	// Anybody takes a view there; writing waits until the debate is open to people.
	at := debate + "/points/" + p.ID
	reason := js(map[string]any{"text": "Un ami est parti à l’hôpital", "place": map[string]any{"view": "CAMP-2"}})
	call(t, h, ben, "PUT", at+"/choice", `{"view":"CAMP-2"}`, 204, nil)
	refused(t, h, refusedCase{ben, "POST", at + "/posts", reason, 403, "models_only"})

	// A camp that changes its mind is news.
	call(t, h, ben, "PUT", debate+"/visit", `{}`, 204, nil)
	call(t, h, ben, "PUT", debate+"/visit", `{"read":true}`, 204, nil)
	for !strings.Contains(js(x.Issues[0].Stances), "à côté") {
		rest := map[string]any{}
		for _, c := range x.Camps {
			if c.Name == x.Next.Camp { // it has something to say, or the exchange would end
				if got := asModel(t, h, made.Secret, "POST", "/api/v1/llm/debates/"+d.ID+"/proposals", js(map[string]any{"kind": "REASON", "target": c.Answer.ID, "text": "Une autre raison des " + c.Name}), 201, nil); got != "" {
					t.Fatal(got)
				}
			}
		}
		if x.Next.Camp == "Attractivité" {
			rest["stances"] = []any{stance(0, true, "La plupart iraient à côté")}
		}
		end(rest)
	}
	v = pointsAs(t, h, ben, debate)
	if n := v.News; n == nil || len(n.Moved) != 1 || n.Moved[0].Before != "Ils iront à l’hôpital" || n.Moved[0].After != "La plupart iraient à côté" || len(n.Settled) != 1 || !v.of(t, p.ID).Settled {
		t.Errorf("news of the camps: %+v", v)
	}
	call(t, h, ana, "PUT", debate+"/settings", debateRules(map[string]any{"participants": "BOTH"}), 200, nil)
	call(t, h, ben, "POST", at+"/posts", reason, 201, nil)
	p = pointsAs(t, h, ben, debate).of(t, p.ID)
	no = p.view(t, "CAMP-2")
	if p.Choice != "CAMP-2" || len(no.For) == 0 || no.For[0].Author != ben || p.view(t, "CAMP-1").For[0].Author != ben {
		t.Errorf("a reason of somebody for a camp: %+v", p)
	}
	var read struct {
		Claims []struct{ Text, Model string }
	}
	asModel(t, h, made.Secret, "GET", "/api/v1/llm/debates/"+d.ID, "", 200, &read)
	found := false
	for _, c := range read.Claims { // the issue is a claim now, of who worded it
		found = found || c.Text == comes && strings.HasSuffix(c.Model, "(modérateur)")
	}
	if !found {
		t.Errorf("the issue as a claim: %+v", read.Claims)
	}

	var said []struct{ Kind, Camp, Text, Answers string }
	call(t, h, ben, "GET", debate+"/in-order", "", 200, &said)
	if len(said) < 4 || said[2].Text != why || said[2].Camp != "Régulateurs" || said[2].Answers != "Limiter les cabinets en ville" {
		t.Errorf("in order: %+v", said)
	}
}

func TestPointsWaitForTheReader(t *testing.T) {
	hs := handles("ana", "ben")
	ana, ben := hs[0], hs[1]
	h := devServer(t)
	var d idOnly
	call(t, h, ana, "POST", "/api/v1/debates", js(map[string]any{"title": "Médecins", "question": "Comment avoir assez de médecins ?", "kind": "DELIBERATION", "language": "fr", "participants": "MODELS"}), 201, &d)
	var made struct {
		Exchange campsView
		Secret   string
	}
	debate := "/api/v1/debates/" + d.ID
	call(t, h, ana, "POST", debate+"/exchanges", `{"model":"Model X","max_turns":16,"camps":true}`, 201, &made)
	x := made.Exchange
	end := func(rest map[string]any) {
		t.Helper()
		rest["number"] = len(x.Turns) + 1
		into := &campsView{}
		if got := asModel(t, h, made.Secret, "POST", "/api/v1/llm/exchange/turns", js(rest), 200, into); got != "" {
			t.Fatalf("ending with %v: %s", rest, got)
		}
		x = *into
	}
	end(map[string]any{"issues": []string{"Obliger fait venir des médecins", "La liberté passe avant l’égalité", "Former suffit", "Payer plus suffit", "Un infirmier peut suivre des malades"},
		"camps": []any{map[string]any{"name": "Régulateurs", "text": "Limiter les cabinets en ville"}, map[string]any{"name": "Attractivité", "text": "Payer mieux à la campagne"}}})
	for n, camp := range x.Camps {
		if got := asModel(t, h, made.Secret, "POST", "/api/v1/llm/debates/"+d.ID+"/proposals", js(map[string]any{"kind": "REASON", "target": camp.Answer.ID, "text": "Une raison de " + camp.Name}), 201, nil); got != "" {
			t.Fatal(got)
		}
		var stances []any
		for _, i := range x.Issues {
			stances = append(stances, map[string]any{"issue": i.ID, "holds": n == 0, "reason": "Selon " + camp.Name})
		}
		end(map[string]any{"stances": stances})
	}

	// Three wait at once. Each view taken brings another point, until none is left.
	seen := map[string]bool{}
	for taken := 0; ; taken++ {
		v := pointsAs(t, h, ben, debate)
		waiting := []string{}
		for _, p := range v.Points {
			if p.Choice == "" {
				waiting = append(waiting, p.ID)
			}
		}
		if len(waiting)+v.More != 5-taken || len(waiting) > 3 {
			t.Fatalf("after %d views: %d wait, %d more", taken, len(waiting), v.More)
		}
		if len(waiting) == 0 {
			break
		}
		if seen[waiting[0]] {
			t.Fatalf("the same point again: %s", waiting[0])
		}
		seen[waiting[0]] = true
		view := []string{"CAMP-1", "UNSURE"}[taken%2]
		call(t, h, ben, "PUT", debate+"/points/"+waiting[0]+"/choice", js(map[string]string{"view": view}), 204, nil)
	}
	if v := pointsAs(t, h, ana, debate); v.More != 2 {
		t.Errorf("what somebody chose changed what another sees: %+v", v)
	}
}
