package httpapi

import (
	"net/http"
	"testing"

	"github.com/google/uuid"
)

type sideView struct {
	Stance string
	Answer *struct{ ID, Text string }
}

func (v *sideView) says() string {
	if v == nil {
		return ""
	}
	if v.Answer == nil {
		return v.Stance
	}
	return v.Stance + " " + v.Answer.Text
}

type mySideView struct {
	Side     *sideView
	Reworded string
	Gone     bool
}

// sidesOnPosts gives, by its text, the side on each post, then the one it was written under.
func sidesOnPosts(t *testing.T, h http.Handler, who, debate string) map[string][2]string {
	t.Helper()
	var f struct {
		Items []struct {
			Contribution struct {
				ID, Text string
				Side     *sideView `json:"author_side"`
				Then     *sideView `json:"author_side_then"`
			}
		}
	}
	call(t, h, who, "GET", debate+"/feed", "", 200, &f)
	out := map[string][2]string{}
	for _, i := range f.Items {
		c := i.Contribution
		out[c.Text] = [2]string{c.Side.says(), c.Then.says()}
	}
	return out
}

func TestShownSide(t *testing.T) {
	hs := handles("ana", "ben", "cleo")
	ana, ben, cleo := hs[0], hs[1], hs[2]
	h := devServer(t)
	var d idOnly
	call(t, h, ana, "POST", "/api/v1/debates", js(map[string]any{"title": "Centre", "question": "Que faire du centre ?", "kind": "DELIBERATION", "language": "fr",
		"answers": []string{"Il faut un péage", "Il faut des bus gratuits"}}), 201, &d)
	debate := "/api/v1/debates/" + d.ID
	path := debate + "/side"
	var as answersView
	call(t, h, ana, "GET", debate+"/answers", "", 200, &as)
	toll, free := as.Answers[0].StatementID, as.Answers[1].StatementID
	choice := func(stance, answer string) string {
		b := map[string]string{"stance": stance}
		if answer != "" {
			b["statement_id"] = answer
		}
		return js(b)
	}
	write := func(who, text string) {
		t.Helper()
		call(t, h, who, "POST", debate+"/contributions", js(map[string]string{"text": text, "language": "fr"}), 202, nil)
	}
	expect := func(when string, want map[string][2]string) {
		t.Helper()
		got := sidesOnPosts(t, h, "", debate) // a visitor
		for text, sides := range want {
			if got[text] != sides {
				t.Errorf("%s, %q: %q, want %q", when, text, got[text], sides)
			}
		}
	}
	mine := func(who string) (v mySideView) {
		t.Helper()
		call(t, h, who, "GET", path, "", 200, &v)
		return v
	}

	refused(t, h, refusedCase{"", "GET", path, "", 401, "unauthenticated"},
		refusedCase{"", "PUT", path, choice("FOR", toll), 401, "unauthenticated"},
		refusedCase{"", "DELETE", path, "", 401, "unauthenticated"},
		refusedCase{ben, "PUT", path, choice("FOR", ""), 400, "side_answer"},
		refusedCase{ben, "PUT", path, choice("UNDECIDED", toll), 400, "side_answer"},
		refusedCase{ben, "PUT", path, choice("FOR", uuid.NewString()), 422, "not_an_answer"})

	write(ben, "Avant")
	write(cleo, "Une autre")
	expect("nobody chose", map[string][2]string{"Avant": {}, "Une autre": {}})
	// What they answer for themselves shows nothing.
	call(t, h, ben, "PUT", debate+"/own-view", js(map[string]any{"lean": free, "claims": []any{}, "objections": []any{}, "pairs": []any{}}), 200, nil)
	if v := mine(ben); v.Side != nil {
		t.Errorf("read from a private answer: %+v", v)
	}

	call(t, h, ben, "PUT", path, choice("FOR", toll), 200, nil)
	call(t, h, ben, "PUT", path, choice("FOR", toll), 200, nil) // again: nothing new
	write(ben, "Pendant")
	expect("one side", map[string][2]string{"Avant": {"FOR Il faut un péage", ""}, "Pendant": {"FOR Il faut un péage", ""}, "Une autre": {}})
	if v := mine(cleo); v.Side != nil || v.Gone {
		t.Errorf("the side of somebody else: %+v", v)
	}

	call(t, h, ben, "PUT", path, choice("UNDECIDED", ""), 200, nil)
	write(ben, "Après")
	expect("they changed", map[string][2]string{"Avant": {"UNDECIDED", ""}, "Pendant": {"UNDECIDED", "FOR Il faut un péage"}, "Après": {"UNDECIDED", ""}})

	// The words that they chose stay, and they are told that the answer has others.
	call(t, h, ben, "PUT", path, choice("AGAINST", free), 200, nil)
	var v2 idOnly
	call(t, h, ana, "POST", "/api/v1/statements/"+free+"/revisions", js(map[string]string{"text": "Il faut des bus gratuits le soir", "reason": "Plus précis"}), 201, &v2)
	if v := mine(ben); v.Side.says() != "AGAINST Il faut des bus gratuits" || v.Reworded != "Il faut des bus gratuits le soir" {
		t.Errorf("reworded: %+v", v)
	}

	var export struct {
		ShownSides []struct{ Stance, Answer string } `json:"shown_sides"`
	}
	call(t, h, ben, "GET", "/api/v1/users/me/export", "", 200, &export)
	if len(export.ShownSides) != 3 || export.ShownSides[2].Answer != "Il faut des bus gratuits" {
		t.Errorf("export: %+v", export.ShownSides)
	}

	// Nobody is given an answer that left the debate.
	call(t, h, ana, "DELETE", debate+"/answers/"+v2.ID, "", 204, nil)
	if v := mine(ben); v.Side != nil || !v.Gone {
		t.Errorf("the answer is gone: %+v", v)
	}
	expect("the answer is gone", map[string][2]string{"Pendant": {"", "FOR Il faut un péage"}})

	// Taken back, even in a concluded debate, it is nowhere.
	call(t, h, cleo, "PUT", path, choice("FOR", toll), 200, nil)
	var reason linkView
	call(t, h, ana, "POST", debate+"/answers/"+toll+"/claims", js(map[string]string{"side": "FOR", "text": "Un péage réduit les bouchons"}), 201, &reason)
	call(t, h, cleo, "POST", "/api/v1/inferences/"+reason.InferenceID+"/review", `{"decision":"VALIDATE"}`, 200, nil)
	call(t, h, ana, "POST", debate+"/conclusions", js(map[string]string{"snapshot_hash": synthesisOf(t, h, ana, d.ID, "").Hash}), 201, nil)
	refused(t, h, refusedCase{ben, "PUT", path, choice("FOR", toll), 409, "debate_concluded"})
	call(t, h, ben, "DELETE", path, "", 204, nil)
	expect("taken back", map[string][2]string{"Pendant": {}, "Après": {}, "Une autre": {"FOR Il faut un péage", ""}})

	// So is that of a deleted account.
	call(t, h, cleo, "DELETE", "/api/v1/users/me", "", 202, nil)
	for text, sides := range sidesOnPosts(t, h, "", debate) {
		if sides != [2]string{} {
			t.Errorf("after the account is deleted, %q: %q", text, sides)
		}
	}
}

// In a private debate, only its group reads it.
func TestShownSideInAGroup(t *testing.T) {
	hs := handles("owner", "outsider")
	owner, outsider := hs[0], hs[1]
	h := devServer(t)
	var g groupView
	call(t, h, owner, "POST", "/api/v1/groups", `{"name":"Class 4B","description":"Civics"}`, 201, &g)
	var d idOnly
	call(t, h, owner, "POST", "/api/v1/debates", js(map[string]string{"title": "Homework", "question": "Should homework be optional?", "kind": "DELIBERATION", "group_id": g.ID, "visibility": "PRIVATE"}), 201, &d)
	path := "/api/v1/debates/" + d.ID + "/side"
	call(t, h, owner, "PUT", path, `{"stance":"UNDECIDED"}`, 200, nil)
	refused(t, h, refusedCase{outsider, "GET", path, "", 404, "not_found"}, refusedCase{outsider, "PUT", path, `{"stance":"UNDECIDED"}`, 404, "not_found"})
}
