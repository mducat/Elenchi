package httpapi

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
)

type ownMove struct {
	ID, To, State, Effect string
	Claims                []string
}

type ownChoices struct {
	Lean       string           `json:"lean,omitempty"`
	Claims     []map[string]any `json:"claims"`
	Objections []map[string]any `json:"objections"`
	Pairs      []map[string]any `json:"pairs"`
}

type ownViewed struct {
	Choices ownChoices
	Claims  []struct{ ID, Text, Author string }
	Answers []struct {
		StatementID         string `json:"statement_id"`
		Fate                string
		Reasons, Objections []ownMove
	}
	Weigh      *ownMove
	Next       *struct{ Claim string }
	Hinges     []struct{ Claim, Answer, Fate string }
	AskedAgain []struct{ ID string } `json:"asked_again"`
}

func (v ownViewed) author(claim string) string {
	for _, c := range v.Claims {
		if c.ID == claim {
			return c.Author
		}
	}
	return "?"
}

// An answer with a reason and an objection, both reviewed.
func ownScene(t *testing.T, h http.Handler, ana, ben string, fields map[string]any) (debate, answer string, reason, objection linkView) {
	t.Helper()
	b := map[string]any{"title": "Centre", "question": "Que faire du centre ?", "kind": "DELIBERATION", "language": "fr", "answers": []string{"Il faut un péage", "Il faut des bus gratuits"}}
	for k, v := range fields {
		b[k] = v
	}
	var d idOnly
	call(t, h, ana, "POST", "/api/v1/debates", js(b), 201, &d)
	debate = "/api/v1/debates/" + d.ID
	var as answersView
	call(t, h, ana, "GET", debate+"/answers", "", 200, &as)
	answer = as.Answers[0].StatementID
	say := func(side, text string) (l linkView) {
		call(t, h, ana, "POST", debate+"/answers/"+answer+"/claims", js(map[string]string{"side": side, "text": text}), 201, &l)
		return l
	}
	reason, objection = say("FOR", "Un péage réduit les bouchons"), say("AGAINST", "Un péage pèse sur les ménages modestes")
	call(t, h, ben, "POST", "/api/v1/inferences/"+reason.InferenceID+"/review", `{"decision":"VALIDATE"}`, 200, nil)
	call(t, h, ben, "POST", "/api/v1/conflicts/"+objection.ConflictID+"/review", `{"decision":"VALIDATE"}`, 200, nil)
	return debate, answer, reason, objection
}

func TestOwnView(t *testing.T) {
	hs := handles("ana", "ben", "cleo")
	ana, ben, cleo := hs[0], hs[1], hs[2]
	h := devServer(t)
	debate, answer, reason, objection := ownScene(t, h, ana, ben, nil)
	path := debate + "/own-view"
	refused(t, h, refusedCase{"", "GET", path, "", 401, "unauthenticated"},
		refusedCase{"", "PUT", path, js(ownChoices{Claims: []map[string]any{}, Objections: []map[string]any{}, Pairs: []map[string]any{}}), 401, "unauthenticated"},
		refusedCase{"", "DELETE", path, "", 401, "unauthenticated"})

	var v ownViewed
	get := func(user string) ownViewed {
		t.Helper()
		v = ownViewed{}
		call(t, h, user, "GET", path, "", 200, &v)
		return v
	}
	put := func(c ownChoices) ownViewed {
		t.Helper()
		for _, list := range []*[]map[string]any{&c.Claims, &c.Objections, &c.Pairs} {
			if *list == nil {
				*list = []map[string]any{}
			}
		}
		v = ownViewed{}
		call(t, h, cleo, "PUT", path, js(c), 200, &v)
		return v
	}
	claim := func(id string, agrees bool) map[string]any { return map[string]any{"id": id, "agrees": agrees} }

	if get(cleo); v.Next == nil || v.Next.Claim != reason.StatementID || v.Answers[0].Fate != "OPEN" || len(v.Choices.Claims) != 0 {
		t.Fatalf("before anything: %+v", v)
	}
	if got := v.author(reason.StatementID); got != "" {
		t.Errorf("who wrote it is told beforehand: %q", got)
	}
	choices := ownChoices{Lean: answer, Claims: []map[string]any{claim(reason.StatementID, true), claim(objection.StatementID, true), claim(uuid.NewString(), true)}}
	if put(choices); v.Answers[0].Fate != "DOUBTFUL" || v.Weigh == nil || v.Weigh.ID != objection.ConflictID || v.Weigh.To != answer {
		t.Errorf("agreeing with an objection fells nothing by itself: %+v", v)
	}
	if len(v.Choices.Claims) != 2 || v.author(reason.StatementID) != ana {
		t.Errorf("claims = %+v, author %q", v.Choices.Claims, v.author(reason.StatementID))
	}
	choices.Objections = []map[string]any{{"id": objection.ConflictID, "effect": "LIMITS"}}
	if put(choices); v.Answers[0].Fate != "FOLLOWS_WITH_LIMITS" || v.Weigh != nil || v.Next != nil || len(v.Hinges) != 1 || v.Hinges[0].Claim != reason.StatementID {
		t.Errorf("as a limit: %+v", v)
	}
	choices.Objections[0]["effect"] = "FELLS"
	if put(choices); v.Answers[0].Fate != "SET_ASIDE" {
		t.Errorf("once it fells the answer: %+v", v)
	}

	// It is theirs: the author of the debate reads their own, which is empty.
	if get(ana); len(v.Choices.Claims) != 0 || v.Choices.Lean != "" {
		t.Errorf("somebody else reads it: %+v", v.Choices)
	}
	if get(cleo); v.Answers[0].Fate != "SET_ASIDE" || v.Choices.Lean != answer {
		t.Errorf("kept: %+v", v)
	}

	// Worded again, a claim is asked again, with what its objection did. A full stop changes nothing.
	revise := func(id, text string) string {
		t.Helper()
		var next idOnly
		call(t, h, ana, "POST", "/api/v1/statements/"+id+"/revisions", js(map[string]string{"text": text, "reason": "plus précis"}), 201, &next)
		return next.ID
	}
	v2 := revise(objection.StatementID, "Un péage pèse sur les ménages modestes.")
	if get(cleo); v.Answers[0].Fate != "SET_ASIDE" || len(v.AskedAgain) != 0 {
		t.Errorf("after a full stop: %+v", v)
	}
	v3 := revise(v2, "Un péage coûte 60 euros par mois à qui habite loin")
	if get(cleo); v.Answers[0].Fate != "DOUBTFUL" || len(v.AskedAgain) != 1 || v.AskedAgain[0].ID != v3 || len(v.Choices.Objections) != 0 || v.Next == nil || v.Next.Claim != v3 {
		t.Errorf("reworded: %+v", v)
	}

	// Where one stands can still be looked for once the debate is over.
	call(t, h, ana, "POST", debate+"/conclusions", js(map[string]string{"snapshot_hash": synthesisOf(t, h, "", strings.TrimPrefix(debate, "/api/v1/debates/"), "").Hash}), 201, nil)
	if put(v.Choices); v.Answers[0].Fate != "DOUBTFUL" {
		t.Errorf("concluded: %+v", v)
	}

	var export struct {
		OwnViews []struct {
			DebateID string `json:"debate_id"`
			Choices  ownChoices
		} `json:"own_views"`
	}
	call(t, h, cleo, "GET", "/api/v1/users/me/export", "", 200, &export)
	if len(export.OwnViews) != 1 || len(export.OwnViews[0].Choices.Claims) != 1 {
		t.Errorf("export: %+v", export)
	}
	call(t, h, cleo, "DELETE", path, "", 204, nil)
	if get(cleo); len(v.Choices.Claims) != 0 {
		t.Errorf("erased: %+v", v)
	}
}

func TestOwnViewGoesWithTheAccount(t *testing.T) {
	hs := handles("ana", "ben")
	ana, ben := hs[0], hs[1]
	d := newDiscussion(t, ana, nil)
	debate, _, reason, _ := ownScene(t, d.h, ana, ben, nil)
	call(t, d.h, ben, "PUT", debate+"/own-view", `{"claims":[{"id":"`+reason.StatementID+`"}],"objections":[],"pairs":[]}`, 200, nil)
	kept := func() (n int) {
		t.Helper()
		if err := d.s.Store.Pool.QueryRow(t.Context(), "SELECT count(*) FROM own_view WHERE choices::text LIKE '%' || $1 || '%'", reason.StatementID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if kept() != 1 {
		t.Fatal("not kept")
	}
	call(t, d.h, ben, "DELETE", "/api/v1/users/me", "", 202, nil)
	if kept() != 0 {
		t.Error("it stays after the account")
	}
}

func TestOwnViewOfAPrivateDebate(t *testing.T) {
	hs := handles("ana", "eve")
	ana, eve := hs[0], hs[1]
	h := devServer(t)
	var g idOnly
	call(t, h, ana, "POST", "/api/v1/groups", `{"name":"Conseil"}`, 201, &g)
	secret := newDiscussion(t, ana, map[string]any{"group_id": g.ID, "visibility": "PRIVATE"})
	path := "/api/v1/debates/" + secret.debate + "/own-view"
	call(t, secret.h, ana, "GET", path, "", 200, nil)
	refused(t, secret.h, refusedCase{eve, "GET", path, "", 404, "not_found"}, refusedCase{eve, "PUT", path, `{"claims":[],"objections":[],"pairs":[]}`, 404, "not_found"})
}
