package httpapi

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"elenchi/internal/config"
	"elenchi/internal/db"
)

type elsewhereView struct {
	Claim      string `json:"claim_id"`
	Statement  string `json:"statement_id"`
	Text       string
	Debate     struct{ ID, Question, Concluded_at string }
	Standing   string
	Reasons    int
	Objections int
	Removable  bool
}

func linksOf(t *testing.T, h http.Handler, user, debate string) (v []elsewhereView) {
	t.Helper()
	call(t, h, user, "GET", "/api/v1/debates/"+debate+"/links", "", 200, &v)
	return v
}

// A claim that two debates have leads from one to the other, with what is made of it there.
func TestLinksBetweenDebates(t *testing.T) {
	hs := handles("ana", "ben", "admin")
	ana, ben, admin := hs[0], hs[1], hs[2]
	h := devServerWith(t, func(c *config.Config) { c.AdminHandles = []string{admin} })
	d, claim, argument := newArgument(t, h, ana)
	e, claimE, _ := newArgument(t, h, ben)
	if l := linksOf(t, h, "", d); len(l) != 0 {
		t.Fatalf("nothing is shared yet: %+v", l)
	}

	// Linked by hand: each debate shows the claim of the other one, in its own words.
	link := "/api/v1/statements/" + claimE + "/links/" + claim
	refused(t, h, refusedCase{"", "PUT", link, "", 401, "unauthenticated"},
		refusedCase{ben, "PUT", "/api/v1/statements/" + claimE + "/links/" + claimE, "", 422, "same_debate"},
		refusedCase{ben, "PUT", "/api/v1/statements/" + claimE + "/links/" + statementsOf(t, h, e)[1], "", 422, "same_debate"},
		refusedCase{ben, "PUT", "/api/v1/statements/" + claimE + "/links/" + uuid.NewString(), "", 404, "not_found"})
	before := synthesisOf(t, h, "", e, "").Hash
	call(t, h, ben, "PUT", link, "", 204, nil)
	call(t, h, ben, "PUT", "/api/v1/statements/"+claim+"/links/"+claimE, "", 204, nil) // the same, said from the other side
	if synthesisOf(t, h, "", e, "").Hash != before {
		t.Error("a link should change nothing in a debate")
	}
	there, here := linksOf(t, h, ben, e), linksOf(t, h, ana, d)
	if len(there) != 1 || there[0].Claim != claimE || there[0].Statement != claim || there[0].Debate.ID != d || !there[0].Removable ||
		there[0].Standing != "UNARGUED" && there[0].Standing != "ACCEPTED" || there[0].Reasons != 1 {
		t.Fatalf("from e: %+v", there)
	}
	if len(here) != 1 || here[0].Claim != claim || here[0].Statement != claimE || here[0].Debate.ID != e || here[0].Removable {
		t.Fatalf("from d: %+v", here)
	}

	// Once the other debate is concluded, what counts is what it was concluded on.
	call(t, h, ben, "POST", "/api/v1/inferences/"+argument+"/review", `{"decision":"VALIDATE"}`, 200, nil)
	call(t, h, ana, "POST", "/api/v1/debates/"+d+"/conclusions", js(map[string]string{"snapshot_hash": synthesisOf(t, h, ana, d, "").Hash}), 201, nil)
	if l := linksOf(t, h, "", e); l[0].Standing != "ACCEPTED" || l[0].Debate.Concluded_at == "" || l[0].Removable {
		t.Errorf("concluded: %+v", l)
	}

	// The claim itself, used in a third debate, leads to both. Reworded there, it is still the same
	// claim, which the concluded debate knows by its former words.
	f, _, _ := newArgument(t, h, ana)
	call(t, h, ana, "POST", "/api/v1/debates/"+f+"/inferences", js(map[string]any{"scheme": "causal_reasoning", "premise_ids": []string{claim}, "conclusion_id": statementsOf(t, h, f)[0]}), 201, nil)
	call(t, h, ana, "POST", "/api/v1/statements/"+claim+"/revisions", `{"text":"In the words of the third debate","reason":"clearer"}`, 201, nil)
	l := linksOf(t, h, "", f)
	if len(l) != 2 || l[0].Debate.ID != d || l[0].Standing != "ACCEPTED" || l[1].Debate.ID != e {
		t.Fatalf("from the third debate: %+v", l)
	}

	// Who made the link undoes it, or a reviewer; not anybody.
	refused(t, h, refusedCase{ana, "DELETE", link, "", 403, "not_author"})
	call(t, h, admin, "DELETE", link, "", 204, nil)
	call(t, h, ben, "DELETE", link, "", 204, nil) // already done
	if l := linksOf(t, h, "", e); len(l) != 0 {
		t.Errorf("no longer linked: %+v", l)
	}
}

// Nobody learns from a link that a private debate exists.
func TestLinksToPrivateDebates(t *testing.T) {
	hs := handles("owner", "outsider")
	owner, outsider := hs[0], hs[1]
	h := devServer(t)
	var g groupView
	call(t, h, owner, "POST", "/api/v1/groups", `{"name":"Class 4B","description":"Civics"}`, 201, &g)
	var private, hidden idOnly
	call(t, h, owner, "POST", "/api/v1/debates", js(map[string]string{"title": "Among us", "question": "Should the class visit the harbour?", "kind": "DELIBERATION", "group_id": g.ID, "visibility": "PRIVATE"}), 201, &private)
	call(t, h, owner, "POST", "/api/v1/debates/"+private.ID+"/statements", `{"text":"The harbour is far","kind":"FACT","language":"en"}`, 201, &hidden)
	d, claim, _ := newArgument(t, h, outsider)
	refused(t, h, refusedCase{outsider, "PUT", "/api/v1/statements/" + claim + "/links/" + hidden.ID, "", 404, "not_found"},
		refusedCase{outsider, "GET", "/api/v1/debates/" + private.ID + "/links", "", 404, "not_found"})
	call(t, h, owner, "PUT", "/api/v1/statements/"+claim+"/links/"+hidden.ID, "", 204, nil)
	if a, b := linksOf(t, h, owner, d), linksOf(t, h, outsider, d); len(a) != 1 || len(b) != 0 {
		t.Errorf("the owner sees %+v, the outsider %+v", a, b)
	}
	near := func(who string) (l []struct{ ID string }) {
		call(t, h, who, "POST", "/api/v1/analysis/debates", `{"question":"Should the class visit the harbour?","language":"en"}`, 200, &l)
		return l
	}
	has := func(l []struct{ ID string }) bool {
		return slices.ContainsFunc(l, func(x struct{ ID string }) bool { return x.ID == private.ID })
	}
	if !has(near(owner)) || has(near(outsider)) || has(near("")) {
		t.Error("only members should be told of a close question asked in private")
	}
}

func TestCloseQuestions(t *testing.T) {
	asked := []db.ListAskedQuestionsRow{
		{Title: "cars", Question: "Faut-il interdire les voitures en ville ?", Language: "fr", Score: .4},
		{Title: "tram", Question: "Quel transport choisir ?", Language: "fr", Answers: []string{"Il faut construire un tramway"}},
		{Title: "phones", Question: "Faut-il interdire les téléphones à l’école ?", Language: "fr", Score: .5},
		{Title: "letters", Question: "Faut-il un tramvay ?", Language: "fr", Score: .7},
		{Title: "english", Question: "Should we ban cars?", Language: "en"},
	}
	for question, want := range map[string]string{
		"Faut-il interdire les voitures en ville ?": "cars letters",
		"Faut-il autoriser les voitures en ville ?": "cars letters",
		"Faut-il construire un tramway ?":           "tram letters",
		"Pourquoi le ciel est-il bleu ?":            "letters",
	} {
		got, err := closeQuestions(question, "fr", asked)
		if err != nil {
			t.Fatal(err)
		}
		var titles []string
		for _, d := range got {
			titles = append(titles, d.Title)
		}
		if strings.Join(titles, " ") != want {
			t.Errorf("%s: %v, not %s", question, titles, want)
		}
	}
}

func BenchmarkCloseQuestions(b *testing.B) {
	asked := make([]db.ListAskedQuestionsRow, maxAsked)
	for i := range asked {
		asked[i] = db.ListAskedQuestionsRow{Question: "Faut-il interdire les voitures en ville ?", Language: "fr", Answers: []string{"Il faut fermer le centre aux voitures", "Il faut un péage"}}
	}
	for b.Loop() {
		if _, err := closeQuestions("Faut-il fermer le centre ?", "fr", asked); err != nil {
			b.Fatal(err)
		}
	}
}
