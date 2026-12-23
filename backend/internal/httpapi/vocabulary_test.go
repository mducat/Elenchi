package httpapi

import (
	"context"
	"io"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"elenchi/analysis/concept"
	"elenchi/analysis/match"
	"elenchi/internal/config"
	"elenchi/internal/db"
	"elenchi/internal/pg"
	"elenchi/internal/pipeline"
	"elenchi/internal/queue"
	"elenchi/internal/vocabulary"
)

type termView struct {
	Key    string
	Kind   string
	Labels []struct {
		ID     string
		Text   string
		Shared bool
	}
}

func TestSharedVocabularyIsTheShippedOne(t *testing.T) {
	s, _ := platformServer(t, nil)
	ctx := context.Background()
	for range 2 { // idempotent
		if err := vocabulary.Sync(ctx, s.Store); err != nil {
			t.Fatal(err)
		}
	}
	terms, err := vocabulary.List(ctx, s.Store.Q, uuid.New())
	if err != nil {
		t.Fatal(err)
	}
	stored, err := vocabulary.Graph(terms)
	if err != nil {
		t.Fatal(err)
	}
	shipped, _ := concept.French()
	labels := func(g *concept.Graph) map[string]string {
		m := map[string]string{}
		g.Labels(func(l, id string) { m[id] += "|" + l })
		return m
	}
	links := 0
	for _, c := range shipped.Dictionary().Concepts {
		got := stored.Concept(c.ID)
		if got == nil || got.Definition != c.Definition {
			t.Errorf("%s: definition not stored", c.ID)
			continue
		}
		for k, targets := range c.Links {
			links += len(targets)
			for _, target := range targets {
				if !slices.Contains(got.Links[k], target) {
					t.Errorf("%s: link %s to %s not stored", c.ID, k, target)
				}
			}
		}
	}
	if links == 0 {
		t.Error("no link from the definitions")
	}
	a, b := labels(stored), labels(shipped)
	if len(a) != len(b) {
		t.Fatalf("%d terms stored, %d shipped", len(a), len(b))
	}
	for id, l := range b {
		if a[id] != l {
			t.Errorf("%s: stored %q, shipped %q", id, a[id], l)
		}
	}
	if stored.Relate("centre-ville", "ville") != concept.Narrower {
		t.Error("links are not stored")
	}
}

func TestDebateVocabulary(t *testing.T) {
	hs := handles("ana", "ben")
	ana, ben := hs[0], hs[1]
	s, h := platformServer(t, nil)
	ctx := context.Background()
	if err := vocabulary.Sync(ctx, s.Store); err != nil {
		t.Fatal(err)
	}
	var d, other idOnly
	call(t, h, ana, "POST", "/api/v1/debates", `{"title":"Voc","question":"Faut-il fermer le centre ?","kind":"DELIBERATION","language":"fr"}`, 201, &d)
	call(t, h, ana, "POST", "/api/v1/debates", `{"title":"Voc 2","question":"Et ailleurs ?","kind":"DELIBERATION","language":"fr"}`, 201, &other)
	path := "/api/v1/debates/" + d.ID + "/vocabulary"
	compare := func(debate, a, b string) match.Verdict {
		t.Helper()
		an, err := vocabulary.Analyzer(ctx, s.Store.Q, uuid.MustParse(debate))
		if err != nil {
			t.Fatal(err)
		}
		return an.Compare(a, b).Verdict
	}

	var syn, part termView
	call(t, h, ana, "POST", path, `{"label":"tuture","relation":"SAME_AS","target":"voiture"}`, 201, &syn)
	call(t, h, ana, "POST", path, `{"label":"calmer","relation":"SAME_AS","target":"diminuer"}`, 201, nil)
	call(t, h, ana, "POST", path, `{"label":"Vieux-Port","relation":"PART_OF","target":"ville","place":true}`, 201, &part)
	if syn.Key != "voiture" || part.Kind != "CONCEPT" {
		t.Fatalf("unexpected terms: %+v %+v", syn, part)
	}
	const cars, tut = "Interdire les voitures réduit le trafic", "Interdire les tutures calme le trafic"
	if v := compare(d.ID, cars, tut); v != match.Same {
		t.Errorf("with the debate's words: %s, want same", v)
	}
	if v := compare(other.ID, cars, tut); v.Linked() {
		t.Errorf("another debate knows the words: %s", v)
	}
	if v := compare(d.ID, "Interdire les voitures au Vieux-Port", "Interdire les autos en ville"); v != match.Refines {
		t.Errorf("part of the city: %s, want refines", v)
	}

	for body, want := range map[string]string{
		`{"label":"Tuture","relation":"SAME_AS","target":"camion"}`:    "already_exists",
		`{"label":"auto","relation":"SAME_AS","target":"voiture"}`:     "already_exists",
		`{"label":"machin","relation":"SAME_AS","target":"inconnu"}`:   "unknown_term",
		`{"label":"machin","relation":"PART_OF"}`:                      "unknown_term",
		`{"label":"machin","relation":"BROADER","target":"interdire"}`: "not_a_concept",
		`{"label":"  ","relation":"NEW"}`:                              "invalid_label",
	} {
		if _, code := status(t, h, ana, "POST", path, body); code != want {
			t.Errorf("%s: %q, want %q", body, code, want)
		}
	}

	var id string
	for _, l := range syn.Labels {
		if l.Text == "tuture" {
			id = l.ID
		}
	}
	if code, _ := status(t, h, ben, "DELETE", path+"/"+id, ""); code != 403 {
		t.Errorf("someone else removes the word: %d", code)
	}
	if code, _ := status(t, h, ana, "DELETE", path+"/"+syn.Labels[0].ID, ""); code != 404 {
		t.Errorf("a shared word is removed: %d", code)
	}
	call(t, h, ana, "DELETE", path+"/"+id, "", 204, nil)
	if v := compare(d.ID, cars, "Interdire les tutures réduit le trafic"); v.Linked() {
		t.Errorf("the word is still known: %s", v)
	}
	// A new version of the common dictionary leaves the debate's words alone.
	if err := vocabulary.Sync(ctx, s.Store); err != nil {
		t.Fatal(err)
	}
	if v := compare(d.ID, "Interdire les voitures freine le trafic", cars); v != match.Same {
		t.Errorf("after a sync: %s, want same", v)
	}
}

// A post restating a claim in other words is proposed as a duplicate, its contrary is not.
func TestExtractionFindsRestatedClaims(t *testing.T) {
	user := handles("lea")[0]
	s, h := platformServer(t, func(c *config.Config) { c.ExtractionEnabled = true })
	ctx := context.Background()
	if err := vocabulary.Sync(ctx, s.Store); err != nil {
		t.Fatal(err)
	}
	var d idOnly
	call(t, h, user, "POST", "/api/v1/debates", `{"title":"Centre","question":"Faut-il fermer le centre ?","kind":"DELIBERATION","language":"fr"}`, 201, &d)
	id := map[string]string{}
	for _, text := range []string{"Interdire les autos en ville fait disparaître la majorité de la circulation", "Le péage urbain augmente le trafic"} {
		var st idOnly
		call(t, h, user, "POST", "/api/v1/debates/"+d.ID+"/statements", `{"text":"`+text+`","kind":"FACT","language":"fr"}`, 201, &st)
		id[text] = st.ID
	}
	var posted struct {
		ID    string `json:"contribution_id"`
		JobID string `json:"job_id"`
	}
	call(t, h, user, "POST", "/api/v1/debates/"+d.ID+"/contributions",
		`{"text":"Fermer le centre aux voitures supprime l’essentiel de ce trafic. Le péage urbain réduit le trafic.","language":"fr","extraction_consent":true}`, 202, &posted)
	job, err := s.Store.Q.GetJob(ctx, uuid.MustParse(posted.JobID))
	if err != nil {
		t.Fatal(err)
	}
	e := &pipeline.Extractor{Store: s.Store, Enabled: true, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	if _, err := e.Handle(ctx, db.Job{ID: job.ID, Payload: job.Payload, CreatedBy: pg.UUID(job.CreatedBy.UUID), Kind: queue.KindExtraction}); err != nil {
		t.Fatal(err)
	}
	var found []string
	var objections []db.Suggestion
	rows, err := s.Store.Q.ListSuggestionsByContribution(ctx, uuid.MustParse(posted.ID))
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if r.Kind == db.SuggestionKindRELATION {
			objections = append(objections, r)
		}
		if r.Kind == db.SuggestionKindDUPLICATE {
			found = append(found, string(r.Payload))
		}
	}
	all := strings.Join(found, "\n")
	if !strings.Contains(all, id["Interdire les autos en ville fait disparaître la majorité de la circulation"]) || !strings.Contains(all, "fait partie de") {
		t.Errorf("the restated claim is not proposed: %s", all)
	}
	if strings.Contains(all, id["Le péage urbain augmente le trafic"]) {
		t.Errorf("the contrary is proposed as a duplicate: %s", all)
	}
	if len(objections) != 1 || !strings.Contains(string(objections[0].Payload), id["Le péage urbain augmente le trafic"]) {
		t.Fatalf("the contrary is not proposed as an objection: %+v", objections)
	}
	accept := func(id uuid.UUID) string { return "/api/v1/suggestions/" + id.String() + "/review" }
	if _, code := status(t, h, user, "POST", accept(objections[0].ID), `{"decision":"ACCEPT"}`); code != "dependency_not_accepted" {
		t.Errorf("objection accepted before its claim: %q", code)
	}
	for _, r := range rows {
		if r.Kind == db.SuggestionKindSPAN {
			call(t, h, user, "POST", accept(r.ID), `{"decision":"ACCEPT"}`, 200, nil)
		}
	}
	call(t, h, user, "POST", accept(objections[0].ID), `{"decision":"ACCEPT"}`, 200, nil)
	conflicts, err := s.Store.Q.ListDebateConflicts(ctx, db.ListDebateConflictsParams{DebateID: uuid.MustParse(d.ID), Limit: 10})
	if err != nil || len(conflicts) != 1 || conflicts[0].TargetStatementID.UUID.String() != id["Le péage urbain augmente le trafic"] {
		t.Errorf("conflicts = %+v, %v", conflicts, err)
	}
}

func TestVocabularyGraph(t *testing.T) {
	hs := handles("ivo", "joy")
	ivo, joy := hs[0], hs[1]
	s, h := platformServer(t, nil)
	ctx := context.Background()
	if err := vocabulary.Sync(ctx, s.Store); err != nil {
		t.Fatal(err)
	}
	type graph struct {
		Nodes []struct {
			termView
			Place bool
		}
		Edges []vocabularyEdge
	}
	read := func(query string) (graph, map[vocabularyEdge]int, map[string]int) {
		t.Helper()
		var g graph
		call(t, h, joy, "GET", "/api/v1/vocabulary/graph"+query, "", 200, &g)
		edges, nodes := map[vocabularyEdge]int{}, map[string]int{}
		for i, n := range g.Nodes {
			nodes[n.Key] = i
		}
		for _, e := range g.Edges {
			edges[e]++
			_, from := nodes[e.Source]
			_, to := nodes[e.Target]
			if !from || !to || edges[e] > 1 {
				t.Errorf("dangling or repeated link: %+v", e)
			}
		}
		return g, edges, nodes
	}

	shared, edges, nodes := read("")
	if !shared.Nodes[nodes["ville"]].Place || shared.Nodes[nodes["voiture"]].Place {
		t.Error("places are not told apart")
	}
	for _, want := range []vocabularyEdge{
		{"voiture", "vehicule", "BROADER", true},
		{"centre-ville", "ville", "PART_OF", true},
	} {
		if edges[want] != 1 {
			t.Errorf("missing link %+v", want)
		}
	}
	opposite := 0
	for e := range edges {
		if e.Type == vocabulary.LinkOpposite && !e.Directed {
			opposite++
		}
	}
	if opposite == 0 {
		t.Error("no action has a contrary")
	}

	var d idOnly
	call(t, h, ivo, "POST", "/api/v1/debates", `{"title":"Voc","question":"Faut-il fermer le centre ?","kind":"DELIBERATION","language":"fr"}`, 201, &d)
	var tram termView
	call(t, h, ivo, "POST", "/api/v1/debates/"+d.ID+"/vocabulary", `{"label":"tramounet","relation":"BROADER","target":"vehicule"}`, 201, &tram)
	_, edges, nodes = read("?debate_id=" + d.ID)
	if edges[vocabularyEdge{tram.Key, "vehicule", "BROADER", true}] != 1 {
		t.Error("the debate's word is not linked")
	}
	if len(nodes) != len(shared.Nodes)+1 {
		t.Errorf("%d nodes, want %d", len(nodes), len(shared.Nodes)+1)
	}
	_, _, nodes = read("")
	if _, leaked := nodes[tram.Key]; leaked {
		t.Error("the debate's word shows in the common dictionary")
	}

	var group, private idOnly
	call(t, h, ivo, "POST", "/api/v1/groups", `{"name":"Voc"}`, 201, &group)
	call(t, h, ivo, "POST", "/api/v1/debates", `{"title":"Voc","question":"Secret ?","kind":"DELIBERATION","language":"fr","visibility":"PRIVATE","group_id":"`+group.ID+`"}`, 201, &private)
	if code, _ := status(t, h, joy, "GET", "/api/v1/vocabulary/graph?debate_id="+private.ID, ""); code != 404 {
		t.Errorf("words of a private debate: %d, want 404", code)
	}
}

type vocabularyEdge struct {
	Source, Target, Type string
	Directed             bool
}
