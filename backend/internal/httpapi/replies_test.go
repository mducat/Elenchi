package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"elenchi/internal/pipeline"
	"elenchi/internal/vocabulary"
)

type feedView struct {
	Items []struct {
		Contribution struct {
			ID          string `json:"id"`
			Text        string
			EditedAt    string `json:"edited_at"`
			WithdrawnAt string `json:"withdrawn_at"`
			ReplyTo     *struct {
				ContributionID string `json:"contribution_id"`
				AuthorHandle   string `json:"author_handle"`
				Text           string
				Claim          *struct{ ID, Text string }
			} `json:"reply_to"`
		}
		Claims  []struct{ ID, Text string }
		Pending int
	}
}

type proposalView struct {
	Kind, Ref, Status string
	ResultID          string `json:"result_id"`
	Payload           struct {
		Text           string   `json:"canonical_text"`
		Quote          string   `json:"quote"`
		Answered       bool     `json:"answered"`
		StatementID    string   `json:"statement_id"`
		SpanRef        string   `json:"span_ref"`
		Candidate      string   `json:"candidate_statement_id"`
		CandidateText  string   `json:"candidate_text"`
		PremiseRefs    []string `json:"premise_refs"`
		ConclusionRef  string   `json:"conclusion_ref"`
		FromRef, ToRef string
		Former         *pipeline.Former
	}
}

type publishedView struct {
	Claims                map[string]string
	Inferences, Conflicts []string
}

// discussion is a debate in French whose posts are read by the worker as they come.
type discussion struct {
	t      *testing.T
	s      *Server
	h      http.Handler
	debate string
	author string
}

func newDiscussion(t *testing.T, author string, fields map[string]any) discussion {
	t.Helper()
	s, h := platformServer(t, nil)
	s.Cfg.ExtractionEnabled = true
	if err := vocabulary.Sync(context.Background(), s.Store); err != nil {
		t.Fatal(err)
	}
	b := map[string]any{"title": "Centre", "question": "Que faire du centre ?", "kind": "DELIBERATION", "language": "fr"}
	for k, v := range fields {
		b[k] = v
	}
	var d idOnly
	call(t, h, author, "POST", "/api/v1/debates", js(b), 201, &d)
	return discussion{t, s, h, d.ID, author}
}

func js(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// post publishes a post, answering a post or a claim if replyTo says so, and has it read.
func (d discussion) post(author, text string, replyTo map[string]string) string {
	d.t.Helper()
	b := map[string]any{"text": text, "language": "fr", "extraction_consent": true}
	if replyTo != nil {
		b["reply_to"] = replyTo
	}
	var out struct {
		ID    string `json:"contribution_id"`
		JobID string `json:"job_id"`
	}
	call(d.t, d.h, author, "POST", "/api/v1/debates/"+d.debate+"/contributions", js(b), 202, &out)
	d.read(out.JobID)
	return out.ID
}

// read has the worker run a job.
func (d discussion) read(id string) {
	d.t.Helper()
	job, err := d.s.Store.Q.GetJob(context.Background(), uuid.MustParse(id))
	if err != nil {
		d.t.Fatal(err)
	}
	e := &pipeline.Extractor{Store: d.s.Store, Enabled: true, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	if _, err := e.Handle(context.Background(), job); err != nil {
		d.t.Fatal(err)
	}
}

func (d discussion) feed(user string) feedView {
	d.t.Helper()
	var out feedView
	call(d.t, d.h, user, "GET", "/api/v1/debates/"+d.debate+"/feed", "", 200, &out)
	return out
}

func (d discussion) proposals(user, post string) map[string]proposalView {
	d.t.Helper()
	var list []proposalView
	call(d.t, d.h, user, "GET", "/api/v1/contributions/"+post+"/suggestions", "", 200, &list)
	out := map[string]proposalView{}
	for _, p := range list {
		out[p.Ref] = p
	}
	return out
}

func (d discussion) publish(user, post string, claims []map[string]any, links ...map[string]any) publishedView {
	d.t.Helper()
	var out publishedView
	call(d.t, d.h, user, "POST", "/api/v1/contributions/"+post+"/breakdown", breakdownOf(claims, links...), 200, &out)
	return out
}

func breakdownOf(claims []map[string]any, links ...map[string]any) string {
	if links == nil {
		links = []map[string]any{}
	}
	return js(map[string]any{"claims": claims, "links": links})
}

func keep(refs ...string) []map[string]any {
	out := []map[string]any{}
	for _, r := range refs {
		out = append(out, map[string]any{"ref": r})
	}
	return out
}

func linkOf(side, to string, from ...string) map[string]any {
	return map[string]any{"side": side, "from": from, "to": to}
}

func TestReplyToAClaim(t *testing.T) {
	hs := handles("ana", "ben", "cleo")
	ana, ben, cleo := hs[0], hs[1], hs[2]
	d := newDiscussion(t, ana, nil)
	first := d.post(ana, "Il faut fermer le centre aux voitures. La pollution y dépasse les seuils.", nil)
	if p := d.proposals(ana, first); p["s0"].Ref != "" || p["s1"].Payload.Text != "Il faut fermer le centre aux voitures" {
		t.Fatalf("a post that answers nothing: %+v", p)
	}
	claims := d.publish(ana, first, keep("s1", "s2")).Claims

	reply := d.post(ben, "Non, les livraisons deviendraient impossibles.", map[string]string{"statement_id": claims["s1"]})
	p := d.proposals(ben, reply)
	if s := p["s0"]; !s.Payload.Answered || s.Status != "ACCEPTED" || s.ResultID != claims["s1"] {
		t.Errorf("claim answered = %+v", s)
	}
	feed := d.feed(ben)
	if to := feed.Items[0].Contribution.ReplyTo; to == nil || to.ContributionID != first || to.AuthorHandle != ana || to.Claim == nil || to.Claim.ID != claims["s1"] {
		t.Errorf("reply_to = %+v", to) // the claim alone stands for the post that states it
	}
	if feed.Items[0].Pending != 1 || len(feed.Items[1].Claims) != 2 {
		t.Errorf("feed = %+v", feed.Items)
	}
	if d.feed(cleo).Items[0].Pending != 0 {
		t.Error("what awaits an author is shown to others")
	}

	if code, _ := status(t, d.h, cleo, "POST", "/api/v1/contributions/"+reply+"/breakdown", breakdownOf(keep("s1"))); code != 403 {
		t.Errorf("breakdown of someone else's post: %d", code)
	}
	out := d.publish(ben, reply, keep("s1"), linkOf("AGAINST", "s0", "s1"))
	if len(out.Conflicts) != 1 || out.Claims["s1"] == "" {
		t.Fatalf("published = %+v", out)
	}
	if st := d.proposals(ben, reply)["r1"]; st.Status != "ACCEPTED" || st.ResultID != out.Conflicts[0] {
		t.Errorf("the objection proposed = %+v", st)
	}
	if code, e := status(t, d.h, ben, "POST", "/api/v1/contributions/"+reply+"/breakdown", breakdownOf(keep("s1"))); code != 409 || e != "already_reviewed" {
		t.Errorf("published twice: %d %s", code, e)
	}
	var notes struct {
		Items []struct {
			Type      string
			SubjectID string `json:"subject_id"`
			Text      string
		}
	}
	call(t, d.h, ana, "GET", "/api/v1/notifications", "", 200, &notes)
	got := map[string]string{}
	for _, n := range notes.Items {
		got[n.Type] = n.SubjectID
	}
	if got["REPLY"] != reply || got["OBJECTION"] != out.Conflicts[0] {
		t.Errorf("notifications = %+v", notes.Items)
	}
}

func TestReplyToAPost(t *testing.T) {
	hs := handles("ana", "ben")
	ana, ben := hs[0], hs[1]
	d := newDiscussion(t, ana, nil)
	first := d.post(ana, "La pollution dépasse les seuils, donc il faut fermer le centre aux voitures. Les bus sont assez nombreux.", nil)
	to := map[string]string{"contribution_id": first}

	// Nobody decided on the claims of the first post yet: they are answered all the same.
	early := d.post(ben, "C’est trop cher.", to)
	p := d.proposals(ben, early)
	if s := p["s0"]; s.Status != "PENDING" || s.Payload.Text != "Il faut fermer le centre aux voitures" {
		t.Fatalf("main claim of a post = %+v", s)
	}
	if s := p["s1"]; s.Payload.Text != "Fermer le centre aux voitures est trop cher" {
		t.Errorf("completed claim = %q", s.Payload.Text)
	}
	out := d.publish(ben, early, keep("s1"), linkOf("AGAINST", "s0", "s1"))
	target := out.Claims["s0"]
	if target == "" || len(out.Conflicts) != 1 {
		t.Fatalf("published = %+v", out)
	}
	if post := d.feed(ana).Items[1]; len(post.Claims) != 1 || post.Claims[0].ID != target || post.Pending != 3 {
		t.Errorf("the first post = %+v", post) // in the words of its author, who still decides
	}
	// Its author decides afterwards: the claim is not made twice.
	q := d.proposals(ana, first)
	inf := q["i1"].Payload
	kept := d.publish(ana, first, keep("s1", "s2", "s3"), linkOf("FOR", inf.ConclusionRef, inf.PremiseRefs...))
	if kept.Claims[inf.ConclusionRef] != target || len(kept.Inferences) != 1 {
		t.Errorf("published by the author = %+v, want %s", kept, target)
	}

	// Now its words tell which claim a reply is about, or else it is what the post argues for.
	bus := d.proposals(ben, d.post(ben, "Les bus sont pleins tous les matins, ils ne sont pas assez nombreux.", to))
	if got := bus["s0"].Payload.Text; got != "Les bus sont assez nombreux" {
		t.Errorf("claim chosen by its words = %q", got)
	}
	other := d.proposals(ben, d.post(ben, "Je ne suis pas d’accord.", to))
	if got := other["s0"]; got.ResultID != target || other["s1"].Ref != "" {
		t.Errorf("claim chosen without words = %+v", got)
	}
}

// A claim answered before its author came to it stays in their hands.
func TestClaimAnsweredEarly(t *testing.T) {
	hs := handles("ana", "ben")
	ana, ben := hs[0], hs[1]
	d := newDiscussion(t, ana, nil)
	say := func(text, answer string) (post, reply string) {
		post = d.post(ana, text, nil)
		return post, d.post(ben, answer, map[string]string{"contribution_id": post})
	}
	object := func(reply string) publishedView {
		return d.publish(ben, reply, keep("s1"), linkOf("AGAINST", "s0", "s1"))
	}
	type statement struct {
		Statement struct {
			Status    string
			CreatedBy string `json:"created_by"`
		}
		Versions []struct{ ID, Text, Status string }
	}
	read := func(id string) (out statement) {
		call(t, d.h, ana, "GET", "/api/v1/statements/"+id, "", 200, &out)
		return
	}

	post, reply := say("Il faut construire un tramway.", "Un tramway coûte trop cher.")
	early := object(reply).Claims["s0"]
	if code, _ := status(t, d.h, ben, "POST", "/api/v1/statements/"+early+"/revisions", `{"text":"Il faut raser le centre","reason":"non"}`); code != 403 {
		t.Errorf("reworded by the person who answers it: %d", code)
	}
	// Reworded: the objection follows.
	mine := d.publish(ana, post, []map[string]any{{"ref": "s1", "text": "Il faut construire deux lignes de tramway"}}).Claims["s1"]
	if v := read(mine).Versions; len(v) != 2 || v[0].ID != early || v[1].ID != mine {
		t.Errorf("versions = %+v", v)
	}
	var graph struct {
		Edges []struct{ Type, Source, Target string }
	}
	call(t, d.h, ana, "GET", "/api/v1/debates/"+d.debate+"/graph", "", 200, &graph)
	if !slices.ContainsFunc(graph.Edges, func(e struct{ Type, Source, Target string }) bool { return e.Target == mine }) {
		t.Errorf("the objection does not follow: %+v", graph.Edges)
	}

	// Left out: withdrawn, and no longer a claim of the post.
	post, reply = say("Les pistes cyclables sont vides.", "Les pistes cyclables sont pleines le matin.")
	early = object(reply).Claims["s0"]
	d.publish(ana, post, keep())
	if v := read(early).Versions; len(v) != 2 || v[1].Status != "RETRACTED" {
		t.Errorf("versions = %+v", v)
	}
	if c := d.feed(ana).Items[1].Claims; len(c) != 0 {
		t.Errorf("claims of the post = %+v", c)
	}

	// Decided on while the reply waited: it bears on the author's wording, or on a claim that
	// is not theirs.
	post, reply = say("Un péage est injuste.", "Un péage est juste, car tout le monde paie.")
	mine = d.publish(ana, post, []map[string]any{{"ref": "s1", "text": "Un péage est injuste pour les habitants"}}).Claims["s1"]
	if got := object(reply).Claims["s0"]; got != mine {
		t.Errorf("answered %s, want %s", got, mine)
	}
	post, reply = say("Le centre est mort.", "Le centre est vivant le soir.")
	d.publish(ana, post, keep())
	early = object(reply).Claims["s0"]
	var me struct{ ID string }
	call(t, d.h, ben, "GET", "/api/v1/users/me", "", 200, &me)
	if got := read(early).Statement.CreatedBy; got != me.ID || len(d.feed(ana).Items[1].Claims) != 0 {
		t.Errorf("a claim its author left out is theirs: %s", got)
	}
}

func TestBreakdown(t *testing.T) {
	hs := handles("ana", "ben")
	ana, ben := hs[0], hs[1]
	d := newDiscussion(t, ana, map[string]any{"question": "Faut-il fermer le centre aux voitures ?", "answers": []string{"Il faut fermer le centre aux voitures"}})
	base := "/api/v1/debates/" + d.debate
	// One possible answer: this is what a post is about.
	post := d.post(ana, "Oui, parce que le bruit empêche de dormir. Les bus sont gratuits. Le tramway passe la nuit.", nil)
	p := d.proposals(ana, post)
	answer := p["s0"].ResultID
	if p["s0"].Payload.Text != "Il faut fermer le centre aux voitures" || answer == "" {
		t.Fatalf("claim answered = %+v", p["s0"])
	}
	path := "/api/v1/contributions/" + post + "/breakdown"
	for want, body := range map[string]string{
		"unknown_ref":    breakdownOf(keep("s9")),
		"claim_left_out": breakdownOf(keep("s1"), linkOf("FOR", "s0", "s2")),
		"not_in_debate":  breakdownOf(keep("s1"), linkOf("FOR", uuid.NewString(), "s1")),
	} {
		if code, got := status(t, d.h, ana, "POST", path, body); code != 422 || got != want {
			t.Errorf("want %s, got %d %s", want, code, got)
		}
	}
	// A claim reworded, one left out, one that is a claim of the debate already, and a link
	// that nothing announced.
	var bus idOnly
	call(t, d.h, ben, "POST", base+"/statements", js(map[string]any{"text": "Le bus ne coûte rien", "kind": "FACT", "language": "fr"}), 201, &bus)
	out := d.publish(ana, post, []map[string]any{
		{"ref": "s1", "text": "Le bruit des voitures empêche de dormir"},
		{"ref": "s2", "statement_id": bus.ID},
	}, linkOf("FOR", "s0", "s1"), linkOf("FOR", answer, "s2"), linkOf("FOR", answer, "s1", "s0"))
	if out.Claims["s2"] != bus.ID || len(out.Inferences) != 3 || out.Inferences[0] != out.Inferences[2] {
		t.Errorf("published = %+v", out)
	}
	for ref, want := range map[string]string{"s1": "EDITED", "s2": "ACCEPTED", "s3": "REJECTED"} {
		if got := d.proposals(ana, post)[ref].Status; got != want {
			t.Errorf("%s: %s, want %s", ref, got, want)
		}
	}
	// The same reason again, by someone else: the argument is already there.
	again := d.post(ben, "Oui. Le bruit des voitures empêche de dormir.", nil)
	if got := d.publish(ben, again, keep("s1"), linkOf("FOR", "s0", "s1")); got.Claims["s1"] != out.Claims["s1"] || got.Inferences[0] != out.Inferences[0] {
		t.Errorf("published again = %+v, want %+v", got, out)
	}
}

// A post that says the claim it answers is one of those who say it: whoever replies to it
// answers that claim, not one of its reasons.
func TestPostThatSaysTheAnswer(t *testing.T) {
	hs := handles("ana", "ben")
	ana, ben := hs[0], hs[1]
	d := newDiscussion(t, ana, map[string]any{"question": "Faut-il fermer le centre aux voitures ?", "answers": []string{"Il faut fermer le centre aux voitures"}})
	text := "On doit fermer le centre aux voitures, car la pollution dépasse les seuils."
	post := d.post(ana, text, nil)
	p := d.proposals(ana, post)
	answer := p["s0"].Payload.StatementID
	if s := p["s0"]; s.Status != "PENDING" || answer == "" || s.Payload.Quote != "On doit fermer le centre aux voitures" || p["i1"].Payload.ConclusionRef != "s0" {
		t.Fatalf("proposals = %+v", p)
	}
	if n := d.feed(ana).Items[0].Pending; n != 2 {
		t.Errorf("claims awaiting their author = %d", n)
	}
	to := map[string]string{"contribution_id": post}
	mainClaim := func(when string) {
		t.Helper()
		if s := d.proposals(ben, d.post(ben, "Je ne suis pas d’accord.", to))["s0"]; s.Status != "ACCEPTED" || s.ResultID != answer {
			t.Errorf("%s, a reply is about %+v", when, s)
		}
	}
	mainClaim("before its author decided")
	d.publish(ana, post, keep("s0", "s1"), linkOf("FOR", "s0", "s1"))
	mainClaim("after")
	items := d.feed(ana).Items
	if c := items[len(items)-1].Claims; len(c) != 2 || c[0].ID != answer {
		t.Errorf("claims of the post = %+v", c)
	}

	// Its author can say that it does not, or says something else there.
	other := d.post(ana, text, nil)
	if out := d.publish(ana, other, keep("s1"), linkOf("AGAINST", "s0", "s1")); out.Claims["s0"] != answer {
		t.Errorf("published = %+v", out)
	}
	if c := d.feed(ana).Items[0].Claims; len(c) != 1 || c[0].ID == answer {
		t.Errorf("claims of a post that does not say the answer = %+v", c)
	}
	third := d.post(ana, text, nil)
	out := d.publish(ana, third, []map[string]any{{"ref": "s0", "text": "On doit fermer le centre le samedi"}})
	if id := out.Claims["s0"]; id == "" || id == answer {
		t.Errorf("published = %+v", out)
	}
	reply := d.post(ben, "Non, les livraisons deviendraient impossibles.", to)
	if code, e := status(t, d.h, ben, "POST", "/api/v1/contributions/"+reply+"/breakdown", breakdownOf([]map[string]any{{"ref": "s0", "text": "Autre chose"}})); code != 422 || e != "not_yours" {
		t.Errorf("another wording for the claim of someone else: %d %s", code, e)
	}
}

func TestWhatCannotBeAnswered(t *testing.T) {
	hs := handles("ana", "ben", "mod")
	ana, ben, mod := hs[0], hs[1], hs[2]
	d := newDiscussion(t, ana, nil)
	other := newDiscussion(t, ana, nil)
	elsewhere := other.post(ana, "Il faut un tramway.", nil)
	hidden := d.post(ana, "Il faut fermer le centre.", nil)
	gone := d.post(ben, "Il faut un péage.", nil)
	d.s.Cfg.AdminHandles = []string{mod}
	var report idOnly
	call(t, d.h, ben, "POST", "/api/v1/reports", js(map[string]any{"target_type": "contribution", "target_id": hidden, "reason": "SPAM"}), 201, &report)
	call(t, d.h, mod, "POST", "/api/v1/moderation/reports/"+report.ID+"/actions", `{"action":"HIDE","reason":"hors sujet, vraiment"}`, 201, nil)
	call(t, d.h, ben, "DELETE", "/api/v1/users/me", "", 202, nil)
	for want, to := range map[string]map[string]string{
		"reply_to_nothing": {},
		"not_in_debate":    {"contribution_id": elsewhere},
		"not_answerable":   {"contribution_id": hidden},
	} {
		if _, got := status(t, d.h, ana, "POST", "/api/v1/debates/"+d.debate+"/contributions", js(map[string]any{"text": "Non.", "language": "fr", "reply_to": to})); got != want {
			t.Errorf("want %s, got %s", want, got)
		}
	}
	if _, got := status(t, d.h, ana, "POST", "/api/v1/debates/"+d.debate+"/contributions",
		js(map[string]any{"text": "Non.", "language": "fr", "reply_to": map[string]string{"contribution_id": gone}})); got != "not_answerable" {
		t.Errorf("answer to an erased post: %s", got)
	}
}

// The proposals of a post are public: they must not quote a private debate.
func TestPrivateClaimsStayPrivate(t *testing.T) {
	ana := handles("ana")[0]
	d := newDiscussion(t, ana, nil)
	var g groupView
	call(t, d.h, ana, "POST", "/api/v1/groups", `{"name":"Conseil","visibility":"PRIVATE"}`, 201, &g)
	secret := newDiscussion(t, ana, map[string]any{"group_id": g.ID, "visibility": "PRIVATE"})
	claim := "La zone tampon de Vauvert coûtera douze millions " + strings.ToLower(ana)
	call(t, d.h, ana, "POST", "/api/v1/debates/"+secret.debate+"/statements", js(map[string]any{"text": claim, "kind": "FACT", "language": "fr"}), 201, nil)
	for _, p := range d.proposals(ana, d.post(ana, claim+".", nil)) {
		if p.Payload.CandidateText != "" {
			t.Errorf("proposed from a private debate: %+v", p)
		}
	}
}

func TestClaimOfSeveralDebatesIsProposedOnce(t *testing.T) {
	ana := handles("ana")[0]
	claim := "Le viaduc de Morlange sera refait en 2031 " + strings.ToLower(ana)
	for range 2 {
		other := newDiscussion(t, ana, nil)
		call(t, other.h, ana, "POST", "/api/v1/debates/"+other.debate+"/statements", js(map[string]any{"text": claim, "kind": "FACT", "language": "fr"}), 201, nil)
	}
	d, found := newDiscussion(t, ana, nil), 0
	for _, p := range d.proposals(ana, d.post(ana, claim+".", nil)) {
		if p.Payload.CandidateText != "" {
			found++
		}
	}
	if found != 1 {
		t.Errorf("proposed %d times", found)
	}
}
