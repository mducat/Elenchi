package httpapi

import (
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"elenchi/internal/config"
)

func TestPremiseScheme(t *testing.T) {
	hs := handles("author", "reader", "reviewer")
	author, reader, reviewer := hs[0], hs[1], hs[2]
	s, h := platformServer(t, func(c *config.Config) {
		c.ReviewPolicy, c.AdminHandles = "reviewers", []string{reviewer}
	})
	d, concl, inf := newArgument(t, h, author)
	set := func(who, statement, scheme string) (int, string) {
		t.Helper()
		return status(t, h, who, "POST", "/api/v1/inferences/"+inf+"/premises/"+statement, `{"scheme":"`+scheme+`"}`)
	}
	// The premises of the argument in order, each with its own type.
	type premise struct{ id, own string }
	premises := func() (out []premise) {
		t.Helper()
		var g struct {
			Nodes []struct {
				ID, Label string
				CreatedBy string `json:"created_by"`
			}
			Edges []struct{ Source, Target, Type, Scheme string }
		}
		call(t, h, reader, "GET", "/api/v1/debates/"+d+"/graph", "", 200, &g)
		var me idOnly
		call(t, h, author, "GET", "/api/v1/users/me", "", 200, &me)
		for _, n := range g.Nodes {
			if n.ID == inf && (n.Label != "causal_reasoning" || n.CreatedBy != me.ID) {
				t.Fatalf("argument: %+v, proposed by %s", n, me.ID)
			}
		}
		for _, e := range g.Edges {
			if e.Type == "HAS_PREMISE" && e.Target == inf {
				out = append(out, premise{e.Source, e.Scheme})
			}
		}
		return out
	}
	hash := func() string {
		t.Helper()
		var sum struct {
			Hash string `json:"snapshot_hash"`
		}
		call(t, h, reader, "GET", "/api/v1/debates/"+d+"/summary", "", 200, &sum)
		return sum.Hash
	}

	first, second := premises()[0], premises()[1]
	if first.own != "" || second.own != "" {
		t.Fatalf("a premise follows its argument at first: %+v %+v", first, second)
	}
	before := hash()
	if code, e := set(author, first.id, "sign"); code != 204 {
		t.Fatalf("by the author: %d %s", code, e)
	}
	if got := premises(); got[0].own != "sign" || got[1].own != "" {
		t.Fatalf("one premise changed: %+v", got)
	}
	if hash() != before {
		t.Error("what is computed must not depend on how a premise is read")
	}

	for _, c := range []struct {
		who, statement, scheme string
		code                   int
		err                    string
	}{
		{"", first.id, "analogy", 401, "unauthenticated"},
		{reader, first.id, "analogy", 403, "review_not_allowed"},
		{author, first.id, "nonsense", 422, "unknown_scheme"},
		{author, concl, "analogy", 404, "not_found"},
	} {
		if code, e := set(c.who, c.statement, c.scheme); code != c.code || e != c.err {
			t.Errorf("%+v: %d %s", c, code, e)
		}
	}

	// A new wording keeps the type, and stands for the premise.
	var reworded idOnly
	call(t, h, author, "POST", "/api/v1/statements/"+first.id+"/revisions", `{"text":"Emissions fell a year after the measure","reason":"when"}`, 201, &reworded)
	if got := premises(); got[0] != (premise{reworded.ID, "sign"}) {
		t.Fatalf("after a rewording: %+v", got)
	}
	changes, stop := s.Live.Subscribe(uuid.MustParse(d))
	defer stop()
	told := false
	for end := time.Now().Add(10 * time.Second); !told && time.Now().Before(end); { // the listener may still be starting
		if code, e := set(reviewer, reworded.ID, "analogy"); code != 204 {
			t.Fatalf("by a reviewer: %d %s", code, e)
		}
		select {
		case c := <-changes:
			told = slices.Contains(c.What, "inference_premise")
		case <-time.After(300 * time.Millisecond):
		}
	}
	if got := premises(); !told || got[0].own != "analogy" {
		t.Fatalf("a reviewer's change: %+v, announced: %v", got, told)
	}

	want := map[string]string{urn(reworded.ID): "elenchi:scheme/analogy"}
	exported := map[string]string{}
	var aif struct {
		Edges []struct {
			FromID, ToID string
			Elenchi      struct{ Scheme string }
		}
	}
	call(t, h, reader, "GET", "/api/v1/debates/"+d+"/export?format=aif", "", 200, &aif)
	for _, e := range aif.Edges {
		if e.Elenchi.Scheme != "" && e.ToID == inf {
			exported[urn(e.FromID)] = "elenchi:scheme/" + e.Elenchi.Scheme
		}
	}
	if !maps.Equal(exported, want) {
		t.Errorf("AIF: %v, want %v", exported, want)
	}
	clear(exported)
	var ld struct {
		Graph []struct {
			ID  string `json:"@id"`
			Own []struct {
				Premise struct {
					ID string `json:"@id"`
				} `json:"aif:Premise"`
				Fulfils string `json:"aif:fulfils"`
			} `json:"elenchi:premiseSchemes"`
		} `json:"@graph"`
	}
	call(t, h, reader, "GET", "/api/v1/debates/"+d+"/export?format=jsonld", "", 200, &ld)
	for _, n := range ld.Graph {
		for _, own := range n.Own {
			if n.ID == urn(inf) {
				exported[own.Premise.ID] = own.Fulfils
			}
		}
	}
	if !maps.Equal(exported, want) {
		t.Errorf("JSON-LD: %v, want %v", exported, want)
	}

	if code, e := set(author, reworded.ID, "causal_reasoning"); code != 204 {
		t.Fatalf("back to the type of the argument: %d %s", code, e)
	}
	if got := premises(); got[0].own != "" {
		t.Fatalf("it follows its argument again: %+v", got)
	}
}
