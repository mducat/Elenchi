package httpapi

import (
	"net/http"
	"slices"
	"testing"

	"elenchi/internal/config"
)

type conceptView struct {
	ID, Name  string
	Removable bool
	Meanings  []struct {
		Statement    string `json:"statement_id"`
		Text, Model  string
		Removable    bool
		Reasons      []idOnly
		Objections   []idOnly
		Implications []struct {
			ID       string
			Claim    idOnly
			Reviewed bool
		}
	}
	Uses []conceptUse
}

type conceptUse struct {
	Claim             struct{ ID, Text string }
	Meaning           string `json:"meaning_id"`
	Follows, Settable bool
}

type conceptClash struct {
	Kind, ID    string
	From, To    idOnly
	FromMeaning string `json:"from_meaning"`
	ToMeaning   string `json:"to_meaning"`
}

type conceptsView struct {
	Concepts  []conceptView
	Clashes   []conceptClash
	Likely    []conceptClash `json:"likely_clashes"`
	Suggested []struct{ Name, Definition string }
	CanStart  bool `json:"can_start_arguing"`
}

func readConcepts(t *testing.T, h http.Handler, who, debate string) (v conceptsView) {
	t.Helper()
	call(t, h, who, "GET", "/api/v1/debates/"+debate+"/concepts", "", 200, &v)
	return v
}

const freedomQuestion = "Une démocratie a-t-elle le droit de sacrifier la liberté des vivants ?"

func newFrenchDebate(t *testing.T, h http.Handler, who string, extra map[string]any) string {
	t.Helper()
	b := map[string]any{"title": "Liberté et avenir", "question": freedomQuestion, "kind": "DELIBERATION", "language": "fr"}
	for k, v := range extra {
		b[k] = v
	}
	var d idOnly
	call(t, h, who, "POST", "/api/v1/debates", js(b), 201, &d)
	return d.ID
}

type madeConcept struct {
	ID        string
	Statement string `json:"statement_id"`
}

func TestConcepts(t *testing.T) {
	hs := handles("ana", "ben", "cleo")
	ana, ben, cleo := hs[0], hs[1], hs[2]
	_, h := platformServer(t, func(c *config.Config) { c.AdminHandles, c.ReviewPolicy = nil, "reviewers" })
	d := newFrenchDebate(t, h, ana, nil)
	base := "/api/v1/debates/" + d
	path := base + "/concepts"

	v := readConcepts(t, h, "", d)
	if len(v.Suggested) != 4 || v.Suggested[0].Name != "démocratie" || v.Suggested[0].Definition == "" || v.CanStart {
		t.Fatalf("suggested: %+v", v)
	}
	var c madeConcept
	call(t, h, ben, "POST", path, js(map[string]string{"name": " Liberté ", "meaning": "Être libre, c'est ne subir aucune contrainte"}), 201, &c)
	refused(t, h, refusedCase{"", "POST", path, `{"name":"droit"}`, 401, "unauthenticated"},
		refusedCase{ana, "POST", path, `{"name":"liberté"}`, 409, "already_concept"},
		refusedCase{ana, "POST", path, `{"name":"12"}`, 400, "invalid_name"})
	if v = readConcepts(t, h, ben, d); len(v.Concepts) != 1 || v.Concepts[0].Name != "Liberté" || len(v.Suggested) != 3 || !v.Concepts[0].Removable {
		t.Fatalf("named: %+v", v)
	}
	meanings := path + "/" + c.ID + "/meanings"
	var other struct {
		Statement string `json:"statement_id"`
	}
	call(t, h, cleo, "POST", meanings, js(map[string]string{"text": "Être libre, c'est se donner ses propres lois"}), 201, &other)
	refused(t, h, refusedCase{ana, "POST", meanings, js(map[string]string{"statement_id": other.Statement}), 409, "already_meaning"},
		refusedCase{ben, "DELETE", path + "/" + c.ID, "", 403, "not_author"},
		refusedCase{ben, "DELETE", meanings + "/" + other.Statement, "", 403, "not_author"})

	// What follows from each meaning, and an objection to one.
	type link struct {
		Statement string `json:"statement_id"`
		Inference string `json:"inference_id"`
		Conflict  string `json:"conflict_id"`
	}
	var tax, law, no link
	call(t, h, ben, "POST", meanings+"/"+c.Statement+"/claims", js(map[string]string{"as": "IMPLICATION", "text": "Toute taxe réduit la liberté"}), 201, &tax)
	call(t, h, cleo, "POST", meanings+"/"+other.Statement+"/claims", js(map[string]string{"as": "IMPLICATION", "text": "Une loi votée ne retire aucune liberté"}), 201, &law)
	call(t, h, cleo, "POST", meanings+"/"+c.Statement+"/claims", js(map[string]string{"as": "AGAINST", "text": "Un enfant seul au monde ne serait pas libre"}), 201, &no)
	refused(t, h, refusedCase{ana, "POST", meanings + "/" + c.Statement + "/claims", js(map[string]string{"as": "IMPLICATION", "statement_id": tax.Statement}), 409, "already_linked"},
		refusedCase{ana, "POST", meanings + "/" + c.Statement + "/claims", js(map[string]string{"as": "IMPLICATION", "statement_id": c.Statement}), 422, "same_claim"},
		refusedCase{ana, "POST", meanings + "/" + tax.Statement + "/claims", js(map[string]string{"as": "FOR", "text": "Une raison"}), 404, "not_found"})
	if tax.Inference == "" || no.Conflict == "" {
		t.Fatalf("links: %+v %+v", tax, no)
	}

	// Two claims that take the word differently and oppose each other talk past each other.
	var k idOnly
	call(t, h, ana, "POST", "/api/v1/conflicts", js(map[string]string{"debate_id": d, "kind": "REBUT", "source_statement_id": law.Statement,
		"target_statement_id": tax.Statement, "rationale": "Une taxe est une loi votée"}), 201, &k)
	var plain idOnly
	call(t, h, ana, "POST", base+"/statements", `{"text":"Les libertés passent avant le climat","kind":"NORM","language":"fr"}`, 201, &plain)
	v = readConcepts(t, h, ben, d)
	l := v.Concepts[0]
	if len(l.Meanings) != 2 || len(l.Meanings[0].Implications) != 1 || l.Meanings[0].Implications[0].Reviewed || len(l.Meanings[0].Objections) != 1 ||
		!l.Meanings[0].Removable || l.Meanings[1].Removable || l.Removable {
		t.Errorf("meanings: %+v", l)
	}
	if len(v.Clashes) != 1 || v.Clashes[0].ID != k.ID || v.Clashes[0].Kind != "OBJECTION" || v.Clashes[0].FromMeaning != other.Statement || v.Clashes[0].ToMeaning != c.Statement {
		t.Errorf("clashes: %+v", v.Clashes)
	}
	use := func(who, claim string) (meaning string, follows, settable bool) {
		t.Helper()
		for _, x := range readConcepts(t, h, who, d).Concepts[0].Uses {
			if x.Claim.ID == claim {
				return x.Meaning, x.Follows, x.Settable
			}
		}
		t.Fatalf("%s does not use the word", claim)
		return
	}
	if m, follows, _ := use(ben, tax.Statement); m != c.Statement || !follows {
		t.Errorf("follows: %s %v", m, follows)
	}
	if m, _, ok := use(ben, plain.ID); m != "" || !ok {
		t.Errorf("not said: %s %v", m, ok)
	}

	// Anybody says the sense first, then its author can change it, not somebody else.
	uses := path + "/" + c.ID + "/uses/" + plain.ID
	call(t, h, ben, "PUT", uses, js(map[string]string{"meaning_id": c.Statement}), 204, nil)
	refused(t, h, refusedCase{cleo, "PUT", uses, `{}`, 403, "not_author"},
		refusedCase{ana, "PUT", uses, js(map[string]string{"meaning_id": tax.Statement}), 404, "not_found"})
	if m, follows, ok := use(cleo, plain.ID); m != c.Statement || follows || ok {
		t.Errorf("said: %s %v %v", m, follows, ok)
	}
	call(t, h, ana, "PUT", uses, js(map[string]string{"meaning_id": other.Statement}), 204, nil)

	// A rewording stays a meaning, and it is a definition for whoever reads the debate.
	var again idOnly
	call(t, h, ben, "POST", "/api/v1/statements/"+c.Statement+"/revisions", `{"text":"Être libre, c'est n'être contraint par personne","reason":"Plus clair"}`, 201, &again)
	if v = readConcepts(t, h, ana, d); v.Concepts[0].Meanings[0].Statement != again.ID || len(v.Concepts[0].Meanings[0].Implications) != 1 {
		t.Errorf("reworded: %+v", v.Concepts[0].Meanings)
	}
	var syn struct{ Definitions []struct{ Claim string } }
	call(t, h, ana, "GET", base+"/synthesis", "", 200, &syn)
	if len(syn.Definitions) != 2 {
		t.Errorf("synthesis: %+v", syn)
	}

	call(t, h, cleo, "DELETE", meanings+"/"+other.Statement, "", 204, nil)
	if m, _, _ := use(ana, plain.ID); m != "" {
		t.Errorf("the sense went with its meaning: %s", m)
	}
	call(t, h, ana, "DELETE", path+"/"+c.ID, "", 204, nil)
	if v = readConcepts(t, h, ana, d); len(v.Concepts) != 0 || len(v.Suggested) != 4 {
		t.Errorf("removed: %+v", v)
	}
	call(t, h, ana, "GET", "/api/v1/statements/"+again.ID, "", 200, nil)
}

// Two people who each defined a word answer each other with it, and nobody said in which sense.
func TestLikelyClashes(t *testing.T) {
	hs := handles("ana", "ben", "cleo")
	ana, ben, cleo := hs[0], hs[1], hs[2]
	_, h := platformServer(t, func(c *config.Config) { c.AdminHandles, c.ReviewPolicy = nil, "reviewers" })
	d := newFrenchDebate(t, h, ana, nil)
	base := "/api/v1/debates/" + d
	path := base + "/concepts"
	var c madeConcept
	call(t, h, ben, "POST", path, js(map[string]string{"name": "Liberté", "meaning": "La liberté, c'est ne subir aucune contrainte"}), 201, &c)
	define := func(who, text string) string {
		t.Helper()
		var m struct {
			Statement string `json:"statement_id"`
		}
		call(t, h, who, "POST", path+"/"+c.ID+"/meanings", js(map[string]string{"text": text}), 201, &m)
		return m.Statement
	}
	laws := define(cleo, "La liberté, c'est se donner ses propres lois")
	say := func(who, text string) string {
		t.Helper()
		var s idOnly
		call(t, h, who, "POST", base+"/statements", js(map[string]string{"text": text, "kind": "NORM", "language": "fr"}), 201, &s)
		return s.ID
	}
	object := func(who, from, to string) string {
		t.Helper()
		var k idOnly
		call(t, h, who, "POST", "/api/v1/conflicts", js(map[string]string{"debate_id": d, "kind": "REBUT", "source_statement_id": from,
			"target_statement_id": to, "rationale": "Elles ne vont pas ensemble"}), 201, &k)
		return k.ID
	}
	tax := say(ben, "Toute taxe réduit la liberté")
	vote := say(cleo, "Une taxe votée ne retire aucune liberté")
	talk := object(cleo, vote, tax)
	object(cleo, say(cleo, "Une taxe paie les écoles"), tax)            // it does not use the word
	object(ana, say(ana, "La liberté de chacun coûte aux autres"), tax) // she never defined it
	object(ben, say(ben, "La liberté passe avant tout"), tax)           // one sense
	v := readConcepts(t, h, ana, d)
	if len(v.Clashes) != 0 || len(v.Likely) != 1 || v.Likely[0].ID != talk || v.Likely[0].FromMeaning != laws || v.Likely[0].ToMeaning != c.Statement {
		t.Fatalf("likely: %+v %+v", v.Clashes, v.Likely)
	}
	// What somebody says wins over what is supposed.
	uses := path + "/" + c.ID + "/uses/"
	call(t, h, ben, "PUT", uses+tax, js(map[string]string{"meaning_id": laws}), 204, nil)
	if v = readConcepts(t, h, ana, d); len(v.Likely) != 1 || v.Likely[0].ID == talk { // now ben's own two claims differ
		t.Errorf("said: %+v", v.Likely)
	}
	call(t, h, ben, "PUT", uses+tax, "{}", 204, nil)
	// With two meanings of his own, nobody can tell which one he uses.
	define(ben, "La liberté, c'est choisir sa vie")
	if v = readConcepts(t, h, ana, d); len(v.Likely) != 0 {
		t.Errorf("two meanings: %+v", v.Likely)
	}
}

func TestConceptsInEnglish(t *testing.T) {
	ana := handles("ana")[0]
	_, h := platformServer(t, func(c *config.Config) { c.AdminHandles = nil })
	d, claim, argument := newArgument(t, h, ana)
	path := "/api/v1/debates/" + d + "/concepts"
	var c madeConcept
	call(t, h, ana, "POST", path, `{"name":"measure","meaning":"The measure is the tax of 2019"}`, 201, &c)
	var other struct {
		Statement string `json:"statement_id"`
	}
	call(t, h, ana, "POST", path+"/"+c.ID+"/meanings", `{"text":"The measure is the whole plan"}`, 201, &other)
	v := readConcepts(t, h, ana, d)
	if len(v.Suggested) != 0 || len(v.Concepts[0].Uses) != 2 {
		t.Fatalf("uses: %+v", v)
	}
	// An argument that slides from one sense to another.
	for _, u := range v.Concepts[0].Uses {
		m := c.Statement
		if u.Claim.ID == claim {
			m = other.Statement
		}
		call(t, h, ana, "PUT", path+"/"+c.ID+"/uses/"+u.Claim.ID, js(map[string]string{"meaning_id": m}), 204, nil)
	}
	if v = readConcepts(t, h, ana, d); len(v.Clashes) != 1 || v.Clashes[0].Kind != "ARGUMENT" || v.Clashes[0].ID != argument {
		t.Errorf("clashes: %+v", v.Clashes)
	}
}

func TestDefineFirst(t *testing.T) {
	hs := handles("ana", "ben")
	ana, ben := hs[0], hs[1]
	_, h := platformServer(t, func(c *config.Config) { c.AdminHandles = nil })
	d := newFrenchDebate(t, h, ana, map[string]any{"defining": true, "answers": []string{"Une démocratie peut sacrifier la liberté des vivants"}})
	base := "/api/v1/debates/" + d
	claims := func(texts ...string) (ids []string) {
		for _, x := range texts {
			var st idOnly
			call(t, h, ben, "POST", base+"/statements", js(map[string]string{"text": x, "kind": "FACT", "language": "fr"}), 201, &st)
			ids = append(ids, st.ID)
		}
		return ids
	}
	ids := claims("Le climat change", "Il faut agir")
	argue := js(map[string]any{"scheme": "consequences", "premise_ids": ids[:1], "conclusion_id": ids[1]})
	object := js(map[string]any{"debate_id": d, "kind": "REBUT", "source_statement_id": ids[0], "target_statement_id": ids[1], "rationale": "Une raison assez longue"})
	refused(t, h, refusedCase{ben, "POST", base + "/inferences", argue, 409, "define_first"},
		refusedCase{ben, "POST", "/api/v1/conflicts", object, 409, "define_first"},
		refusedCase{ben, "POST", base + "/contributions", `{"text":"Il faut agir vite","language":"fr"}`, 409, "define_first"},
		refusedCase{ben, "POST", base + "/arguing", "", 409, "nothing_defined"})
	if v := readConcepts(t, h, ben, d); v.CanStart {
		t.Error("nothing is defined yet")
	}
	if v := readConcepts(t, h, ana, d); !v.CanStart {
		t.Error("who opened it can go on")
	}

	// What bears on a meaning can be argued, however far from it.
	var c madeConcept
	call(t, h, ben, "POST", base+"/concepts", js(map[string]string{"name": "liberté", "meaning": "Être libre, c'est ne pas être contraint"}), 201, &c)
	var against struct {
		Statement string `json:"statement_id"`
	}
	call(t, h, ana, "POST", base+"/concepts/"+c.ID+"/meanings/"+c.Statement+"/claims", js(map[string]string{"as": "AGAINST", "text": "La pauvreté aussi prive de liberté"}), 201, &against)
	call(t, h, ben, "POST", "/api/v1/conflicts", js(map[string]any{"debate_id": d, "kind": "REBUT", "source_statement_id": ids[0],
		"target_statement_id": against.Statement, "rationale": "Une raison assez longue"}), 201, nil)
	// ids[0] now bears on it, and so may lead to the rest: only what stands apart waits.
	apart := claims("Les lois sont lentes", "Le vote est utile")
	refused(t, h, refusedCase{ben, "POST", base + "/inferences", js(map[string]any{"scheme": "sign", "premise_ids": apart[:1], "conclusion_id": apart[1]}), 409, "define_first"})

	if v := readConcepts(t, h, ben, d); !v.CanStart || readConcepts(t, h, "", d).CanStart {
		t.Error("anybody signed in can go on")
	}
	var after struct{ Settings struct{ Defining bool } }
	call(t, h, ben, "POST", base+"/arguing", "", 200, &after)
	if after.Settings.Defining {
		t.Error("still defining")
	}
	call(t, h, ben, "POST", base+"/inferences", js(map[string]any{"scheme": "sign", "premise_ids": apart[:1], "conclusion_id": apart[1]}), 201, nil)
	call(t, h, ana, "PUT", base+"/settings", debateRules(map[string]any{"defining": true}), 200, nil)
	refused(t, h, refusedCase{ben, "POST", base + "/contributions", `{"text":"Il faut agir vite","language":"fr"}`, 409, "define_first"})
}

func TestModelsDefine(t *testing.T) {
	hs := handles("ana", "ben")
	ana, ben := hs[0], hs[1]
	_, h := platformServer(t, func(c *config.Config) { c.AdminHandles = nil })
	_, key := newKey(t, h, ana, "Model X")
	type concepts struct {
		Defining bool
		Concepts []struct {
			ID, Name string
			Meanings []string
		}
		Gaps []gapView
	}
	kinds := func(v concepts) (out []string) {
		for _, g := range v.Gaps {
			out = append(out, g.Kind)
		}
		slices.Sort(out)
		return slices.Compact(out)
	}

	// Among people: somebody adds what a model proposes.
	d := newFrenchDebate(t, h, ana, nil)
	at := "/api/v1/llm/debates/" + d
	propose := func(at string, b map[string]string, want int) (v struct{ ID, Status, Code string }) {
		t.Helper()
		v.Code = asModel(t, h, key, "POST", at+"/proposals", js(b), want, &v)
		return v
	}
	liberty := map[string]string{"kind": "MEANING", "concept": "liberté", "text": "Être libre, c'est ne pas être contraint"}
	propose(at, map[string]string{"kind": "MEANING", "text": "Sans nom de concept"}, 400)
	propose(at, map[string]string{"kind": "ANSWER", "concept": "liberté", "text": "Un nom de trop"}, 400)
	p := propose(at, liberty, 201)
	if again := propose(at, liberty, 409); again.Code != "already_proposed" {
		t.Errorf("twice: %+v", again)
	}
	second := propose(at, map[string]string{"kind": "MEANING", "concept": "Liberté", "text": "Être libre, c'est se donner ses lois"}, 201)
	var waiting []struct{ ID, Kind, Concept string }
	call(t, h, ben, "GET", "/api/v1/debates/"+d+"/llm-proposals", "", 200, &waiting)
	if len(waiting) != 2 || waiting[0].Kind != "MEANING" || waiting[0].Concept != "liberté" {
		t.Fatalf("waiting: %+v", waiting)
	}
	for _, id := range []string{p.ID, second.ID} { // the second joins the concept that the first added
		call(t, h, ben, "POST", "/api/v1/debates/"+d+"/llm-proposals/"+id+"/review", `{"accept":true}`, 200, nil)
	}
	v := readConcepts(t, h, ben, d)
	if len(v.Concepts) != 1 || len(v.Concepts[0].Meanings) != 2 || v.Concepts[0].Meanings[0].Model != "Model X" {
		t.Fatalf("added: %+v", v)
	}
	var seen concepts
	asModel(t, h, key, "GET", at, "", 200, &seen)
	if len(seen.Concepts) != 1 || len(seen.Concepts[0].Meanings) != 2 || seen.Defining || !slices.Contains(kinds(seen), "IMPLICATION") {
		t.Errorf("read: %+v", seen)
	}
	meaning := v.Concepts[0].Meanings[0].Statement
	p = propose(at, map[string]string{"kind": "IMPLICATION", "target": meaning, "text": "Toute loi réduit la liberté"}, 201)
	call(t, h, ben, "POST", "/api/v1/debates/"+d+"/llm-proposals/"+p.ID+"/review", `{"accept":true}`, 200, nil)
	if v = readConcepts(t, h, ben, d); len(v.Concepts[0].Meanings[0].Implications) != 1 {
		t.Errorf("implied: %+v", v.Concepts[0].Meanings[0])
	}

	// In a debate of models that starts with its concepts, nothing else is a gap.
	d = newFrenchDebate(t, h, ana, map[string]any{"defining": true, "participants": "MODELS", "answers": []string{"Oui, elle en a le droit"}})
	at = "/api/v1/llm/debates/" + d
	seen = concepts{}
	asModel(t, h, key, "GET", at, "", 200, &seen)
	if !seen.Defining || !slices.Equal(kinds(seen), []string{"MEANING"}) {
		t.Errorf("first step: %+v", seen)
	}
	if p = propose(at, liberty, 201); p.Status != "ADDED" {
		t.Errorf("published: %+v", p)
	}
	v = readConcepts(t, h, ana, d)
	propose(at, map[string]string{"kind": "IMPLICATION", "target": v.Concepts[0].Meanings[0].Statement, "text": "Toute loi réduit la liberté"}, 201)
	propose(at, map[string]string{"kind": "OBJECTION", "target": v.Concepts[0].Meanings[0].Statement, "text": "La pauvreté prive aussi de liberté"}, 201)
	if v = readConcepts(t, h, ana, d); !v.CanStart || !v.Concepts[0].Meanings[0].Implications[0].Reviewed || readConcepts(t, h, ben, d).CanStart {
		t.Errorf("defined: %+v", v)
	}
	refused(t, h, refusedCase{ben, "POST", "/api/v1/debates/" + d + "/arguing", "", 403, "models_only"})
	call(t, h, ana, "POST", "/api/v1/debates/"+d+"/arguing", "", 200, nil)
	seen = concepts{}
	asModel(t, h, key, "GET", at, "", 200, &seen)
	if seen.Defining || !slices.Contains(kinds(seen), "REASON") {
		t.Errorf("second step: %+v", kinds(seen))
	}
}
