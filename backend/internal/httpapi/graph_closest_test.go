package httpapi

import (
	"fmt"
	"testing"

	api "elenchi/internal/apigen"
)

// crowd is a debate with two answers. The first has many arguments of two reasons each, with four
// questions; the second has one, given last and contested. Many claims are linked to nothing.
func crowd(arguments int) *api.Graph {
	g := &api.Graph{}
	node := func(kind api.GraphNodeType, id string) string {
		g.Nodes = append(g.Nodes, api.GraphNode{Id: id, Type: kind})
		return id
	}
	edge := func(kind api.GraphEdgeType, from, to string) {
		g.Edges = append(g.Edges, api.GraphEdge{Id: from + ">" + to, Source: from, Target: to, Type: kind})
	}
	argue := func(id, to string) {
		for _, p := range []string{"-a", "-b"} {
			node(api.GraphNodeTypeSTATEMENT, id+p)
		}
		node(api.GraphNodeTypeINFERENCE, id)
		edge(api.GraphEdgeTypeHASCONCLUSION, id, to)
		edge(api.GraphEdgeTypeHASPREMISE, id+"-a", id)
		edge(api.GraphEdgeTypeHASPREMISE, id+"-b", id)
		for q := range 4 {
			edge(api.GraphEdgeTypeHASQC, id, node(api.GraphNodeTypeCRITICALQUESTION, fmt.Sprintf("%s-q%d", id, q)))
		}
		g.TotalArguments++
	}
	node(api.GraphNodeTypeSTATEMENT, "yes")
	node(api.GraphNodeTypeSTATEMENT, "no")
	for i := range arguments {
		node(api.GraphNodeTypeSTATEMENT, fmt.Sprintf("loose%d", i))
	}
	for i := range arguments {
		argue(fmt.Sprintf("arg%d", i), "yes")
	}
	argue("last", "no")
	edge(api.GraphEdgeTypeUNDERCUT, node(api.GraphNodeTypeSTATEMENT, "objection"), "last")
	return g
}

func TestKeepClosest(t *testing.T) {
	for _, starts := range [][]string{{"yes", "no"}, nil} {
		for _, limit := range []int{1, 2, 40, 300, 700} {
			g := crowd(100) // 303 claims of arguments, answers included, 101 arguments and 1 objection
			all := len(g.Nodes)
			keepClosest(g, starts, limit)
			have, count := map[string]bool{}, map[api.GraphNodeType]int{}
			for _, n := range g.Nodes {
				have[n.Id] = true
				count[n.Type]++
			}
			name := fmt.Sprintf("limit %d, starts %v: %v", limit, starts, count)
			if len(g.Nodes) > limit || len(g.Nodes) < limit-2 || !g.Truncated || g.TotalArguments != 101 || all <= limit {
				t.Errorf("%s: %d nodes of %d, truncated %v, %d arguments", name, len(g.Nodes), all, g.Truncated, g.TotalArguments)
			}
			ends := map[string]int{}
			for _, e := range g.Edges {
				if !have[e.Source] || !have[e.Target] {
					t.Errorf("%s: %s hangs", name, e.Id)
				}
				if e.Type == api.GraphEdgeTypeHASPREMISE {
					ends[e.Target]++
				} else if e.Type == api.GraphEdgeTypeHASCONCLUSION {
					ends[e.Source]++
				}
			}
			for _, n := range g.Nodes {
				if n.Type == api.GraphNodeTypeINFERENCE && ends[n.Id] != 3 {
					t.Errorf("%s: %s has %d of its 3 claims", name, n.Id, ends[n.Id])
				}
			}
			if limit >= 40 && (!have["last"] || !have["objection"]) {
				t.Errorf("%s: the second answer lost its argument or the objection to it", name)
			}
			if limit < 404 && count[api.GraphNodeTypeCRITICALQUESTION] > 0 {
				t.Errorf("%s: questions took the place of claims", name)
			}
			if limit == 700 && (count[api.GraphNodeTypeINFERENCE] != 101 || count[api.GraphNodeTypeCRITICALQUESTION] == 0) {
				t.Errorf("%s: want every argument, then questions", name)
			}
		}
	}
}

func TestGraphParameters(t *testing.T) {
	who := handles("ana")[0]
	_, h := platformServer(t, nil)
	var d, reason, claim, arg idOnly
	call(t, h, who, "POST", "/api/v1/debates", `{"title":"Lanes","question":"Should we build lanes?","kind":"DELIBERATION","language":"en"}`, 201, &d)
	base := "/api/v1/debates/" + d.ID
	call(t, h, who, "POST", base+"/statements", `{"text":"Lanes reduce injuries","kind":"FACT","language":"en"}`, 201, &reason)
	call(t, h, who, "POST", base+"/statements", `{"text":"We should build lanes","kind":"NORM","language":"en"}`, 201, &claim)
	call(t, h, who, "POST", base+"/inferences", fmt.Sprintf(`{"scheme":"consequences","premise_ids":[%q],"conclusion_id":%q}`, reason.ID, claim.ID), 201, &arg)
	for query, want := range map[string]struct {
		claims, arguments, questions int
		truncated                    bool
	}{
		"":                            {2, 1, 4, false},
		"?unanswered_questions=false": {2, 1, 0, false},
		"?max_nodes=4":                {2, 1, 1, true},
		"?max_nodes=3":                {2, 1, 0, true},
		"?max_nodes=2":                {2, 0, 0, true},
		"?max_nodes=20000":            {2, 1, 4, false},
	} {
		var g api.Graph
		call(t, h, who, "GET", base+"/graph"+query, "", 200, &g)
		count := map[api.GraphNodeType]int{}
		for _, n := range g.Nodes {
			count[n.Type]++
			if n.Type == api.GraphNodeTypeINFERENCE && (n.OpenQuestions == nil || *n.OpenQuestions != 4) {
				t.Errorf("%q: open questions %v, want 4", query, n.OpenQuestions)
			}
		}
		if count[api.GraphNodeTypeSTATEMENT] != want.claims || count[api.GraphNodeTypeINFERENCE] != want.arguments ||
			count[api.GraphNodeTypeCRITICALQUESTION] != want.questions || g.Truncated != want.truncated || g.TotalArguments != 1 {
			t.Errorf("%q: %v, truncated %v, total %d", query, count, g.Truncated, g.TotalArguments)
		}
	}
}
