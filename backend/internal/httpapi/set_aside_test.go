package httpapi

import (
	"net/http"
	"slices"
	"testing"

	"github.com/google/uuid"

	"elenchi/internal/config"
)

type asideView struct {
	ID, Title, State, Reason string
	Author                   string `json:"author_handle"`
	Moderator                string `json:"moderator_handle"`
}

type debateList struct {
	Items []struct {
		ID         string
		ArchivedAt string `json:"archived_at"`
	}
}

func (l debateList) has(id string) bool {
	return slices.ContainsFunc(l.Items, func(d struct {
		ID         string
		ArchivedAt string `json:"archived_at"`
	}) bool {
		return d.ID == id
	})
}

func asideFor(t *testing.T, h http.Handler, who string) (out map[string]asideView) {
	t.Helper()
	var l []asideView
	call(t, h, who, "GET", "/api/v1/moderation/debates", "", 200, &l)
	out = map[string]asideView{}
	for _, v := range l {
		out[v.ID] = v
	}
	return out
}

func TestSetDebatesAside(t *testing.T) {
	hs := handles("ana", "ben", "admin")
	ana, ben, admin := hs[0], hs[1], hs[2]
	h := devServerWith(t, func(c *config.Config) { c.AdminHandles = []string{admin} })
	d, claim, argument := newArgument(t, h, ana)
	e, claimE, _ := newArgument(t, h, ben)
	call(t, h, ben, "PUT", "/api/v1/statements/"+claimE+"/links/"+claim, "", 204, nil)
	call(t, h, ben, "PUT", "/api/v1/inferences/"+argument+"/acceptance", "", 204, nil)
	debate, act := "/api/v1/debates/"+d, "/api/v1/debates/"+d+"/moderation"
	listed := func() bool {
		t.Helper()
		var l debateList
		call(t, h, "", "GET", "/api/v1/debates?limit=200", "", 200, &l)
		return l.has(d)
	}
	accepted := func() bool {
		t.Helper()
		var l []struct{ Debate idOnly }
		call(t, h, ben, "GET", "/api/v1/users/me/acceptances", "", 200, &l)
		return slices.ContainsFunc(l, func(x struct{ Debate idOnly }) bool { return x.Debate.ID == d })
	}

	refused(t, h, refusedCase{"", "POST", act, `{"action":"DELETE"}`, 401, "unauthenticated"},
		refusedCase{ana, "POST", act, `{"action":"DELETE"}`, 403, "moderators_only"}, // even whoever opened it: others wrote there
		refusedCase{ana, "GET", "/api/v1/moderation/debates", "", 403, "moderators_only"},
		refusedCase{admin, "POST", act, `{"action":"ARCHIVE"}`, 422, "moderation_reason"},
		refusedCase{admin, "POST", act, `{"action":"UNARCHIVE","reason":"Why not"}`, 409, "not_set_aside"},
		refusedCase{admin, "POST", act, `{"action":"UNDELETE","reason":"Why not"}`, 409, "not_set_aside"},
		refusedCase{admin, "POST", "/api/v1/debates/" + uuid.NewString() + "/moderation", `{"action":"DELETE","reason":"Why not"}`, 404, "not_found"})

	// Archived: in no list, and still there for whoever has its address.
	var action struct {
		ID         string
		DebateName string `json:"debate_title"`
	}
	call(t, h, admin, "POST", act, `{"action":"ARCHIVE","reason":"It is over"}`, 201, &action)
	if listed() || action.DebateName != "Feature test" {
		t.Errorf("archived: listed %v, %+v", listed(), action)
	}
	var v struct {
		ArchivedAt string `json:"archived_at"`
		CanSet     bool   `json:"can_set"`
		CanReword  bool   `json:"can_reword"`
		CanAside   bool   `json:"can_set_aside"`
	}
	call(t, h, ana, "GET", debate, "", 200, &v)
	if v.ArchivedAt == "" || v.CanSet || v.CanReword || v.CanAside {
		t.Errorf("read by who opened it: %+v", v)
	}
	call(t, h, admin, "GET", debate, "", 200, &v)
	if !v.CanAside {
		t.Error("an administrator can bring it back")
	}
	if len(linksOf(t, h, ben, e)) != 1 || !accepted() {
		t.Error("other debates still lead to an archived one")
	}
	refused(t, h, refusedCase{ben, "POST", debate + "/contributions", `{"text":"One more thing","language":"en"}`, 409, "debate_archived"},
		refusedCase{admin, "POST", act, `{"action":"ARCHIVE","reason":"Again"}`, 409, "already_set_aside"})
	if l := asideFor(t, h, admin); l[d].State != "ARCHIVED" || l[d].Reason != "It is over" || l[d].Author != ana || l[d].Moderator != admin {
		t.Errorf("for moderation: %+v", l[d])
	}
	call(t, h, admin, "POST", act, `{"action":"UNARCHIVE","reason":"Not over yet"}`, 201, nil)
	if !listed() {
		t.Error("it is back in the lists")
	}

	// Deleted: nobody reads anything of it, administrators included, and what is elsewhere stays.
	call(t, h, admin, "POST", act, `{"action":"DELETE","reason":"Only a test"}`, 201, &action)
	for _, who := range []string{"", ana, admin} {
		for _, path := range []string{debate, debate + "/graph", debate + "/synthesis", debate + "/export", "/api/v1/statements/" + claim, "/api/v1/inferences/" + argument + "/critical-questions"} {
			if code, _ := status(t, h, who, "GET", path, ""); code != 404 {
				t.Errorf("GET %s as %q: %d", path, who, code)
			}
		}
	}
	if listed() || accepted() || len(linksOf(t, h, ben, e)) != 0 {
		t.Error("a deleted debate still shows somewhere")
	}
	call(t, h, "", "GET", "/api/v1/statements/"+claimE, "", 200, nil)
	refused(t, h, refusedCase{ana, "POST", act, `{"action":"UNDELETE"}`, 404, "not_found"})
	if l := asideFor(t, h, admin); l[d].State != "DELETED" {
		t.Errorf("for moderation: %+v", l[d])
	}

	// Whoever opened it knows why and of which debate, and can appeal. Another moderator can say that it was a mistake.
	var told struct {
		Items []struct {
			Type      string
			SubjectID string `json:"subject_id"`
		}
	}
	call(t, h, ana, "GET", "/api/v1/notifications", "", 200, &told)
	if len(told.Items) != 3 || told.Items[0].Type != "MODERATION" {
		t.Errorf("told: %+v", told)
	}
	var seen struct {
		Reason, Action string
		DebateName     string `json:"debate_title"`
	}
	call(t, h, ana, "GET", "/api/v1/moderation/actions/"+action.ID, "", 200, &seen)
	if seen.Action != "DELETE" || seen.Reason != "Only a test" || seen.DebateName != "Feature test" {
		t.Errorf("the action: %+v", seen)
	}
	call(t, h, ana, "POST", "/api/v1/moderation/actions/"+action.ID+"/appeal", `{"text":"It was a real debate"}`, 200, nil)
	call(t, h, admin, "POST", "/api/v1/admin/roles", js(map[string]string{"handle": ben, "role": "MODERATOR"}), 200, nil)
	call(t, h, ben, "POST", "/api/v1/moderation/actions/"+action.ID+"/decision", `{"decision":"REVERSE","reason":"Indeed"}`, 200, nil)
	call(t, h, "", "GET", debate, "", 200, nil)
	if !listed() || !accepted() || len(linksOf(t, h, ben, e)) != 1 {
		t.Error("restored: all of it comes back")
	}

	// One's own needs no reason.
	call(t, h, ben, "POST", "/api/v1/debates/"+e+"/moderation", `{"action":"DELETE"}`, 201, nil)
	call(t, h, ben, "POST", "/api/v1/debates/"+e+"/moderation", `{"action":"UNDELETE"}`, 201, nil)
}

func TestSetAsideWithAgents(t *testing.T) {
	hs := handles("ana", "admin")
	ana, admin := hs[0], hs[1]
	h := devServerWith(t, func(c *config.Config) { c.AdminHandles = []string{admin} })
	var d, child idOnly
	call(t, h, ana, "POST", "/api/v1/debates", `{"title":"Agents","question":"Do we need a toll?","kind":"DELIBERATION","language":"en","participants":"MODELS"}`, 201, &d)
	debate := "/api/v1/debates/" + d.ID
	var made struct{ Exchange idOnly }
	call(t, h, ana, "POST", debate+"/exchanges", `{"model":"Model X","max_turns":6}`, 201, &made)
	refused(t, h, refusedCase{admin, "POST", debate + "/moderation", `{"action":"DELETE","reason":"Over"}`, 409, "agents_at_work"})
	call(t, h, ana, "POST", debate+"/exchanges/"+made.Exchange.ID+"/stop", "", 204, nil)

	// Its sub-questions go with it and come back with it, except one that was archived before.
	call(t, h, ana, "POST", debate+"/subquestions", js(map[string]any{"question": "Who would pay it?"}), 201, &child)
	sub := "/api/v1/debates/" + child.ID
	at := func(path string) int {
		code, _ := status(t, h, "", "GET", path, "")
		return code
	}
	call(t, h, admin, "POST", debate+"/moderation", `{"action":"DELETE","reason":"Over"}`, 201, nil)
	if l := asideFor(t, h, admin); at(sub) != 404 || l[child.ID].ID != "" || l[d.ID].State != "DELETED" {
		t.Errorf("the sub-question goes with its debate: %d %+v", at(sub), l[child.ID])
	}
	refused(t, h, refusedCase{admin, "POST", sub + "/moderation", `{"action":"UNDELETE","reason":"Alone"}`, 409, "restore_parent_first"})
	call(t, h, admin, "POST", debate+"/moderation", `{"action":"UNDELETE","reason":"Back"}`, 201, nil)
	if at(sub) != 200 || at(debate) != 200 {
		t.Error("both come back")
	}
	call(t, h, admin, "POST", sub+"/moderation", `{"action":"ARCHIVE","reason":"Over"}`, 201, nil)
	call(t, h, admin, "POST", debate+"/moderation", `{"action":"ARCHIVE","reason":"Over"}`, 201, nil)
	call(t, h, admin, "POST", debate+"/moderation", `{"action":"UNARCHIVE","reason":"Back"}`, 201, nil)
	if l := asideFor(t, h, admin); l[child.ID].State != "ARCHIVED" || l[d.ID].ID != "" {
		t.Errorf("archived on its own: %+v", l)
	}
	// Alone, it leaves the page of its debate.
	call(t, h, admin, "POST", sub+"/moderation", `{"action":"DELETE","reason":"Off topic"}`, 201, nil)
	var v struct{ Opened []idOnly }
	call(t, h, ana, "GET", debate+"/subquestions", "", 200, &v)
	if len(v.Opened) != 0 {
		t.Errorf("a deleted sub-question is still in its debate: %+v", v)
	}
}

func TestSetAsideInAGroup(t *testing.T) {
	hs := handles("owner", "member", "mod", "admin")
	owner, member, mod, admin := hs[0], hs[1], hs[2], hs[3]
	h := devServerWith(t, func(c *config.Config) { c.AdminHandles = []string{admin} })
	call(t, h, mod, "GET", "/api/v1/users/me", "", 200, nil)
	call(t, h, admin, "POST", "/api/v1/admin/roles", js(map[string]string{"handle": mod, "role": "MODERATOR"}), 200, nil)
	var g groupView
	call(t, h, owner, "POST", "/api/v1/groups", `{"name":"Class"}`, 201, &g)
	call(t, h, member, "POST", "/api/v1/groups/join", js(map[string]string{"code": g.InviteCode}), 200, nil)
	var d idOnly
	call(t, h, member, "POST", "/api/v1/debates", js(map[string]string{"title": "Ours", "question": "Is it ours?", "kind": "INQUIRY", "group_id": g.ID, "visibility": "PRIVATE"}), 201, &d)
	act := "/api/v1/debates/" + d.ID + "/moderation"
	refused(t, h, refusedCase{mod, "POST", act, `{"action":"DELETE","reason":"Over"}`, 404, "not_found"}, // a moderator does not read it
		refusedCase{member, "POST", act, `{"action":"DELETE"}`, 403, "moderators_only"})
	call(t, h, owner, "POST", act, `{"action":"DELETE","reason":"Over"}`, 201, nil)
	for _, who := range []string{owner, member, admin} {
		refused(t, h, refusedCase{who, "GET", "/api/v1/debates/" + d.ID, "", 404, "not_found"})
	}
	if asideFor(t, h, mod)[d.ID].ID != "" || asideFor(t, h, owner)[d.ID].State != "DELETED" || asideFor(t, h, admin)[d.ID].State != "DELETED" {
		t.Error("whoever moderates it sees it, nobody else")
	}
	call(t, h, owner, "POST", act, `{"action":"UNDELETE","reason":"Back"}`, 201, nil)
	var v debateView
	call(t, h, member, "GET", "/api/v1/debates/"+d.ID, "", 200, &v)
	if v.Visibility != "PRIVATE" || v.GroupName != "Class" {
		t.Errorf("restored where it was: %+v", v)
	}
	refused(t, h, refusedCase{mod, "GET", "/api/v1/debates/" + d.ID, "", 404, "not_found"})
}
