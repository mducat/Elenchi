package httpapi

import (
	"context"
	"net/http"
	"slices"
	"testing"

	"github.com/google/uuid"

	"elenchi/internal/config"
	"elenchi/internal/vocabulary"
)

type repeatView struct {
	ID     string
	Claim  string `json:"claim_id"`
	Of     string `json:"of_id"`
	Status string
}

// alike is a debate in French whose claims are compared.
type alike struct {
	t    *testing.T
	h    http.Handler
	id   string
	base string
}

func newAlike(t *testing.T, h http.Handler, author string) alike {
	t.Helper()
	var d idOnly
	call(t, h, author, "POST", "/api/v1/debates", `{"title":"Centre-ville","question":"Faut-il fermer le centre-ville aux voitures ?","kind":"INQUIRY","language":"fr"}`, 201, &d)
	return alike{t, h, d.ID, "/api/v1/debates/" + d.ID}
}

func (a alike) claim(author, text string) string {
	a.t.Helper()
	var c idOnly
	call(a.t, a.h, author, "POST", a.base+"/statements", js(map[string]string{"text": text, "kind": "FACT", "language": "fr"}), 201, &c)
	return c.ID
}

func (a alike) argue(author, from, to string) string {
	a.t.Helper()
	var i idOnly
	call(a.t, a.h, author, "POST", a.base+"/inferences", js(map[string]any{"scheme": "causal_reasoning", "premise_ids": []string{from}, "conclusion_id": to}), 201, &i)
	return i.ID
}

func same(x, y string, yes bool) string {
	return js(map[string]any{"statement_id": x, "other_id": y, "same": yes})
}

func (a alike) say(user, x, y string, yes bool) (r repeatView) {
	a.t.Helper()
	call(a.t, a.h, user, "POST", a.base+"/repeats", same(x, y, yes), 200, &r)
	return r
}

// likely lists the pairs that the rules find, as "claim=of".
func (a alike) likely(user string) (pairs []string) {
	a.t.Helper()
	var v []struct{ Claim, Of idOnly }
	call(a.t, a.h, user, "GET", a.base+"/repeats", "", 200, &v)
	for _, r := range v {
		pairs = append(pairs, r.Claim.ID+"="+r.Of.ID)
	}
	return pairs
}

// edge gives the status of a relation in the graph, and whether it is to be checked again.
func (a alike) edge(id string) (status string, outdated bool) {
	a.t.Helper()
	for _, e := range readGraph(a.t, a.h, "", a.id).Edges {
		if e.ID == "r:"+id {
			return e.Status, len(e.Reviews) > 0 && e.Reviews[0].Outdated
		}
	}
	return "", false
}

func (a alike) want(when, id, status string) {
	a.t.Helper()
	if got, _ := a.edge(id); got != status {
		a.t.Errorf("%s: %q, want %q", when, got, status)
	}
}

func notified(t *testing.T, h http.Handler, user, kind string) (n int) {
	t.Helper()
	var l notifList
	call(t, h, user, "GET", "/api/v1/notifications", "", 200, &l)
	for _, i := range l.Items {
		if i.Type == kind {
			n++
		}
	}
	return n
}

// Somebody says that two claims are the same, somebody else confirms it, and it can be undone.
func TestSayingTwoClaimsAreTheSame(t *testing.T) {
	hs := handles("ana", "ben", "cleo", "dan")
	ana, ben, cleo, dan := hs[0], hs[1], hs[2], hs[3]
	h := devServer(t)
	a := newAlike(t, h, ana)
	old := a.claim(ana, "Les rues seront plus calmes sans voitures")
	again := a.claim(ben, "On entendra moins de bruit si les autos disparaissent")
	goal := a.claim(ana, "Il faut fermer le centre-ville aux voitures")
	argument := a.argue(ana, old, goal)
	a.argue(ben, again, goal)
	other, _, _ := newArgument(t, h, ana)
	elsewhere := statementsOf(t, h, other)[0]

	path := a.base + "/repeats"
	refused(t, h, refusedCase{"", "POST", path, same(old, again, true), 401, "unauthenticated"},
		refusedCase{cleo, "POST", path, same(old, old, true), 409, "already_same"},
		refusedCase{cleo, "POST", path, same(old, elsewhere, true), 404, "not_found"},
		refusedCase{cleo, "POST", path, same(old, uuid.NewString(), true), 404, "not_found"},
		refusedCase{cleo, "POST", path, same(goal, again, true), 422, "argued"})

	// The rules do not see it, so that somebody else than cleo has to agree.
	before := synthesisOf(t, h, "", a.id, "").Hash
	r := a.say(cleo, old, again, true)
	if r.Status != "PROPOSED" || r.Claim != again || r.Of != old {
		t.Fatalf("the oldest should stand for the other, once confirmed: %+v", r)
	}
	a.want("proposed", r.ID, "PROPOSED")
	if n := awaiting(t, h, ben, a.id); n != 2 { // and the argument of ana
		t.Errorf("%d await ben", n)
	}
	if synthesisOf(t, h, "", a.id, "").Hash != before {
		t.Error("a proposal should change nothing")
	}
	review := path + "/" + r.ID + "/review"
	refused(t, h, refusedCase{ana, "POST", path, same(again, old, true), 409, "already_proposed"},
		refusedCase{cleo, "POST", review, `{"same":true}`, 403, "self_review"},
		refusedCase{ana, "DELETE", path + "/" + r.ID, "", 403, "not_author"},
		refusedCase{ana, "POST", path + "/" + uuid.NewString() + "/review", `{"same":true}`, 404, "not_found"},
		refusedCase{ana, "POST", "/api/v1/debates/" + other + "/repeats/" + r.ID + "/review", `{"same":true}`, 404, "not_found"})
	call(t, h, dan, "POST", review, `{"same":true}`, 204, nil)
	a.want("confirmed", r.ID, "VALIDATED")
	if synthesisOf(t, h, "", a.id, "").Hash == before {
		t.Error("once confirmed, the debate should count them as one")
	}
	if notified(t, h, ben, "CLAIM_REPEATS") != 1 || notified(t, h, cleo, "PROPOSAL_VALIDATED") != 1 || notified(t, h, ana, "CLAIM_REPEATS") != 0 {
		t.Error("the author of the claim replaced and who proposed it should know")
	}
	refused(t, h, refusedCase{ana, "POST", review, `{"same":false}`, 409, "already_reviewed"},
		refusedCase{ana, "POST", path, same(again, old, true), 409, "already_same"},
		refusedCase{cleo, "POST", path, same(goal, old, false), 422, "argued"})

	// In other words, it still counts but can be decided again.
	call(t, h, ben, "POST", "/api/v1/statements/"+again+"/revisions", `{"text":"On entendra moins de bruit la nuit","reason":"plus précis"}`, 201, nil)
	if st, outdated := a.edge(r.ID); st != "VALIDATED" || !outdated {
		t.Errorf("reworded: %s %v", st, outdated)
	}
	call(t, h, ana, "POST", review, `{"same":true}`, 204, nil)
	if _, outdated := a.edge(r.ID); outdated {
		t.Error("it was checked again")
	}

	// Ben, whose claim was replaced, takes it apart. The debate is what it was, but for the words.
	call(t, h, ben, "DELETE", path+"/"+r.ID, "", 204, nil)
	a.want("separated", r.ID, "")
	call(t, h, ben, "DELETE", path+"/"+r.ID, "", 204, nil) // it is done already

	// Refused, it can be proposed again by somebody else only.
	r = a.say(cleo, old, again, true)
	call(t, h, ana, "POST", path+"/"+r.ID+"/review", `{"same":false}`, 204, nil)
	a.want("refused", r.ID, "")
	if notified(t, h, cleo, "PROPOSAL_REJECTED") != 1 {
		t.Error("cleo should know that it was refused")
	}
	refused(t, h, refusedCase{cleo, "POST", path, same(old, again, true), 409, "found_different"})
	r = a.say(dan, old, again, true)
	if r.Status != "PROPOSED" {
		t.Errorf("proposed again: %+v", r)
	}
	call(t, h, dan, "DELETE", path+"/"+r.ID, "", 204, nil)
	a.want("taken back", r.ID, "")

	// The author of the claim replaced needs nobody, unless somebody else rests on it.
	held := a.claim(ben, "La nuit, le quartier dormira mieux")
	a.argue(ana, held, goal)
	if r := a.say(ben, old, held, true); r.Status != "PROPOSED" {
		t.Errorf("a claim that ana uses: %+v", r)
	}
	if r = a.say(ben, old, again, true); r.Status != "VALIDATED" {
		t.Errorf("said by its author: %+v", r)
	}

	call(t, h, ben, "POST", "/api/v1/inferences/"+argument+"/review", `{"decision":"VALIDATE"}`, 200, nil)
	call(t, h, ana, "POST", a.base+"/conclusions", js(map[string]string{"snapshot_hash": synthesisOf(t, h, ana, a.id, "").Hash}), 201, nil)
	refused(t, h, refusedCase{ben, "DELETE", path + "/" + r.ID, "", 409, "debate_concluded"})
}

// The rules find the claims that say the same: a reviewer who agrees is enough.
func TestLikelyRepeats(t *testing.T) {
	hs := handles("ana", "ben", "admin")
	ana, ben, admin := hs[0], hs[1], hs[2]
	s, h := platformServer(t, func(c *config.Config) { c.ReviewPolicy, c.AdminHandles = "reviewers", []string{admin} })
	if err := vocabulary.Sync(context.Background(), s.Store); err != nil {
		t.Fatal(err)
	}
	a := newAlike(t, h, ana)
	toll := a.claim(ana, "Le péage urbain réduit la circulation")
	twin := a.claim(ana, "Un péage urbain fait baisser le trafic")
	third := a.claim(ana, "Un péage urbain diminue le trafic")
	ban := a.claim(ana, "Les voitures sont interdites dans le centre-ville")
	closed := a.claim(ana, "Le centre-ville est fermé aux automobiles")
	a.claim(ana, "Le centre-ville n'est pas fermé aux automobiles")
	reason := a.claim(ana, "La circulation a diminué")
	a.argue(ana, reason, a.claim(ana, "Le trafic a baissé"))
	refused(t, h, refusedCase{"", "GET", a.base + "/repeats", "", 401, "unauthenticated"})
	if got, want := a.likely(ben), []string{twin + "=" + toll, third + "=" + toll, closed + "=" + ban}; !slices.Equal(got, want) {
		t.Fatalf("likely: %v, want %v", got, want)
	}

	// An answer to the question stands for the claims that repeat it.
	call(t, h, ana, "POST", a.base+"/answers", js(map[string]string{"statement_id": closed}), 201, nil)
	if got := a.likely(ben); len(got) != 3 || got[2] != ban+"="+closed {
		t.Errorf("with an answer: %v", got)
	}

	// Ben cannot review: what he says awaits somebody else, whatever the rules read.
	r := a.say(ben, toll, twin, true)
	if r.Status != "PROPOSED" {
		t.Errorf("said by ben: %+v", r)
	}
	refused(t, h, refusedCase{ben, "POST", a.base + "/repeats", same(toll, third, false), 403, "review_not_allowed"})
	if got := a.likely(ben); slices.Contains(got, twin+"="+toll) {
		t.Errorf("proposed already: %v", got)
	}
	if r := a.say(admin, ban, closed, true); r.Status != "VALIDATED" {
		t.Errorf("a reviewer agrees with the rules: %+v", r)
	}
	if r := a.say(admin, toll, third, false); r.Status != "REJECTED" {
		t.Errorf("a reviewer disagrees with the rules: %+v", r)
	}
	call(t, h, admin, "POST", a.base+"/repeats/"+r.ID+"/review", `{"same":true}`, 204, nil)
	if got := a.likely(ben); len(got) != 0 {
		t.Errorf("all was decided: %v", got)
	}
	call(t, h, ben, "DELETE", a.base+"/repeats/"+r.ID, "", 204, nil) // who said it can undo it, reviewer or not
}

// English claims are compared too, each with those of its language, and no other language is read.
func TestLikelyRepeatsInEnglish(t *testing.T) {
	hs := handles("ana", "ben", "admin")
	ana, ben, admin := hs[0], hs[1], hs[2]
	_, h := platformServer(t, func(c *config.Config) { c.ReviewPolicy, c.AdminHandles = "reviewers", []string{admin} })
	debate := func(language string) alike {
		var d idOnly
		call(t, h, ana, "POST", "/api/v1/debates", js(map[string]string{"title": "City centre", "question": "Should we close the city centre to cars?",
			"kind": "INQUIRY", "language": language}), 201, &d)
		return alike{t, h, d.ID, "/api/v1/debates/" + d.ID}
	}
	claim := func(a alike, text, language string) string {
		var c idOnly
		call(t, h, ana, "POST", a.base+"/statements", js(map[string]string{"text": text, "kind": "FACT", "language": language}), 201, &c)
		return c.ID
	}
	a := debate("en")
	cars := claim(a, "Cars pollute the city", "en")
	twin := claim(a, "The city is polluted by cars", "en")
	claim(a, "Cars do not pollute the city", "en")
	claim(a, "I support this proposal", "en")
	claim(a, "I agree with this idea", "en")
	claim(a, "Le péage urbain réduit la circulation", "fr")
	claim(a, "Un péage urbain fait baisser le trafic", "fr")
	if got, want := a.likely(ben), []string{twin + "=" + cars}; !slices.Equal(got, want) {
		t.Fatalf("likely: %v, want %v", got, want)
	}
	if r := a.say(admin, cars, twin, true); r.Status != "VALIDATED" {
		t.Errorf("a reviewer agrees with the rules: %+v", r)
	}

	b := debate("de")
	one, two := claim(b, "Cars pollute the city", "de"), claim(b, "The city is polluted by cars", "de")
	if got := b.likely(ben); len(got) != 0 {
		t.Errorf("in German: %v", got)
	}
	if r := b.say(admin, one, two, true); r.Status != "PROPOSED" {
		t.Errorf("said by hand in German: %+v", r)
	}
}

// Claims are joined one after the other: each pair is between those that stand for the others.
func TestRepeatsOfRepeats(t *testing.T) {
	hs := handles("ana", "ben")
	ana, ben := hs[0], hs[1]
	h := devServer(t)
	a := newAlike(t, h, ana)
	var c []string
	for _, x := range []string{"Premier point", "Deuxième point", "Troisième point", "Quatrième point"} {
		c = append(c, a.claim(ana, x+" sur la vie du quartier"))
	}
	yes := func(r repeatView) {
		t.Helper()
		call(t, h, ana, "POST", a.base+"/repeats/"+r.ID+"/review", `{"same":true}`, 204, nil)
	}
	late := a.say(ben, c[2], c[0], true)
	yes(a.say(ben, c[2], c[1], true)) // confirmed meanwhile: the second stands for the third
	yes(late)
	g := readGraph(t, h, "", a.id)
	var into []string
	for _, e := range g.Edges {
		into = append(into, e.Source+">"+e.Target)
	}
	if want := []string{c[1] + ">" + c[0], c[2] + ">" + c[1]}; !slices.Equal(into, want) {
		t.Errorf("%v, want %v", into, want)
	}
	refused(t, h, refusedCase{ben, "POST", a.base + "/repeats", same(c[2], c[0], true), 409, "already_same"})

	// Said twice in different ways: the second time, there is nothing left to confirm.
	one, two := a.say(ben, c[3], c[0], true), late
	yes(one)
	a.want("the last one", one.ID, "VALIDATED")
	call(t, h, ana, "DELETE", a.base+"/repeats/"+two.ID, "", 204, nil)
	refused(t, h, refusedCase{ben, "POST", a.base + "/repeats", same(c[3], c[0], true), 409, "already_same"})

	// A claim that was withdrawn cannot be the same as another.
	gone := a.claim(ana, "Un point retiré")
	r := a.say(ben, gone, c[0], true)
	call(t, h, ana, "PUT", "/api/v1/statements/"+gone+"/withdrawal", "", 204, nil)
	refused(t, h, refusedCase{ana, "POST", a.base + "/repeats/" + r.ID + "/review", `{"same":true}`, 409, "claim_withdrawn"},
		refusedCase{ben, "POST", a.base + "/repeats", same(gone, c[1], true), 409, "claim_withdrawn"})
}
