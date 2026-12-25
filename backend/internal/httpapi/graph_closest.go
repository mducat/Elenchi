package httpapi

import (
	api "elenchi/internal/apigen"
)

// keepClosest cuts a graph down to limit nodes. It keeps what is closest to the starts (the
// answers of the debate) or, without any, to the claims that no argument rests on. The starts
// take turns, so that one does not take the place of the others. An argument comes with its
// reasons and what it supports or not at all, and questions and sources only take the place that
// is left: half an argument, or a claim without the reasons given for it, would mislead.
func keepClosest(g *api.Graph, starts []string, limit int) {
	kind := map[string]api.GraphNodeType{}
	for _, n := range g.Nodes {
		kind[n.Id] = n.Type
	}
	parts := map[string][]string{}    // the claims of an argument
	incoming := map[string][]string{} // what bears on a claim or an argument
	around := map[string][]string{}   // the questions about an argument, the sources of a claim
	rests := map[string]bool{}        // the claims that arguments rest on
	var concluded []string
	for _, e := range g.Edges {
		switch e.Type {
		case api.GraphEdgeTypeHASPREMISE:
			parts[e.Target] = append(parts[e.Target], e.Source)
			rests[e.Source] = true
		case api.GraphEdgeTypeHASCONCLUSION:
			parts[e.Source] = append(parts[e.Source], e.Target)
			incoming[e.Target] = append(incoming[e.Target], e.Source)
			concluded = append(concluded, e.Target)
		case api.GraphEdgeTypeHASQC, api.GraphEdgeTypeCITES:
			around[e.Source] = append(around[e.Source], e.Target)
		case api.GraphEdgeTypeANSWERS: // reached from the question
		default:
			incoming[e.Target] = append(incoming[e.Target], e.Source)
		}
	}

	kept := map[string]bool{}
	var order []string
	keep := func(id string) {
		if kind[id] == "" || kept[id] {
			return
		}
		missing := []string{id}
		for _, p := range parts[id] {
			if !kept[p] {
				missing = append(missing, p)
			}
		}
		if len(kept)+len(missing) > limit {
			return
		}
		for _, m := range missing {
			if !kept[m] {
				kept[m] = true
				order = append(order, m)
			}
		}
	}
	// spread adds what bears on the nodes kept last, one for each in turn, then what bears on that.
	from := 0
	spread := func() {
		for from < len(order) && len(kept) < limit {
			level := order[from:]
			from = len(order)
			for i, more := 0, true; more; i++ {
				more = false
				for _, id := range level {
					if i < len(incoming[id]) {
						keep(incoming[id][i])
						more = true
					}
				}
			}
		}
	}

	for _, id := range starts {
		keep(id)
	}
	spread()
	for _, id := range concluded {
		if !rests[id] {
			keep(id)
		}
	}
	spread()
	for _, of := range []api.GraphNodeType{api.GraphNodeTypeINFERENCE, api.GraphNodeTypeSTATEMENT} {
		for _, n := range g.Nodes {
			if n.Type == of {
				keep(n.Id)
			}
		}
		spread()
	}
	for _, id := range order {
		for _, x := range around[id] {
			keep(x)
		}
	}

	nodes, edges := []api.GraphNode{}, []api.GraphEdge{}
	for _, n := range g.Nodes {
		if kept[n.Id] {
			nodes = append(nodes, n)
		}
	}
	for _, e := range g.Edges {
		if kept[e.Source] && kept[e.Target] {
			edges = append(edges, e)
		}
	}
	g.Truncated = len(nodes) < len(g.Nodes)
	g.Nodes, g.Edges = nodes, edges
}
