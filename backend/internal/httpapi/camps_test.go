package httpapi

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	api "elenchi/internal/apigen"
	"elenchi/internal/db"
	"elenchi/internal/pg"
)

// Whatever the length and the number of camps, each has a last word right before the summary.
func TestEveryCampHasALastWord(t *testing.T) {
	digs := false
	type plan struct {
		limit, camps, joinAfter int
		reopens                 bool // for one more camp, once it is over
	}
	play := func(p plan) string {
		var turns []db.LlmTurn
		sides := []side{}
		for i := range p.camps {
			sides = append(sides, side{api.RoleCamp, string(rune('A' + i))})
		}
		out, x := "", db.LlmExchange{MaxTurns: int32(p.limit), Digs: digs}
		for {
			if p.joinAfter > 0 && len(turns) == p.joinAfter {
				was := turnAfter(x, turns, sides, false)
				x.MaxTurns = int32(longer(int(x.MaxTurns), len(turns), len(sides), false))
				x.KeptTurn, x.KeptBy = pg.Int4(was.Number), pg.TextPtr(was.Camp)
				sides = append(sides, side{api.RoleCamp, "Z"})
			}
			n := turnAfter(x, turns, sides, false)
			switch {
			case n.Last && n.Number > int(x.MaxTurns), len(turns) > 200:
				t.Fatalf("%+v: turn %d of %d", p, n.Number, x.MaxTurns)
			case n.Last && p.reopens:
				p.reopens, out = false, ""
				turns = append(turns, db.LlmTurn{Role: string(n.Role)})
				x.MaxTurns = int32(longer(int(x.MaxTurns), len(turns), len(sides), true))
				sides = slices.Insert(sides, 0, side{api.RoleCamp, "Z"})
				continue
			case n.Last:
				return out
			case n.Camp == nil:
				out += "m"
			case n.Closing:
				out += *n.Camp
			default:
				out += strings.ToLower(*n.Camp)
			}
			v := db.LlmTurn{Role: string(n.Role), Written: 1}
			if n.Camp != nil {
				v.Camp = pg.Text(*n.Camp)
			}
			turns = append(turns, v)
		}
	}
	for i := range 6 { // the same when the moderator chooses what to go into
		camps := 2 + i%3
		digs = i >= 3
		all := "ABCD"[:camps]
		for limit := 2*camps + 2; limit <= mostTurns; limit++ { // each argues, then has a last word
			got := play(plan{limit, camps, 0, false})
			if before, ok := strings.CutSuffix(got, all); !ok || before != strings.ToLower(before) {
				t.Errorf("%d camps, %d turns: %s", camps, limit, got)
			} else if early := strings.HasPrefix(got, "m"+strings.ToLower(all)+"m"); early != (digs && limit >= 3*camps+3) {
				t.Errorf("%d camps, %d turns: it chooses after the first round: %s", camps, limit, got)
			}
			if camps == 4 {
				continue
			}
			round := "z" + strings.ToLower(all)
			if got, want := play(plan{limit, camps, 0, true}), round+round+"m"+round+"Z"+all; got != want {
				t.Errorf("%d camps, %d turns, one more once it is over: %s, want %s", camps, limit, got, want)
			}
			for after := 1; after <= len(got); after++ { // one joins on the way: it argues too, before its last word
				joined := play(plan{limit, camps, after, false})
				if !strings.EqualFold(joined[:after+1], (got + "m")[:after+1]) { // who was writing then
					t.Errorf("%d camps, %d turns, one more after %d: %s, instead of %s", camps, limit, after, joined, got)
				}
				if before, ok := strings.CutSuffix(joined, all+"Z"); !ok || !strings.Contains(before, "z") || before[after:] != strings.ToLower(before[after:]) {
					t.Errorf("%d camps, %d turns, one more after %d: %s", camps, limit, after, joined)
				}
			}
		}
	}
}

func TestNextTurnOfCamps(t *testing.T) {
	// Each letter is the camp whose turn is over, in lower case when it wrote nothing. M is the moderator.
	next := func(before, camps string, limit int) string {
		var turns []db.LlmTurn
		for _, r := range before {
			v := db.LlmTurn{Role: "CAMP", Camp: pg.Text(strings.ToUpper(string(r))), Written: 1}
			if v.Camp.String == "M" {
				v = db.LlmTurn{Role: "MODERATOR"}
			} else if strings.ToLower(string(r)) == string(r) {
				v.Written = 0
			}
			turns = append(turns, v)
		}
		var sides []side
		for _, c := range camps {
			sides = append(sides, side{api.RoleCamp, string(c)})
		}
		n := nextTurn(turns, sides, limit, false, false, false)
		got := "M"
		if n.Camp != nil {
			got = *n.Camp
		}
		if n.Last {
			got += " last"
		}
		return got
	}
	for _, c := range []struct {
		before, camps string
		limit         int
		want          string
	}{
		{"", "", 24, "M"},
		{"M", "ABC", 24, "A"},
		{"MAB", "ABC", 24, "C"},
		{"MABC", "ABC", 24, "A"},
		{"MABCABC", "ABC", 24, "M"}, // each has spoken twice
		{"MABCABCM", "ABC", 24, "A"},
		{"MABC", "ABCD", 24, "D"}, // one joins at the end of a round, or during one
		{"MAB", "ABCD", 24, "C"},
		{"MABCabc", "ABC", 24, "M last"},
		{"MABCaBc", "ABC", 24, "M"},
		{"MABCABCMABC", "ABC", 14, "M last"}, // three more turns and a summary would not fit
		{"MABCABCMABC", "ABC", 15, "A"},
	} {
		if got := next(c.before, c.camps, c.limit); got != c.want {
			t.Errorf("after %q of %d turns, with %s: %s, want %s", c.before, c.limit, c.camps, got, c.want)
		}
	}
	// One that was over goes on for four rounds, in which the camp that joined speaks first, and ends with a summary.
	order, in := []string{}, pgtype.Timestamptz{Valid: true}
	for _, s := range sidesOf(db.LlmExchange{Camps: true}, []db.LlmCamp{{Name: "A", JoinedAt: in}, {Name: "B", JoinedAt: in}, {Name: "C"}, {Name: "D", JoinedAt: in, Reopens: true}}) {
		order = append(order, s.camp)
	}
	if got := strings.Join(order, ""); got != "DAB" {
		t.Errorf("they speak in the order %s", got)
	}
	before, limit := "MABCABCM", longer(8, 8, 3, true)
	for len(before) < limit {
		before += next(before, "DABC", limit)[:1]
	}
	if before != "MABCABCMDABCDABCMDABCDABCM" || next(before[:limit-1], "DABC", limit) != "M last" {
		t.Errorf("goes on as %s, over %d turns", before, limit)
	}
	if n := longer(24, 12, 3, false); n != 27 { // 12 turns were left to three camps
		t.Errorf("while it runs: %d turns", n)
	}
}

type campsView struct {
	exchangeView
	Camps []struct {
		Number    int
		Name      string
		Text, Why string
		Joined    bool
		AfterTurn int `json:"after_turn"`
		Answer    *struct{ ID, Text string }
	}
	Issues []struct {
		ID, Text string
		Turn     int
		Stances  []struct {
			Camp, Reason string
			Turn         int
			Holds        bool
		}
		Claims []string
	}
	Next *struct {
		Number     int
		Role, Camp string
		Closing    bool
		Last       bool
	}
	MaxTurns int  `json:"max_turns"`
	CanJoin  bool `json:"can_join"`
}

func TestCamps(t *testing.T) {
	hs := handles("ana", "ben")
	ana, ben := hs[0], hs[1]
	h := devServer(t)
	var d idOnly
	call(t, h, ana, "POST", "/api/v1/debates", js(map[string]any{"title": "Esprit", "question": "L’esprit est-il autre chose que le cerveau ?", "kind": "DELIBERATION", "language": "fr",
		"participants": "MODELS", "answers": []string{"L’esprit est distinct du corps"}}), 201, &d)
	var made struct {
		Exchange campsView
		Secret   string
	}
	exchanges := "/api/v1/debates/" + d.ID + "/exchanges"
	call(t, h, ana, "POST", exchanges, `{"model":"Model X","max_turns":16,"camps":true}`, 201, &made)
	x, key := made.Exchange, made.Secret
	if x.Next.Role != "MODERATOR" || len(x.Camps) != 0 || x.Answer != nil || x.CanJoin {
		t.Fatalf("started: %+v", x)
	}
	join := exchanges + "/" + x.ID + "/camps"

	say := func(m map[string]any, want string) {
		t.Helper()
		code := map[string]int{"": 201, "not_your_role": 403, "not_yours": 403}[want]
		if got := asModel(t, h, key, "POST", "/api/v1/llm/debates/"+d.ID+"/proposals", js(m), code, nil); got != want {
			t.Errorf("%v: %q, want %q", m, got, want)
		}
	}
	end := func(rest map[string]any, code int, want string) {
		t.Helper()
		rest["number"] = len(x.Turns) + 1
		into := &campsView{}
		if got := asModel(t, h, key, "POST", "/api/v1/llm/exchange/turns", js(rest), code, into); got != want {
			t.Errorf("ending with %v: %q, want %q", rest, got, want)
		}
		if code == 200 {
			x = *into
		}
	}
	id := func(text string) string {
		t.Helper()
		var read struct {
			Claims []struct{ ID, Text, Model string }
		}
		asModel(t, h, key, "GET", "/api/v1/llm/debates/"+d.ID, "", 200, &read)
		for _, c := range read.Claims {
			if c.Text == text {
				return c.ID + " " + c.Model
			}
		}
		t.Fatalf("nobody says %q", text)
		return ""
	}
	claim := func(text string) string { return strings.Fields(id(text))[0] }

	say(map[string]any{"kind": "ANSWER", "text": "L’esprit est une illusion"}, "not_your_role") // it names a camp for that
	dualists := map[string]any{"name": "Dualistes", "text": "L’esprit est distinct du corps"}
	end(map[string]any{"camps": []any{dualists}}, 400, "too_few_camps")
	end(map[string]any{"camps": []any{dualists, map[string]any{"name": "dualistes ", "text": "Autre chose"}}}, 409, "camp_there")
	end(map[string]any{"camps": []any{dualists, map[string]any{"name": "Autres", "text": "L’esprit est distinct du corps"}}}, 409, "answer_taken")
	end(map[string]any{"note": "Qu’est-ce que sentir ?", "issues": []string{"Ce qu’on ressent échappe à la physique", "Une machine peut penser", "Une machine peut penser"},
		"camps": []any{dualists, map[string]any{"name": "Matérialistes (stricts)", "text": "L’esprit n’est que l’activité du cerveau"}}}, 200, "")
	if len(x.Camps) != 2 || x.Camps[1].Name != "Matérialistes stricts" || !x.Camps[1].Joined || x.Camps[1].Answer == nil || len(x.Issues) != 2 || x.Next.Camp != "Dualistes" {
		t.Fatalf("after the opening: %+v", x)
	}
	if got := id("L’esprit n’est que l’activité du cerveau"); !strings.HasSuffix(got, "(modérateur)") {
		t.Errorf("who worded the answer: %s", got)
	}
	mine, theirs := x.Camps[0].Answer.ID, x.Camps[1].Answer.ID
	say(map[string]any{"kind": "OBJECTION", "target": mine, "text": "Rien ne montre un esprit sans corps"}, "not_your_role")
	say(map[string]any{"kind": "REASON", "target": theirs, "text": "Une lésion change la personne"}, "not_your_role")
	red := "Aucune description du cerveau ne dit ce que cela fait de voir du rouge"
	senses, machines := x.Issues[0].ID, x.Issues[1].ID
	if got := asModel(t, h, key, "POST", "/api/v1/llm/debates/"+d.ID+"/proposals", js(map[string]any{"kind": "REASON", "target": mine, "text": red, "issues": []string{mine}}), 400, nil); got != "not_an_issue" {
		t.Errorf("a claim on something else than an issue: %q", got)
	}
	say(map[string]any{"kind": "REASON", "target": mine, "text": red, "issues": []string{senses}}, "")
	first := claim(red)
	end(map[string]any{"stances": []any{map[string]any{"issue": d.ID, "holds": true}}}, 400, "not_an_issue")
	end(map[string]any{"stances": []any{map[string]any{"issue": senses, "holds": true}, map[string]any{"issue": machines, "holds": false}}, "issues": []string{"Autre"}}, 200, "")
	if x.Next.Camp != "Matérialistes stricts" || len(x.Issues) != 2 || len(x.Issues[0].Stances) != 1 {
		t.Fatalf("after the first camp: %+v", x)
	}
	if got := id(red); !strings.HasSuffix(got, "Model X (Dualistes)") {
		t.Errorf("who wrote it: %s", got)
	}
	say(map[string]any{"kind": "OBJECTION", "target": claim(red), "text": "Une description n’a pas à faire vivre ce qu’elle décrit"}, "")
	end(map[string]any{"granted": []string{claim("Une description n’a pas à faire vivre ce qu’elle décrit")}}, 400, "not_theirs")
	end(map[string]any{"granted": []string{claim(red)}, "stances": []any{map[string]any{"issue": senses, "holds": false}}}, 200, "")
	end(map[string]any{"note": "On creuse."}, 200, "") // it speaks after the first round: see TestDigs
	for i, answer := range []string{mine, theirs} {
		say(map[string]any{"kind": "REASON", "target": answer, "text": fmt.Sprintf("Autre raison %d", i)}, "")
		end(map[string]any{}, 200, "")
	}

	// A camp carries its own theses on, and changes its mind.
	var read struct {
		Objections []struct {
			ID   string
			From string `json:"from_claim"`
		}
	}
	asModel(t, h, key, "GET", "/api/v1/llm/debates/"+d.ID, "", 200, &read)
	say(map[string]any{"kind": "REPLY", "target": read.Objections[0].ID, "text": "Il manque alors quelque chose à la description", "step": map[string]any{"granted": "Décrire n’est pas vivre", "thesis": red + ", même au savant qui le connaît"}}, "")
	end(map[string]any{"stances": []any{map[string]any{"issue": senses, "holds": true}, map[string]any{"issue": machines, "holds": true, "reason": "Penser n’est pas sentir"}}}, 200, "")
	if s := x.Issues[1].Stances; len(x.Issues[0].Stances) != 2 || len(s) != 2 || s[1].Turn != 7 || !s[1].Holds || s[1].Reason == "" {
		t.Errorf("stances: %+v", x.Issues)
	}
	if now := claim(red + ", même au savant qui le connaît"); !slices.Equal(x.Issues[0].Claims, []string{now}) || len(x.Issues[1].Claims) != 0 { // worded again, it still bears on it
		t.Errorf("claims on the issues: %+v, want %s", x.Issues, now)
	}
	if g := x.Turns[2].Granted; len(g) != 1 || g[0].Text != red+", même au savant qui le connaît" || g[0].Said != red {
		t.Errorf("granted, then worded again: %+v", g)
	}
	end(map[string]any{"granted": []string{claim(red + ", même au savant qui le connaît")}}, 200, "")
	if g := x.Turns[7].Granted; len(g) != 1 || g[0].Said != "" {
		t.Errorf("a thesis worded again is granted: %+v", g)
	}

	// The moderator proposes a camp that is missing; a person has it join.
	missing := map[string]any{"name": "Panpsychistes", "text": "La matière porte déjà une forme d’expérience", "why": "Personne ne le défend"}
	end(map[string]any{"camps": []any{missing, dualists}}, 409, "enough_camps")
	end(map[string]any{"asks": []any{map[string]any{"to": "Panpsychistes", "text": "Dites-en plus"}}}, 400, "not_a_side")
	end(map[string]any{"asks": []any{map[string]any{"to": "Dualistes", "text": "Répondez", "claim": x.ID}}}, 400, "not_a_claim")
	described := claim("Une description n’a pas à faire vivre ce qu’elle décrit")
	raised := map[string]any{"issue": "décrire suffit  à expliquer", "claims": []string{first, described, d.ID}} // the first version of it, and what is no claim
	end(map[string]any{"issue_claims": []any{raised}}, 400, "not_an_issue")
	end(map[string]any{"issues": []string{"Décrire suffit à expliquer"}, "issue_claims": []any{raised}, "camps": []any{missing}, "asks": []any{map[string]any{"to": "Dualistes", "text": "Répondez-y", "claim": described}, map[string]any{"to": "Matérialistes stricts", "text": "Et la douleur ?"}}}, 200, "")
	if a := x.Turns[8].Asks; len(a) != 2 || a[0].To != "Dualistes" || a[0].Claim == nil || a[0].Claim.ID != described || a[1].Text != "Et la douleur ?" || a[1].Claim != nil {
		t.Errorf("asked: %+v", a)
	}
	if len(x.Issues) != 3 || !slices.Equal(x.Issues[2].Claims, []string{claim(red + ", même au savant qui le connaît"), described}) {
		t.Errorf("what was already said on a new issue: %+v", x.Issues)
	}
	if len(x.Camps) != 3 || x.Camps[2].Joined || x.Camps[2].AfterTurn != 9 || x.Next.Camp != "Dualistes" {
		t.Fatalf("proposed: %+v", x)
	}
	refused(t, h, refusedCase{ben, "POST", join, `{"proposed":3}`, 403, "cannot_join"})
	refused(t, h, refusedCase{ana, "POST", join, `{}`, 400, "which_camp"})
	refused(t, h, refusedCase{ana, "POST", join, `{"proposed":2}`, 409, "camp_gone"})
	type entry struct {
		Exchange campsView
		Secret   string
	}
	var joined entry
	call(t, h, ana, "POST", join, `{"proposed":3}`, 200, &joined)
	if c := joined.Exchange.Camps[2]; !c.Joined || c.Answer == nil || joined.Exchange.MaxTurns != 19 || joined.Secret != "" {
		t.Fatalf("joined: %+v", joined)
	}
	for _, camp := range []string{"Matérialistes stricts", "Panpsychistes"} {
		if end(map[string]any{}, 200, ""); x.Next.Camp != camp {
			t.Fatalf("whose turn: %+v, want %s", x.Next, camp)
		}
	}
	if x.Turns[9].Written != 0 {
		t.Error("the answer of the camp that joined counts as written by another")
	}

	// One that is over goes on when a person names another camp, with a new secret.
	call(t, h, ana, "POST", exchanges+"/"+x.ID+"/stop", "", 204, nil)
	joined = entry{}
	call(t, h, ana, "POST", join, `{"camp":{"name":"Illusionnistes","text":"L’esprit est une illusion"}}`, 200, &joined)
	if x = joined.Exchange; x.EndReason != "" || x.Next == nil || len(x.Camps) != 4 || joined.Secret == "" || joined.Secret == key || x.CanJoin {
		t.Fatalf("goes on: %+v", joined)
	}
	key = joined.Secret
	if got := id("L’esprit est une illusion"); strings.Contains(got, "Model") {
		t.Errorf("a model is said to have written what a person did: %s", got)
	}
	refused(t, h, refusedCase{ana, "POST", join, `{"camp":{"name":"Idéalistes","text":"Tout est esprit"}}`, 403, "cannot_join"})
	closing := 0
	for i := len(x.Turns); x.Next != nil; i++ {
		if i > 40 {
			t.Fatal("it never ends")
		}
		if x.Next.Role == "CAMP" && len(x.Turns) < 18 {
			say(map[string]any{"kind": "REASON", "target": x.Camps[3].Answer.ID, "text": fmt.Sprintf("Raison %d", i)}, map[bool]string{false: "not_your_role"}[x.Next.Camp == "Illusionnistes"])
		}
		rest := map[string]any{"done": true} // from the moderator
		if x.Next.Camp == "Dualistes" {      // still held, more narrowly: only its last word says so
			rest["stances"] = []any{map[string]any{"issue": senses, "holds": true, "reason": "Pour la douleur seulement"}}
			closing += map[bool]int{true: 1}[x.Next.Closing]
		}
		if x.Next.Last { // its summary can still add what the debate brought out, not a camp
			rest["issues"], rest["camps"] = []string{"La douleur a un but"}, []any{missing}
			rest["issue_claims"] = []any{map[string]any{"issue": "La douleur a un but", "claims": []string{described}}}
		}
		end(rest, 200, "")
	}
	if len(x.Camps) != 4 || len(x.Issues) != 4 || x.Issues[3].Turn != len(x.Turns) || !slices.Equal(x.Issues[3].Claims, []string{described}) {
		t.Errorf("an issue that the summary added: %+v", x.Issues)
	}
	if s := x.Issues[0].Stances; closing != 1 || len(s) != 3 || s[2].Reason != "Pour la douleur seulement" || !s[2].Holds {
		t.Errorf("a last word: %d, %+v", closing, s)
	}
	if x.EndReason != "DONE" {
		t.Errorf("ended: %+v", x.EndReason)
	}
}

// Several missing camps can wait for a person. One leaves the list when it joins, or when its words change.
func TestProposedCampsWait(t *testing.T) {
	ana := handles("ana")[0]
	h := devServer(t)
	var d idOnly
	call(t, h, ana, "POST", "/api/v1/debates", `{"title":"Esprit","question":"Qu’est-ce que l’esprit ?","kind":"DELIBERATION","language":"fr","participants":"MODELS"}`, 201, &d)
	var made struct {
		Exchange campsView
		Secret   string
	}
	exchanges := "/api/v1/debates/" + d.ID + "/exchanges"
	call(t, h, ana, "POST", exchanges, `{"model":"Model X","max_turns":40,"camps":true}`, 201, &made)
	x := made.Exchange
	camp := func(name, text string) map[string]any { return map[string]any{"name": name, "text": text} }
	end := func(code int, want string, camps ...any) {
		t.Helper()
		into := campsView{}
		body := map[string]any{"number": len(x.Turns) + 1}
		if len(camps) > 0 {
			body["camps"] = camps
		}
		if got := asModel(t, h, made.Secret, "POST", "/api/v1/llm/exchange/turns", js(body), code, &into); got != want {
			t.Fatalf("%v: %q, want %q", camps, got, want)
		}
		if code == 200 {
			x = into
		}
	}
	waiting := func(want ...string) {
		t.Helper()
		got := []string{}
		for _, c := range x.Camps {
			if !c.Joined {
				got = append(got, c.Name+": "+c.Text)
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("waiting: %q, want %q", got, want)
		}
	}
	moderator := func() { // on to its next turn, while somebody has something to say
		t.Helper()
		for x.Next.Role != "MODERATOR" {
			for _, c := range x.Camps {
				if c.Name == x.Next.Camp {
					asModel(t, h, made.Secret, "POST", "/api/v1/llm/debates/"+d.ID+"/proposals", js(map[string]any{"kind": "REASON", "target": c.Answer.ID, "text": fmt.Sprintf("Raison %d", len(x.Turns))}), 201, nil)
				}
			}
			end(200, "")
		}
	}
	end(200, "", camp("Dualistes", "L’esprit est distinct du corps"), camp("Matérialistes", "L’esprit est le cerveau"))
	moderator()
	end(200, "", camp("Panpsychistes", "Tout a un esprit"))
	moderator()
	end(200, "", camp("Illusionnistes", "L’esprit est une illusion"))
	moderator()
	end(200, "", camp("panpsychistes", "La matière porte une forme d’expérience"))
	waiting("Illusionnistes: L’esprit est une illusion", "panpsychistes: La matière porte une forme d’expérience")
	moderator()
	end(200, "", camp("Idéalistes", "Tout est esprit"))
	moderator()
	end(409, "enough_camps", camp("Mystériens", "Personne ne peut le savoir"))
	call(t, h, ana, "POST", exchanges+"/"+x.ID+"/camps", js(map[string]any{"proposed": x.Camps[2].Number}), 200, &made)
	x = made.Exchange
	waiting("panpsychistes: La matière porte une forme d’expérience", "Idéalistes: Tout est esprit")
	if x.Next.Role != "MODERATOR" || x.Next.Number != len(x.Turns)+1 { // it was writing, even with one more camp to hear
		t.Errorf("the turn in progress went to %+v", x.Next)
	}
	end(200, "")
	if x.Next.Camp != "Dualistes" {
		t.Errorf("then: %+v", x.Next)
	}
}

// Each camp says what would change its mind. The moderator chooses after the first round what the exchange goes into, facts are
// looked up, and the summary says what came of each.
func TestDigs(t *testing.T) {
	ana := handles("ana")[0]
	h := devServer(t)
	type crux struct {
		Camp, Shown, Then, Issue string
		Turn                     int
	}
	type digsView struct {
		campsView
		Digs, Digging bool
		Cruxes        []crux
		MayCheck      int `json:"may_check"`
		Issues        []struct {
			ID, Text, Kind, Question, Word, Verdict, Finding, URL, Source, Outcome, Missing string
			LeftOut                                                                         string `json:"left_out"`
			OutcomeText                                                                     string `json:"outcome_text"`
			Stances                                                                         []struct{ Reason, Proposes string }
		}
	}
	var d idOnly
	call(t, h, ana, "POST", "/api/v1/debates", js(map[string]any{"title": "Médecins", "question": "Comment avoir assez de médecins ?", "kind": "DELIBERATION", "language": "fr", "participants": "MODELS"}), 201, &d)
	var made struct {
		Exchange digsView
		Secret   string
	}
	call(t, h, ana, "POST", "/api/v1/debates/"+d.ID+"/exchanges", `{"model":"Model X","max_turns":16,"camps":true}`, 201, &made)
	x, key := made.Exchange, made.Secret
	if !x.Digs || x.Digging || x.Cruxes == nil {
		t.Fatalf("started: %+v", x)
	}
	post := func(path string, body map[string]any, code int, want string) {
		t.Helper()
		v := digsView{}
		if got := asModel(t, h, key, "POST", "/api/v1/llm/exchange/"+path, js(body), code, &v); got != want {
			t.Errorf("%v: %q, want %q", body, got, want)
		}
		if code == 200 {
			x = v
		}
	}
	end := func(body map[string]any, code int, want string) {
		t.Helper()
		body["number"] = len(x.Turns) + 1
		if code == 200 && x.Next.Camp != "" {
			for _, c := range x.Camps {
				if c.Name == x.Next.Camp {
					asModel(t, h, key, "POST", "/api/v1/llm/debates/"+d.ID+"/proposals", js(map[string]any{"kind": "REASON", "target": c.Answer.ID, "text": fmt.Sprintf("Raison %d", len(x.Turns))}), 201, nil)
				}
			}
		}
		post("turns", body, code, want)
	}
	end(map[string]any{"camps": []any{map[string]any{"name": "Obliger", "text": "Il faut obliger"}, map[string]any{"name": "Payer", "text": "Il faut payer"}},
		"issues":   []string{"Obliger fait venir des médecins", "Un désert médical est une commune sans médecin", "La liberté passe avant l’égalité"},
		"digs":     []any{map[string]any{"issue": "Obliger fait venir des médecins", "kind": "FACT", "question": "Trop tôt ?", "camps": []string{}}},
		"outcomes": []any{}}, 200, "")
	if x.Issues[0].Kind != "" {
		t.Errorf("dug before the camps spoke: %+v", x.Issues)
	}
	end(map[string]any{"crux": map[string]any{"shown": "Obliger a fait fuir les médecins ailleurs", "then": "Payer vaut mieux"}}, 200, "")
	end(map[string]any{"crux": map[string]any{"shown": "Obliger a marché ailleurs", "then": "Obliger est possible"}}, 200, "")
	if x.Next.Role != "MODERATOR" || !x.Digging || len(x.Cruxes) != 2 || x.Cruxes[0].Then != "Payer vaut mieux" || x.Cruxes[1].Turn != 3 {
		t.Fatalf("after the first round: %+v", x)
	}
	dig := func(issue, kind string, camps ...string) map[string]any {
		return map[string]any{"issue": issue, "kind": kind, "question": "Quoi " + kind + " ?", "camps": append([]string{}, camps...)}
	}
	fact := dig("obliger  fait venir des médecins", "FACT", "Obliger", "Payer")
	word := dig("Un désert médical est une commune sans médecin", "WORD", "Payer")
	end(map[string]any{"digs": []any{dig("Autre chose", "FACT")}}, 400, "not_an_issue")
	end(map[string]any{"digs": []any{fact, fact}}, 400, "dug_twice")
	end(map[string]any{"digs": []any{word}}, 400, "word_needed")
	end(map[string]any{"digs": []any{fact}, "left_out": []any{map[string]any{"issue": "Obliger fait venir des médecins", "why": "Personne ne bougerait"}}}, 400, "dug_twice")
	word["word"] = "désert médical"
	end(map[string]any{"done": true, "issues": []string{"Il manquera des médecins en 2040"}, "digs": []any{fact, word, dig("Il manquera des médecins en 2040", "FUTURE")},
		"left_out": []any{map[string]any{"issue": "La liberté passe avant l’égalité", "why": "Tous le pensent"}}}, 200, "")
	i := x.Issues
	if len(i) != 4 || i[0].Kind != "FACT" || i[0].Question != "Quoi FACT ?" || i[1].Word != "désert médical" || i[2].LeftOut != "Tous le pensent" || i[2].Kind != "" || i[3].Kind != "FUTURE" {
		t.Fatalf("chosen: %+v", i)
	}
	if x.Digging || x.Next.Closing || x.Cruxes[0].Issue != i[0].ID || x.Cruxes[1].Issue != i[0].ID {
		t.Errorf("what would change their mind turns on the first issue that says so: %+v", x.Cruxes)
	}

	find := func(before, code int, want string, findings ...map[string]any) {
		t.Helper()
		post("findings", map[string]any{"before": before, "findings": findings}, code, want)
	}
	seen := func(issue, verdict, url string) map[string]any {
		m := map[string]any{"issue": issue, "verdict": verdict, "finding": "Cela a marché dans un pays", "source": "Un office"}
		if url != "" {
			m["url"] = url
		}
		return m
	}
	room := x.MayCheck
	find(4, 409, "turn_over", seen(i[0].ID, "PARTLY", "https://example.org/a"))
	find(5, 400, "not_dug", seen(i[1].ID, "PARTLY", "https://example.org/a"))
	find(5, 400, "source_needed", seen(i[0].ID, "PARTLY", ""))
	find(5, 400, "not_a_page", seen(i[0].ID, "PARTLY", "http://localhost/a"))
	find(5, 200, "", seen(i[0].ID, "PARTLY", "https://example.org/a"))
	if got := x.Issues[0]; got.Verdict != "PARTLY" || got.URL != "https://example.org/a" || got.Source != "Un office" || x.MayCheck != room-1 {
		t.Errorf("found: %+v, room for %d", got, x.MayCheck)
	}
	find(5, 409, "already_checked", seen(i[0].ID, "CONFIRMED", "https://example.org/b"))

	stance := func(holds bool, more string) map[string]any {
		return map[string]any{"stances": []any{map[string]any{"issue": i[0].ID, "holds": holds, more: map[string]string{"reason": "Cela marche", "proposes": "La ville oblige"}[more]}}}
	}
	first := x.Next.Camp
	end(stance(true, "reason"), 200, "")
	end(map[string]any{}, 200, "")
	for n := 0; !x.Next.Last; n++ {
		if x.Next.Camp == first && n < 4 {
			if n == 0 {
				end(stance(true, "proposes"), 200, "")
			} else {
				end(stance(false, "reason"), 200, "")
			}
			continue
		}
		if x.Digging {
			t.Errorf("turn %d chooses again", x.Next.Number)
		}
		end(map[string]any{"crux": map[string]any{"shown": "Autre chose", "then": "Autre chose"}, "digs": []any{fact}, "done": x.Next.Camp == ""}, 200, "")
	}
	if x.Cruxes[0].Shown != "Obliger a fait fuir les médecins ailleurs" {
		t.Errorf("said once: %+v", x.Cruxes)
	}
	if s := x.Issues[0].Stances; len(s) != 3 || s[1].Proposes != "La ville oblige" || s[1].Reason != "Cela marche" || s[2].Proposes != "" {
		t.Errorf("a camp keeps its reason when it says what it proposes, not when it changes its mind: %+v", s)
	}
	came := func(issue, outcome string) map[string]any {
		return map[string]any{"issue": issue, "outcome": outcome, "text": "Cela marche en partie", "missing": "Une mesure ici"}
	}
	end(map[string]any{"outcomes": []any{came(i[2].ID, "SETTLED")}}, 400, "not_dug")
	end(map[string]any{"note": "Bilan", "outcomes": []any{came(i[0].ID, "NARROWED"), came(i[3].ID, "OPEN")}}, 200, "")
	if got := x.Issues[0]; x.EndReason != "DONE" || got.Outcome != "NARROWED" || got.OutcomeText == "" || got.Missing != "Une mesure ici" || x.Issues[1].Outcome != "" {
		t.Errorf("what came of them: %+v", x.Issues)
	}
}
