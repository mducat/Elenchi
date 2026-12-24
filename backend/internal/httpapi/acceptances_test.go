package httpapi

import (
	"net/http"
	"strings"
	"testing"
)

type acceptedClaim struct {
	ID          string
	CanonicalID string `json:"canonical_id"`
	Text        string
	Former      *string
	Withdrawn   bool
}

type acceptedView []struct {
	Debate    struct{ ID, Title string }
	Arguments []struct {
		ID, Scheme   string
		ReviewStatus string `json:"review_status"`
		Premises     []acceptedClaim
		Conclusion   acceptedClaim
	}
	Claims []acceptedClaim
}

func acceptedBy(t *testing.T, h http.Handler, user string) (out acceptedView) {
	t.Helper()
	call(t, h, user, "GET", "/api/v1/users/me/acceptances", "", 200, &out)
	return out
}

// Somebody accepts a claim and an argument. Only they see it, in the words they accepted.
func TestAcceptances(t *testing.T) {
	hs := handles("ana", "ben")
	ana, ben := hs[0], hs[1]
	h := devServer(t)
	debate, conclusion, inf := newArgument(t, h, ana)
	claim, argument := "/api/v1/statements/"+conclusion+"/acceptance", "/api/v1/inferences/"+inf+"/acceptance"
	refused(t, h, refusedCase{"", "PUT", claim, "", 401, "unauthenticated"},
		refusedCase{"", "GET", "/api/v1/users/me/acceptances", "", 401, "unauthenticated"})

	if got := acceptedBy(t, h, ben); len(got) != 0 {
		t.Fatalf("before anything: %+v", got)
	}
	call(t, h, ben, "PUT", claim, "", 204, nil)
	call(t, h, ben, "PUT", claim, "", 204, nil) // twice is once
	call(t, h, ben, "PUT", argument, "", 204, nil)
	got := acceptedBy(t, h, ben)
	if len(got) != 1 || got[0].Debate.ID != debate || len(got[0].Claims) != 1 || len(got[0].Arguments) != 1 {
		t.Fatalf("accepted: %+v", got)
	}
	a := got[0].Arguments[0]
	if a.ID != inf || a.ReviewStatus != "PROPOSED" || a.Conclusion.ID != conclusion || len(a.Premises) != 2 ||
		a.Premises[0].Text != "Emissions fell after the measure" || a.Premises[0].Former != nil {
		t.Errorf("argument: %+v", a)
	}
	if others := acceptedBy(t, h, ana); len(others) != 0 {
		t.Errorf("somebody else sees it: %+v", others)
	}

	// Reworded: what was accepted is said, until it is accepted again. A comma changes nothing.
	revise := func(id, text string) string {
		t.Helper()
		var next idOnly
		call(t, h, ana, "POST", "/api/v1/statements/"+id+"/revisions", js(map[string]string{"text": text, "reason": "more precise"}), 201, &next)
		return next.ID
	}
	v2 := revise(conclusion, "The measure reduced emissions.")
	if c := acceptedBy(t, h, ben)[0].Claims[0]; c.ID != v2 || c.Former != nil {
		t.Errorf("after a full stop: %+v", c)
	}
	v3 := revise(v2, "The measure halved emissions")
	got = acceptedBy(t, h, ben)
	for _, c := range []acceptedClaim{got[0].Claims[0], got[0].Arguments[0].Conclusion} {
		if c.ID != v3 || c.CanonicalID != conclusion || c.Text != "The measure halved emissions" || c.Former == nil || *c.Former != "The measure reduced emissions" {
			t.Errorf("reworded: %+v", c)
		}
	}
	refused(t, h, refusedCase{ben, "PUT", claim, "", 409, "claim_reworded"}) // the words they read are gone
	call(t, h, ben, "PUT", "/api/v1/statements/"+v3+"/acceptance", "", 204, nil)
	call(t, h, ben, "PUT", argument, "", 204, nil)
	got = acceptedBy(t, h, ben)
	if got[0].Claims[0].Former != nil || got[0].Arguments[0].Conclusion.Former != nil {
		t.Errorf("accepted again: %+v", got)
	}

	// Without one of its claims, an argument is not accepted; the other way round, claims stay.
	call(t, h, ben, "DELETE", argument, "", 204, nil)
	if got = acceptedBy(t, h, ben); len(got) != 1 || len(got[0].Arguments) != 0 || len(got[0].Claims) != 1 {
		t.Errorf("without the argument: %+v", got)
	}
	call(t, h, ben, "PUT", argument, "", 204, nil)
	call(t, h, ben, "DELETE", "/api/v1/statements/"+a.Premises[1].ID+"/acceptance", "", 204, nil)
	if got = acceptedBy(t, h, ben); len(got) != 1 || len(got[0].Arguments) != 0 || len(got[0].Claims) != 1 {
		t.Errorf("without a reason: %+v", got)
	}
	call(t, h, ben, "PUT", argument, "", 204, nil)
	call(t, h, ben, "DELETE", claim, "", 204, nil) // by any version
	if got = acceptedBy(t, h, ben); len(got) != 0 {
		t.Errorf("without the conclusion: %+v", got)
	}
}

// What leaves the debate stays among what was accepted, and says so. It cannot be accepted any more.
func TestAcceptingWhatIsOut(t *testing.T) {
	hs := handles("ana", "ben", "cleo")
	ana, ben, cleo := hs[0], hs[1], hs[2]
	h := devServer(t)
	_, conclusion, inf := newArgument(t, h, ana)
	argument := "/api/v1/inferences/" + inf
	call(t, h, ben, "PUT", argument+"/acceptance", "", 204, nil)
	call(t, h, cleo, "POST", argument+"/review", `{"decision":"REJECT","reason":"It rests on a single year"}`, 200, nil)
	if got := acceptedBy(t, h, ben); got[0].Arguments[0].ReviewStatus != "REJECTED" {
		t.Errorf("refused: %+v", got)
	}
	refused(t, h, refusedCase{ana, "PUT", argument + "/acceptance", "", 409, "argument_out"})

	call(t, h, ana, "PUT", "/api/v1/statements/"+conclusion+"/withdrawal", "", 204, nil)
	if c := acceptedBy(t, h, ben)[0].Arguments[0].Conclusion; !c.Withdrawn || c.Former != nil {
		t.Errorf("withdrawn: %+v", c)
	}
	refused(t, h, refusedCase{ben, "PUT", "/api/v1/statements/" + conclusion + "/acceptance", "", 409, "claim_withdrawn"})
}

func TestAcceptancesArePersonal(t *testing.T) {
	hs := handles("ana", "eve", "gus")
	ana, eve, gus := hs[0], hs[1], hs[2]
	open := newDiscussion(t, ana, nil)
	h := open.h
	var g struct {
		ID         string
		InviteCode string `json:"invite_code"`
	}
	call(t, h, ana, "POST", "/api/v1/groups", `{"name":"Conseil"}`, 201, &g)
	secret := newDiscussion(t, ana, map[string]any{"group_id": g.ID, "visibility": "PRIVATE"})
	var st idOnly
	call(t, h, ana, "POST", "/api/v1/debates/"+secret.debate+"/statements", `{"text":"Le loyer est trop cher","kind":"FACT","language":"fr"}`, 201, &st)
	path := "/api/v1/statements/" + st.ID + "/acceptance"
	refused(t, h, refusedCase{eve, "PUT", path, "", 404, "not_found"})

	// Who leaves the group cannot read there any more what they accepted.
	call(t, h, gus, "POST", "/api/v1/groups/join", js(map[string]string{"code": g.InviteCode}), 200, nil)
	call(t, h, gus, "PUT", path, "", 204, nil)
	if got := acceptedBy(t, h, gus); len(got) != 1 || got[0].Claims[0].Text != "Le loyer est trop cher" {
		t.Fatalf("in the group: %+v", got)
	}
	var export struct {
		Accepted acceptedView
		Events   []struct {
			AggregateID string `json:"aggregate_id"`
		}
	}
	call(t, h, gus, "GET", "/api/v1/users/me/export", "", 200, &export)
	if len(export.Accepted) != 1 {
		t.Errorf("export: %+v", export)
	}
	for _, e := range export.Events {
		if strings.EqualFold(e.AggregateID, st.ID) {
			t.Error("the acceptance was logged")
		}
	}
	var me idOnly
	call(t, h, gus, "GET", "/api/v1/users/me", "", 200, &me)
	call(t, h, gus, "DELETE", "/api/v1/groups/"+g.ID+"/members/"+me.ID, "", 204, nil)
	if got := acceptedBy(t, h, gus); len(got) != 0 {
		t.Errorf("out of the group: %+v", got)
	}

	// Deleting one's account deletes what one accepted.
	s, _ := platformServer(t, nil)
	left := func() (n int) {
		t.Helper()
		if err := s.Store.Pool.QueryRow(t.Context(), `SELECT count(*) FROM acceptance WHERE user_id = $1`, me.ID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if left() != 1 {
		t.Fatal("nothing to delete")
	}
	call(t, h, gus, "DELETE", "/api/v1/users/me", "", 202, nil)
	if left() != 0 {
		t.Error("kept after the account")
	}
}
