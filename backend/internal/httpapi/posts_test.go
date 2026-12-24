package httpapi

import (
	"context"
	"slices"
	"strings"
	"testing"

	"elenchi/internal/pipeline"
)

// edit gives a post another text, and has it read if it may be.
func (d discussion) edit(author, post, text string) {
	d.t.Helper()
	var out struct {
		JobID string `json:"job_id"`
	}
	call(d.t, d.h, author, "PUT", "/api/v1/contributions/"+post, js(map[string]any{"text": text}), 202, &out)
	if out.JobID != "" {
		d.read(out.JobID)
	}
}

type claimView struct {
	Statement struct{ ID, Text, Status string }
	Versions  []struct {
		ID, Text, Status string
		Reason           string `json:"revision_reason"`
	}
	Occurrences []struct {
		Quote        string
		Contribution string `json:"contribution_id"`
	}
}

func (d discussion) claim(id string) (out claimView) {
	d.t.Helper()
	call(d.t, d.h, "", "GET", "/api/v1/statements/"+id, "", 200, &out)
	return
}

// says gives the claims of a post as others see them, in its order.
func (d discussion) says(post string) (texts []string, pending int) {
	d.t.Helper()
	for _, x := range d.feed(d.author).Items {
		if x.Contribution.ID == post {
			for _, c := range x.Claims {
				texts = append(texts, c.Text)
			}
			return texts, x.Pending
		}
	}
	d.t.Fatalf("no post %s", post)
	return
}

func TestEditAPost(t *testing.T) {
	hs := handles("ana", "ben", "cleo")
	ana, ben, cleo := hs[0], hs[1], hs[2]
	d := newDiscussion(t, ana, nil)
	post := d.post(ana, "La pollution dépasse les seuils, donc il faut fermer le centre aux voitures. Les bus sont assez nombreux.", nil)
	first := d.publish(ana, post, keep("s1", "s2", "s3"), linkOf("FOR", "s2", "s1"))
	air, center, bus := first.Claims["s1"], first.Claims["s2"], first.Claims["s3"]
	call(t, d.h, cleo, "POST", "/api/v1/inferences/"+first.Inferences[0]+"/review", `{"decision":"VALIDATE"}`, 200, nil)
	reply := d.post(ben, "La pollution a baissé cette année.", map[string]string{"statement_id": air})
	objection := d.publish(ben, reply, keep("s1"), linkOf("AGAINST", "s0", "s1")).Conflicts[0]

	// A typo: nothing to decide on, and the claims are said where they are now.
	d.edit(ana, post, "Bonjour ! La pollution dépasse les seuils : donc, il faut fermer le centre aux voitures... Les bus sont assez nombreux !")
	if texts, pending := d.says(post); len(texts) != 3 || pending != 0 {
		t.Errorf("after a typo: %q, %d waiting", texts, pending)
	}
	if c := d.claim(center); len(c.Versions) != 1 || len(c.Occurrences) != 1 {
		t.Errorf("the claim = %+v", c)
	}
	for _, p := range d.proposals(ana, post) {
		if p.Status != "ACCEPTED" {
			t.Errorf("asked again: %+v", p)
		}
	}

	// Other words for a claim, one less, one more. The debate waits for its author.
	d.edit(ana, post, "La pollution dépasse largement les seuils, donc il faut fermer le centre aux voitures. Le tramway passe la nuit.")
	p := d.proposals(ana, post)
	find := func(change string) proposalView {
		t.Helper()
		for _, x := range p {
			if x.Payload.Former != nil && x.Payload.Former.Change == change {
				return x
			}
		}
		t.Fatalf("no %s in %+v", change, p)
		return proposalView{}
	}
	other, gone := find(pipeline.Reworded), find(pipeline.Gone)
	if other.Payload.Text != "La pollution dépasse largement les seuils" || other.Payload.Former.Text != "La pollution dépasse les seuils" || other.ResultID != air || other.Status != "PENDING" {
		t.Errorf("reworded = %+v", other)
	}
	if gone.Payload.Text != "Les bus sont assez nombreux" || gone.ResultID != bus || gone.Status != "PENDING" {
		t.Errorf("no longer said = %+v", gone)
	}
	if texts, pending := d.says(post); !slices.Equal(texts, []string{"Il faut fermer le centre aux voitures"}) || pending != 3 {
		t.Errorf("the post says %q, %d waiting", texts, pending)
	}
	readGraph(t, d.h, ben, d.debate).want("before its author decides", map[string]string{air: "UNVERIFIED", bus: "UNVERIFIED",
		first.Inferences[0]: "VALIDATED", objection: "PROPOSED"})

	out := d.publish(ana, post, keep(other.Ref, "s2", "s3"), linkOf("FOR", "s2", other.Ref))
	if len(out.Inferences) != 1 || out.Inferences[0] != first.Inferences[0] {
		t.Errorf("the argument is made twice: %+v", out)
	}
	c := d.claim(out.Claims[other.Ref])
	if len(c.Versions) != 2 || c.Versions[0].ID != air || c.Statement.Text != "La pollution dépasse largement les seuils" || c.Versions[1].Reason != "Corrigée par son auteur en modifiant son message" {
		t.Errorf("reworded = %+v", c)
	}
	if v := d.claim(bus).Versions; len(v) != 2 || v[1].Status != "RETRACTED" || v[1].Reason != "Retirée par son auteur en modifiant son message" {
		t.Errorf("no longer said = %+v", v)
	}
	g := readGraph(t, d.h, ben, d.debate)
	g.want("published", map[string]string{first.Inferences[0]: "VALIDATED", objection: "PROPOSED", d.claim(bus).Versions[1].ID: "WITHDRAWN"})
	if r := g.reviews(first.Inferences[0]); len(r) != 1 || !r[0].Outdated {
		t.Errorf("a review of other words stands: %+v", r)
	}
	if texts, pending := d.says(post); len(texts) != 3 || pending != 0 {
		t.Errorf("the post says %q, %d waiting", texts, pending)
	}

	// What was dropped is said again: it comes back rather than being made twice.
	d.edit(ana, post, "La pollution dépasse largement les seuils, donc il faut fermer le centre aux voitures. Le tramway passe la nuit. Les bus sont assez nombreux.")
	p = d.proposals(ana, post)
	back := find(pipeline.Back)
	if _, pending := d.says(post); pending != 1 || back.Status != "PENDING" {
		t.Errorf("said again: %d waiting, %+v", pending, back)
	}
	bus = d.publish(ana, post, keep(back.Ref)).Claims[back.Ref]
	if v := d.claim(bus).Versions; len(v) != 3 || v[2].Status != "UNVERIFIED" {
		t.Errorf("said again = %+v", v)
	}

	var versions []struct{ Text, Since string }
	call(t, d.h, ben, "GET", "/api/v1/contributions/"+post+"/versions", "", 200, &versions)
	if len(versions) != 4 || versions[0].Text != "La pollution dépasse les seuils, donc il faut fermer le centre aux voitures. Les bus sont assez nombreux." {
		t.Errorf("history = %+v", versions)
	}
}

// A post can be edited at any time: what was read in its old text no longer counts.
func TestEditWhatAwaits(t *testing.T) {
	hs := handles("ana", "ben")
	ana, ben := hs[0], hs[1]
	d := newDiscussion(t, ana, nil)
	path := "/api/v1/debates/" + d.debate + "/contributions"
	var out struct {
		ID    string `json:"contribution_id"`
		JobID string `json:"job_id"`
	}
	call(t, d.h, ana, "POST", path, js(map[string]any{"text": "Il faut un péage.", "language": "fr", "extraction_consent": true}), 202, &out)
	post := "/api/v1/contributions/" + out.ID
	refused(t, d.h,
		refusedCase{ben, "PUT", post, `{"text":"Il faut tout raser."}`, 403, "not_author"},
		refusedCase{"", "PUT", post, `{"text":"Il faut tout raser."}`, 401, "unauthenticated"},
		refusedCase{ana, "PUT", post, `{"text":"  "}`, 400, "invalid_text"},
	)
	// Edited before it was read.
	d.edit(ana, out.ID, "Il faut un tramway. Il faut des bus.")
	d.read(out.JobID)
	if p := d.proposals(ana, out.ID); p["s1"].Payload.Text != "Il faut un tramway" || p["s2"].Ref == "" || p["s3"].Ref != "" {
		t.Errorf("read twice: %+v", p)
	}
	// Edited before its author decided, somebody having answered it.
	reply := d.post(ben, "Un tramway coûte trop cher.", map[string]string{"contribution_id": out.ID})
	d.edit(ana, out.ID, "Il faut un tramway. Il faut planter des arbres.")
	body := js(map[string]any{"job_id": out.JobID, "claims": keep("s1"), "links": []any{}})
	refused(t, d.h, refusedCase{ana, "POST", post + "/breakdown", body, 409, "edited"})
	early := d.publish(ben, reply, keep("s1"), linkOf("AGAINST", "s0", "s1"))
	if texts, pending := d.says(out.ID); !slices.Equal(texts, []string{"Il faut un tramway"}) || pending != 2 {
		t.Errorf("answered in its new text: %q, %d waiting", texts, pending)
	}
	// Its author has not decided on the claim answered: they still do, in its other words.
	d.edit(ana, out.ID, "Il faut un tramway moderne. Il faut planter des arbres.")
	p := d.proposals(ana, out.ID)
	if f := p["s1"].Payload.Former; f == nil || f.Change != pipeline.Reworded || f.Approved || p["s1"].ResultID != early.Claims["s0"] {
		t.Errorf("reworded before its author decided: %+v", p["s1"])
	}
	kept := d.publish(ana, out.ID, keep("s1")).Claims["s1"]
	if c := d.claim(kept); c.Statement.Text != "Il faut un tramway moderne" || c.Versions[0].ID != early.Claims["s0"] {
		t.Errorf("published = %+v", c)
	}
	readGraph(t, d.h, ben, d.debate).want("published", map[string]string{early.Conflicts[0]: "PROPOSED"})
	// What they left out is not proposed again.
	d.edit(ana, out.ID, "Il faut un tramway moderne ! Il faut planter des arbres.")
	if texts, pending := d.says(out.ID); len(texts) != 1 || pending != 0 {
		t.Errorf("left out before: %q, %d waiting", texts, pending)
	}

	// An answer to words that are gone is about nothing its author says.
	gone := d.post(ana, "Le marché est vide.", nil)
	reply = d.post(ben, "Le marché est plein le samedi.", map[string]string{"contribution_id": gone})
	d.edit(ana, gone, "Le parking est vide.")
	about := d.publish(ben, reply, keep("s1"), linkOf("AGAINST", "s0", "s1")).Claims["s0"]
	if texts, _ := d.says(gone); len(texts) != 0 || d.claim(about).Statement.Text != "Le marché est vide" {
		t.Errorf("the post says %q", texts)
	}
}

// What somebody else rests on stays in the debate.
func TestEditedPostLeavesWhatOthersUse(t *testing.T) {
	hs := handles("ana", "ben")
	ana, ben := hs[0], hs[1]
	d := newDiscussion(t, ana, nil)
	post := d.post(ana, "Il faut fermer le centre aux voitures. Le bruit empêche de dormir. Le tramway est vide.", nil)
	claims := d.publish(ana, post, keep("s1", "s2", "s3")).Claims
	var inf idOnly
	call(t, d.h, ben, "POST", "/api/v1/debates/"+d.debate+"/inferences",
		js(map[string]any{"scheme": "consequences", "premise_ids": []string{claims["s2"]}, "conclusion_id": claims["s1"]}), 201, &inf)
	d.edit(ana, post, "Il faut fermer le centre aux voitures. Le tramway est vide.")
	if texts, pending := d.says(post); len(texts) != 2 || pending != 0 {
		t.Errorf("the post says %q, %d waiting", texts, pending)
	}
	d.edit(ana, post, "Il faut fermer le centre aux voitures.")
	if _, pending := d.says(post); pending != 1 {
		t.Errorf("%d waiting", pending)
	}
	d.publish(ana, post, keep("g1")) // kept on purpose
	readGraph(t, d.h, ben, d.debate).want("kept", map[string]string{claims["s2"]: "UNVERIFIED", claims["s3"]: "UNVERIFIED", inf.ID: "PROPOSED"})
	d.edit(ana, post, "Bonjour. Il faut fermer le centre aux voitures !")
	for ref, p := range d.proposals(ana, post) {
		if p.Payload.Former != nil {
			t.Errorf("asked again: %s %+v", ref, p)
		}
	}
	if c := d.claim(claims["s2"]); len(c.Occurrences) != 0 || len(c.Versions) != 1 {
		t.Errorf("a claim its author no longer says = %+v", c)
	}
}

// A post that changes sides withdraws what it said of the same claims.
func TestEditedPostChangesSides(t *testing.T) {
	hs := handles("ana", "ben")
	ana, ben := hs[0], hs[1]
	d := newDiscussion(t, ana, map[string]any{"question": "Faut-il fermer le centre aux voitures ?", "answers": []string{"Il faut fermer le centre aux voitures"}})
	post := d.post(ben, "Oui, parce que les bus sont gratuits.", nil)
	p := d.proposals(ben, post)
	was := d.publish(ben, post, keep("s1"), linkOf("FOR", "s0", "s1"))
	if len(was.Inferences) != 1 {
		t.Fatalf("published = %+v from %+v", was, p)
	}
	d.edit(ben, post, "Non, les bus sont gratuits.")
	p = d.proposals(ben, post)
	if _, pending := d.says(post); pending != 0 { // that is for its author
		t.Errorf("others see %d waiting", pending)
	}
	if s := p["s1"]; s.Status != "ACCEPTED" || p["r1"].Status != "PENDING" || p["s0"].Status != "ACCEPTED" {
		t.Errorf("proposals = %+v", p)
	}
	now := d.publish(ben, post, keep("s1"), linkOf("AGAINST", "s0", "s1"))
	if len(now.Conflicts) != 1 || now.Claims["s1"] != was.Claims["s1"] {
		t.Fatalf("published = %+v", now)
	}
	readGraph(t, d.h, ana, d.debate).want("the other side", map[string]string{was.Inferences[0]: "WITHDRAWN", now.Conflicts[0]: "PROPOSED"})
	// What the text does not tell any more, its author chose: the post keeps its side, unless they say.
	d.edit(ben, post, "Les bus sont gratuits. Les trains sont pleins.")
	if p := d.proposals(ben, post); p["k1"].ResultID != now.Conflicts[0] || p["k1"].Status != "ACCEPTED" {
		t.Errorf("proposals = %+v", p)
	}
	call(t, d.h, ben, "POST", "/api/v1/contributions/"+post+"/breakdown", js(map[string]any{"claims": keep("s2"), "links": []any{}, "unlinks": []string{now.Conflicts[0]}}), 200, nil)
	readGraph(t, d.h, ana, d.debate).want("no side", map[string]string{now.Conflicts[0]: "WITHDRAWN", now.Claims["s1"]: "UNVERIFIED"})
}

func TestWithdrawAPost(t *testing.T) {
	hs := handles("ana", "ben", "cleo")
	ana, ben, cleo := hs[0], hs[1], hs[2]
	d := newDiscussion(t, ana, map[string]any{"question": "Faut-il fermer le centre aux voitures ?", "answers": []string{"Il faut fermer le centre aux voitures"}})
	text := "Oui, parce que le bruit empêche de dormir. La pollution tue. Les bus sont gratuits."
	id := d.post(ana, text, nil)
	post := "/api/v1/contributions/" + id
	out := d.publish(ana, id, keep("s1", "s2", "s3"), linkOf("FOR", "s0", "s1"), linkOf("FOR", "s0", "s2"), linkOf("FOR", "s0", "s3"))
	noise, air, bus := out.Claims["s1"], out.Claims["s2"], out.Claims["s3"]
	byNoise, byAir, byBus := out.Inferences[0], out.Inferences[1], out.Inferences[2]
	call(t, d.h, cleo, "POST", "/api/v1/inferences/"+byNoise+"/review", `{"decision":"VALIDATE"}`, 200, nil)
	call(t, d.h, ana, "PUT", "/api/v1/inferences/"+byAir+"/withdrawal", "", 204, nil)
	reply := d.post(ben, "Non, les bus sont pleins.", map[string]string{"contribution_id": id})
	theirs := d.publish(ben, d.post(ben, "La pollution tue.", nil), keep("s1")).Claims["s1"]
	if theirs != air {
		t.Fatalf("ben says %s, not %s", theirs, air)
	}

	refused(t, d.h, refusedCase{ben, "PUT", post + "/withdrawal", "", 403, "not_author"}, refusedCase{ben, "DELETE", post + "/withdrawal", "", 403, "not_author"})
	call(t, d.h, ana, "DELETE", post+"/withdrawal", "", 204, nil) // nothing to put back
	call(t, d.h, ana, "PUT", post+"/withdrawal", "", 204, nil)
	call(t, d.h, ana, "PUT", post+"/withdrawal", "", 204, nil)
	g := readGraph(t, d.h, "", d.debate)
	g.want("withdrawn", map[string]string{noise: "", bus: "", air: "UNVERIFIED", byAir: "WITHDRAWN",
		d.claim(noise).Versions[1].ID: "WITHDRAWN", byNoise: "", byBus: ""}) // the links of a claim withdrawn are not told
	for _, x := range d.feed(ben).Items {
		switch x.Contribution.ID {
		case id:
			if x.Contribution.Text != "[Withdrawn by its author]" || x.Contribution.WithdrawnAt == "" || len(x.Claims) != 0 {
				t.Errorf("the post = %+v", x)
			}
		case reply:
			if to := x.Contribution.ReplyTo; to == nil || to.Text != "[Withdrawn by its author]" {
				t.Errorf("answered = %+v", to)
			}
		}
	}
	if c := d.claim(air); len(c.Occurrences) != 1 {
		t.Errorf("said in = %+v", c.Occurrences)
	}
	if p := d.proposals(ben, id); len(p) != 0 {
		t.Errorf("proposals = %+v", p)
	}
	refused(t, d.h,
		refusedCase{ana, "PUT", post, `{"text":"Encore moi"}`, 409, "withdrawn"},
		refusedCase{ana, "POST", post + "/breakdown", breakdownOf(keep("s1")), 409, "withdrawn"},
		refusedCase{ben, "POST", "/api/v1/debates/" + d.debate + "/contributions", js(map[string]any{"text": "Non.", "language": "fr", "reply_to": map[string]string{"contribution_id": id}}), 422, "not_answerable"},
	)
	var versions []struct{ Text string }
	call(t, d.h, ben, "GET", post+"/versions", "", 200, &versions)
	if len(versions) != 1 || versions[0].Text != text { // what it said stays in its history
		t.Errorf("history = %+v", versions)
	}

	call(t, d.h, ana, "DELETE", post+"/withdrawal", "", 204, nil)
	g = readGraph(t, d.h, "", d.debate)
	g.want("put back", map[string]string{byNoise: "VALIDATED", byAir: "WITHDRAWN", byBus: "PROPOSED", air: "UNVERIFIED"})
	if v := d.claim(noise).Versions; len(v) != 3 || v[1].Reason != "Retirée avec le message de son auteur" || v[2].Reason != "Remise avec le message de son auteur" {
		t.Errorf("history of a claim = %+v", v)
	}
	if texts, _ := d.says(id); len(texts) != 3 {
		t.Errorf("the post says %q", texts)
	}

	// Withdrawn before its author decided on it: what others answered in it goes too.
	early := d.post(ana, "Le marché est vide.", nil)
	reply = d.post(ben, "Le marché est plein le samedi.", map[string]string{"contribution_id": early})
	answered := d.publish(ben, reply, keep("s1"), linkOf("AGAINST", "s0", "s1"))
	call(t, d.h, ana, "PUT", "/api/v1/contributions/"+early+"/withdrawal", "", 204, nil)
	readGraph(t, d.h, "", d.debate).want("withdrawn early", map[string]string{answered.Claims["s0"]: "", answered.Conflicts[0]: "", answered.Claims["s1"]: "UNVERIFIED"})
	call(t, d.h, ana, "DELETE", "/api/v1/contributions/"+early+"/withdrawal", "", 204, nil)
	readGraph(t, d.h, "", d.debate).want("back early", map[string]string{answered.Conflicts[0]: "PROPOSED"})
	if _, pending := d.says(early); pending != 1 {
		t.Errorf("%d waiting", pending)
	}
}

// Nothing reads an answer to a question: its claim follows its words.
func TestEditAPostNobodyReads(t *testing.T) {
	ana := handles("ana")[0]
	d := newDiscussion(t, ana, nil)
	base := "/api/v1/debates/" + d.debate
	say := func(text string) string {
		t.Helper()
		var out struct {
			ID string `json:"contribution_id"`
		}
		call(t, d.h, ana, "POST", base+"/contributions", js(map[string]any{"text": text, "language": "fr"}), 202, &out)
		return out.ID
	}
	claim := func(post, text string, start, end int) string {
		t.Helper()
		var st idOnly
		call(t, d.h, ana, "POST", base+"/statements", js(map[string]any{"text": text, "kind": "FACT", "language": "fr",
			"occurrence": map[string]any{"contribution_id": post, "start": start, "end": end}}), 201, &st)
		return st.ID
	}
	answer := "Le comptage date de 2023"
	post := say(answer)
	whole := claim(post, answer, 0, 24)
	d.edit(ana, post, "Le comptage date de 2024.")
	if c := d.claim(whole); len(c.Versions) != 2 || c.Versions[1].Text != "Le comptage date de 2024." || c.Versions[1].Reason != "Corrigée par son auteur en modifiant son message" {
		t.Errorf("an answer to a question = %+v", c.Versions)
	}
	post = say("Les bus sont gratuits. Le tram est cher.")
	bus, tram := claim(post, "Les bus sont gratuits", 0, 21), claim(post, "Le tram est cher", 23, 39)
	d.edit(ana, post, "À mon avis, les bus sont gratuits !")
	if o := d.claim(bus).Occurrences; len(o) != 1 || o[0].Quote != "les bus sont gratuits" {
		t.Errorf("said elsewhere in the post: %+v", o)
	}
	if c := d.claim(tram); len(c.Occurrences) != 0 || len(c.Versions) != 1 {
		t.Errorf("no longer said: %+v", c)
	}
	// Its author may have it read later, without changing it.
	var out struct {
		JobID string `json:"job_id"`
	}
	call(t, d.h, ana, "PUT", "/api/v1/contributions/"+post, js(map[string]any{"text": "À mon avis, les bus sont gratuits !", "extraction_consent": true}), 202, &out)
	d.read(out.JobID)
	if texts, pending := d.says(post); !slices.Equal(texts, []string{"Les bus sont gratuits"}) || pending != 0 {
		t.Errorf("the post says %q, %d waiting", texts, pending)
	}
	var versions []struct{ Text string }
	call(t, d.h, ana, "GET", "/api/v1/contributions/"+post+"/versions", "", 200, &versions)
	if len(versions) != 2 {
		t.Errorf("history = %+v", versions)
	}
}

func TestEditedPostAndModeration(t *testing.T) {
	hs := handles("ana", "ben", "mod")
	ana, ben, mod := hs[0], hs[1], hs[2]
	d := newDiscussion(t, ana, nil)
	d.s.Cfg.AdminHandles = []string{mod}
	id := d.post(ana, "Ben est un menteur.", nil)
	var report idOnly
	call(t, d.h, ben, "POST", "/api/v1/reports", js(map[string]any{"target_type": "contribution", "target_id": id, "reason": "HARASSMENT"}), 201, &report)
	d.edit(ana, id, "Ben se trompe.")
	var reports []struct {
		ID, TargetText string
		Text           string `json:"target_text"`
		Edited         bool   `json:"edited_since"`
	}
	call(t, d.h, mod, "GET", "/api/v1/moderation/reports", "", 200, &reports)
	i := slices.IndexFunc(reports, func(r struct {
		ID, TargetText string
		Text           string `json:"target_text"`
		Edited         bool   `json:"edited_since"`
	}) bool {
		return r.ID == report.ID
	})
	if i < 0 || reports[i].Text != "Ben est un menteur." || !reports[i].Edited {
		t.Errorf("reports = %+v", reports)
	}
	call(t, d.h, mod, "POST", "/api/v1/moderation/reports/"+report.ID+"/actions", `{"action":"HIDE","reason":"attaque personnelle"}`, 201, nil)
	read := func(who string) (out []struct{ Text string }) {
		t.Helper()
		call(t, d.h, who, "GET", "/api/v1/contributions/"+id+"/versions", "", 200, &out)
		return
	}
	if v := read(ben); len(v) != 2 || v[0].Text != "[Hidden by moderation]" || v[1].Text != v[0].Text {
		t.Errorf("history for others = %+v", v)
	}
	if v := read(ana); v[1].Text != "Ben se trompe." {
		t.Errorf("history for its author = %+v", v)
	}
	if len(d.proposals(ben, id)) != 0 || len(d.proposals(ana, id)) == 0 {
		t.Error("the proposals quote a hidden post")
	}
	d.edit(ana, id, "Ben se trompe, à mon avis.")
	if x := d.feed(ben).Items[0].Contribution; x.Text != "[Hidden by moderation]" {
		t.Errorf("edited after it was hidden: %+v", x)
	}
}

func TestErasureLeavesNoText(t *testing.T) {
	hs := handles("ana", "ben")
	ana, ben := hs[0], hs[1]
	d := newDiscussion(t, ben, nil)
	secret := "Mon voisin Untel " + ana[len(ana)-6:]
	id := d.post(ana, secret+" fait du bruit. Il faut un péage.", nil)
	d.edit(ana, id, secret+" dort mal. Il faut un péage.")
	d.publish(ana, id, keep("s2"))
	d.edit(ana, id, "Il faut un péage. "+secret+" est parti.")
	reply := d.post(ben, "Ton voisin est là.", map[string]string{"contribution_id": id})
	var export struct {
		Contributions []struct{ Text string }
		Texts         []struct{ Kind, Text string }
	}
	call(t, d.h, ana, "GET", "/api/v1/users/me/export", "", 200, &export)
	kinds := map[string]int{}
	for _, x := range export.Texts {
		kinds[x.Kind]++
	}
	if len(export.Contributions) != 1 || kinds["FORMER_TEXT"] != 2 || kinds["CLAIM"] != 1 {
		t.Errorf("export = %+v", export)
	}
	call(t, d.h, ana, "DELETE", "/api/v1/users/me", "", 202, nil)
	for _, path := range []string{"/api/v1/contributions/" + id + "/versions", "/api/v1/contributions/" + id + "/suggestions",
		"/api/v1/contributions/" + reply + "/suggestions", "/api/v1/contributions/" + id, "/api/v1/debates/" + d.debate + "/feed"} {
		var raw any
		call(t, d.h, ben, "GET", path, "", 200, &raw)
		if s := js(raw); strings.Contains(s, "Untel") {
			t.Errorf("%s still says it: %s", path, s)
		}
	}
	if x := d.feed(ben).Items[1].Contribution; x.Text != "[Erased with its author’s account]" {
		t.Errorf("the post = %+v", x)
	}
	var n int
	if err := d.s.Store.Pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM contribution WHERE text LIKE $1)
		+ (SELECT count(*) FROM contribution_version WHERE text LIKE $1) + (SELECT count(*) FROM occurrence WHERE quote LIKE $1)
		+ (SELECT count(*) FROM suggestion WHERE payload::text LIKE $1)`, "%"+secret+"%").Scan(&n); err != nil || n != 0 {
		t.Errorf("%d rows still say it (%v)", n, err)
	}
}

// Its author can edit a post again before deciding on what changed, and word its claims elsewhere.
func TestEditAgainAndAgain(t *testing.T) {
	ana := handles("ana")[0]
	d := newDiscussion(t, ana, nil)
	text := "Le bruit empêche de dormir. Les bus sont gratuits."
	post := d.post(ana, text, nil)
	first := d.publish(ana, post, keep("s1", "s2")).Claims
	ready := func() int {
		t.Helper()
		var n notifList
		call(t, d.h, ana, "GET", "/api/v1/notifications", "", 200, &n)
		return len(n.Items)
	}
	told := ready()
	waiting := func(when string, want ...string) map[string]proposalView {
		t.Helper()
		p, got := d.proposals(ana, post), []string{}
		for _, x := range p {
			if x.Status == "PENDING" && x.Kind == "SPAN" {
				change := "NEW"
				if x.Payload.Former != nil {
					change = x.Payload.Former.Change
				}
				got = append(got, change+" "+x.Payload.Text)
			}
		}
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("%s: %q, want %q", when, got, want)
		}
		return p
	}
	d.edit(ana, post, "Le bruit empêche de travailler.")
	waiting("two changes", "GONE Les bus sont gratuits", "REWORDED Le bruit empêche de travailler")
	if ready() == told {
		t.Error("its author is not told that something awaits them")
	}
	told = ready()
	d.edit(ana, post, "Le bruit empêche vraiment de travailler. Les bus sont gratuits !")
	waiting("one undone", "REWORDED Le bruit empêche vraiment de travailler")
	d.edit(ana, post, text)
	waiting("all undone")
	if texts, _ := d.says(post); len(texts) != 2 || ready() != told+1 {
		t.Errorf("as before: %q", texts)
	}
	for _, id := range []string{first["s1"], first["s2"]} {
		if c := d.claim(id); len(c.Versions) != 1 || len(c.Occurrences) != 1 {
			t.Errorf("as before: %+v", c)
		}
	}

	// It says something else, and what it said goes; or what another claim says.
	d.edit(ana, post, "Le bruit empêche de travailler. Les bus sont gratuits.")
	p := waiting("reworded", "REWORDED Le bruit empêche de travailler")
	apart := d.publish(ana, post, []map[string]any{{"ref": "s1", "apart": true}}).Claims["s1"]
	if c := d.claim(apart); len(c.Versions) != 1 || p["s1"].ResultID != first["s1"] {
		t.Errorf("a claim of its own = %+v", c)
	}
	if v := d.claim(first["s1"]).Versions; len(v) != 2 || v[1].Status != "RETRACTED" {
		t.Errorf("what it said before = %+v", v)
	}
	var tram idOnly
	call(t, d.h, ana, "POST", "/api/v1/debates/"+d.debate+"/statements", js(map[string]any{"text": "Les bus sont gratuits le soir", "kind": "FACT", "language": "fr"}), 201, &tram)
	d.edit(ana, post, "Le bruit empêche de travailler. Les bus sont gratuits le soir.")
	waiting("in the words of another claim", "REWORDED Les bus sont gratuits le soir")
	if got := d.publish(ana, post, keep("s2")).Claims["s2"]; got != tram.ID {
		t.Errorf("made twice: %s, want %s", got, tram.ID)
	}
	if v := d.claim(first["s2"]).Versions; len(v) != 2 || v[1].Status != "RETRACTED" {
		t.Errorf("what it said before = %+v", v)
	}

	// Its author words the claim otherwise in the debate: the post still says it.
	call(t, d.h, ana, "POST", "/api/v1/statements/"+tram.ID+"/revisions", `{"text":"Les bus de la ville sont gratuits après 20 h","reason":"plus précis"}`, 201, nil)
	d.edit(ana, post, "Le bruit empêche de travailler ! Les bus sont gratuits le soir…")
	p = waiting("worded otherwise in the debate")
	if x := p["s2"]; x.Payload.Text != "Les bus de la ville sont gratuits après 20 h" {
		t.Errorf("the claim = %+v", x)
	}
	d.edit(ana, post, "Le bruit empêche de travailler. Les bus de la ville sont gratuits après 20 h.")
	waiting("with the words of the debate")
	d.publish(ana, d.post(ana, "Le bruit empêche de travailler.", nil), keep("s1"))
	d.edit(ana, post, "Les bus de la ville sont gratuits après 20 h.")
	waiting("said in another post")
}
