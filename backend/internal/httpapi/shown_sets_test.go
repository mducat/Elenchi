package httpapi

import (
	"net/http"
	"strings"
	"testing"

	"elenchi/internal/config"
)

type shownView struct {
	ID, Name string
	Author   string `json:"author_handle"`
	Own      bool
	Claims   []struct {
		Text     string
		Accepted bool
		Against  []struct{ Text string }
	}
}

// shownTo tells the groups shown in a debate: "=" before a claim that the reader accepts too, and
// after "/" what they accept that opposes it.
func shownTo(t *testing.T, h http.Handler, user, debate string) string {
	t.Helper()
	var sets []shownView
	call(t, h, user, "GET", "/api/v1/debates/"+debate+"/shown-sets", "", 200, &sets)
	var out []string
	for _, x := range sets {
		var in []string
		for _, c := range x.Claims {
			s := c.Text
			if c.Accepted {
				s = "=" + s
			}
			for _, a := range c.Against {
				s += "/" + a.Text
			}
			in = append(in, s)
		}
		s := x.Name + ": " + strings.Join(in, "+")
		if x.Own {
			s = "own " + s
		}
		out = append(out, s)
	}
	return strings.Join(out, " | ")
}

func TestShownSets(t *testing.T) {
	hs := handles("ana", "ben", "eve", "boss")
	ana, ben, eve, admin := hs[0], hs[1], hs[2], hs[3]
	_, h := platformServer(t, func(c *config.Config) { c.AdminHandles = []string{admin} })
	var d idOnly
	call(t, h, ana, "POST", "/api/v1/debates", `{"title":"Comparer","question":"Un tramway ?","kind":"INQUIRY"}`, 201, &d)
	st := map[string]string{}
	for _, x := range []string{"plein", "lent", "cher", "beau"} {
		var s idOnly
		call(t, h, ana, "POST", "/api/v1/debates/"+d.ID+"/statements", js(map[string]string{"text": x, "kind": "FACT", "language": "fr"}), 201, &s)
		st[x] = s.ID
	}
	call(t, h, ana, "POST", "/api/v1/conflicts", js(map[string]string{"debate_id": d.ID, "kind": "REBUT", "source_statement_id": st["cher"],
		"target_statement_id": st["lent"], "rationale": "La ville est endettée"}), 201, nil)
	accept := func(who, method, id string) {
		t.Helper()
		call(t, h, who, method, "/api/v1/statements/"+id+"/acceptance", "", 204, nil)
	}
	for _, x := range []string{"plein", "lent", "beau"} {
		accept(ben, "PUT", st[x])
	}
	for _, x := range []string{"plein", "cher"} {
		accept(eve, "PUT", st[x])
	}
	is := func(when, who, want string) {
		t.Helper()
		if got := shownTo(t, h, who, d.ID); got != want {
			t.Errorf("%s: %q, want %q", when, got, want)
		}
	}
	report := func(id string) string {
		return js(map[string]string{"target_type": "claim_set", "target_id": id, "reason": "HARASSMENT"})
	}

	// Private until its author shows it, which nobody else can do.
	var set idOnly
	call(t, h, ben, "POST", "/api/v1/users/me/claim-sets", js(map[string]any{"debate_id": d.ID, "name": "Bus", "claims": []string{st["plein"], st["lent"]}}), 201, &set)
	path := "/api/v1/users/me/claim-sets/" + set.ID
	is("named only", eve, "")
	is("named only", ben, "")
	refused(t, h, refusedCase{eve, "PUT", path, `{"shown":true}`, 404, "not_found"},
		refusedCase{"", "PUT", path, `{"shown":true}`, 401, "unauthenticated"},
		refusedCase{eve, "POST", "/api/v1/reports", report(set.ID), 404, "not_found"})
	call(t, h, ben, "PUT", path, `{"shown":true}`, 204, nil)
	is("against what the reader accepts", eve, "Bus: =plein+lent/cher")
	is("as others see it", ben, "own Bus: =plein+=lent")
	is("signed out", "", "Bus: plein+lent")
	if p := positionOf(t, h, eve, d.ID); p.Others != 1 {
		t.Errorf("others: %d", p.Others)
	}
	if p := positionOf(t, h, ben, d.ID); p.Others != 0 || p.Groups[0].Named == nil || !p.Groups[0].Named.Shown {
		t.Errorf("its author: %+v", p)
	}

	// The closest first.
	accept(ana, "PUT", st["cher"])
	var other idOnly
	call(t, h, ana, "POST", "/api/v1/users/me/claim-sets", js(map[string]any{"debate_id": d.ID, "name": "Dette", "claims": []string{st["cher"]}}), 201, &other)
	call(t, h, ana, "PUT", "/api/v1/users/me/claim-sets/"+other.ID, `{"shown":true}`, 204, nil)
	accept(eve, "DELETE", st["cher"])
	is("the closest first", eve, "Bus: =plein+lent | Dette: cher")
	call(t, h, ana, "DELETE", "/api/v1/users/me/claim-sets/"+other.ID, "", 204, nil)

	// Only what its author accepts now, in these words.
	accept(ben, "DELETE", st["lent"])
	is("not accepted any more", eve, "Bus: =plein")
	accept(ben, "PUT", st["lent"])
	var v2 idOnly
	call(t, h, ana, "POST", "/api/v1/statements/"+st["lent"]+"/revisions", `{"text":"très lent","reason":"plus précis"}`, 201, &v2)
	is("reworded since", eve, "Bus: =plein")
	accept(ben, "PUT", v2.ID)
	is("accepted again", eve, "Bus: =plein+très lent")

	// Moderation can hide it from everybody, and put it back.
	moderate := func(action string) {
		t.Helper()
		var r idOnly
		call(t, h, eve, "POST", "/api/v1/reports", report(set.ID), 201, &r)
		call(t, h, admin, "POST", "/api/v1/moderation/reports/"+r.ID+"/actions", js(map[string]string{"action": action, "reason": "insulte"}), 201, nil)
	}
	moderate("HIDE")
	is("hidden", eve, "")
	moderate("RESTORE")
	is("restored", eve, "Bus: =plein+très lent")

	// Private again, its name is not told to moderators either.
	var r idOnly
	call(t, h, eve, "POST", "/api/v1/reports", report(set.ID), 201, &r)
	call(t, h, ben, "PUT", path, `{"shown":false,"name":"Secret"}`, 204, nil)
	is("private again", eve, "")
	var queue []struct {
		ID   string
		Text string `json:"target_text"`
	}
	call(t, h, admin, "GET", "/api/v1/moderation/reports", "", 200, &queue)
	found := false
	for _, x := range queue {
		if x.ID == r.ID {
			if found = true; x.Text != "—" {
				t.Errorf("the queue tells %q", x.Text)
			}
		}
	}
	if !found {
		t.Error("the report is not in the queue")
	}
	call(t, h, admin, "POST", "/api/v1/moderation/reports/"+r.ID+"/actions", `{"action":"DISMISS","reason":"plus visible"}`, 201, nil)

	call(t, h, ben, "PUT", path, `{"shown":true}`, 204, nil)
	is("shown again", eve, "Secret: =plein+très lent")
	call(t, h, ben, "DELETE", "/api/v1/users/me", "", 202, nil)
	is("account deleted", eve, "")
}

// In a private debate, a group is shown to its members, as long as its author is one.
func TestShownSetsOfPrivateDebate(t *testing.T) {
	hs := handles("ana", "ben", "eve")
	ana, ben, eve := hs[0], hs[1], hs[2]
	h := devServer(t)
	var g struct {
		ID         string
		InviteCode string `json:"invite_code"`
	}
	var me idOnly
	call(t, h, ana, "POST", "/api/v1/groups", `{"name":"Conseil"}`, 201, &g)
	call(t, h, ben, "GET", "/api/v1/users/me", "", 200, &me)
	call(t, h, ben, "POST", "/api/v1/groups/join", js(map[string]string{"code": g.InviteCode}), 200, nil)
	debate := newDiscussion(t, ana, map[string]any{"group_id": g.ID, "visibility": "PRIVATE"}).debate
	var s, set idOnly
	call(t, h, ana, "POST", "/api/v1/debates/"+debate+"/statements", `{"text":"Le loyer est cher","kind":"FACT","language":"fr"}`, 201, &s)
	call(t, h, ben, "PUT", "/api/v1/statements/"+s.ID+"/acceptance", "", 204, nil)
	call(t, h, ben, "POST", "/api/v1/users/me/claim-sets", js(map[string]any{"debate_id": debate, "name": "Loyer", "claims": []string{s.ID}}), 201, &set)
	call(t, h, ben, "PUT", "/api/v1/users/me/claim-sets/"+set.ID, `{"shown":true}`, 204, nil)
	if got := shownTo(t, h, ana, debate); got != "Loyer: Le loyer est cher" {
		t.Errorf("a member reads %q", got)
	}
	refused(t, h, refusedCase{eve, "GET", "/api/v1/debates/" + debate + "/shown-sets", "", 404, "not_found"},
		refusedCase{eve, "POST", "/api/v1/reports", js(map[string]string{"target_type": "claim_set", "target_id": set.ID, "reason": "SPAM"}), 404, "not_found"})
	call(t, h, ana, "DELETE", "/api/v1/groups/"+g.ID+"/members/"+me.ID, "", 204, nil)
	if got := shownTo(t, h, ana, debate); got != "" {
		t.Errorf("its author left: %q", got)
	}
}
