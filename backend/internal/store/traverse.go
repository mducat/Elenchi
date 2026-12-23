package store

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/google/uuid"
)

// Graph traversals the product needs (§11: impact of a claim, what it rests on, attack
// chains, neighbourhoods), each written twice — recursive SQL on the relational tables
// and Cypher on the AGE projection — so ADR-006 can be decided on measurements
// (cmd/graphbench). Both return the ids of the nodes reached, sorted, without the start.

type Traversal string

const (
	// Downstream: statements that rest on the start statement through chains of
	// premise → inference → conclusion ("what falls if this falls").
	Downstream Traversal = "downstream"
	// Upstream: statements the start statement rests on.
	Upstream Traversal = "upstream"
	// Attackers: nodes attacking the start node, directly or through attack chains (≤ 6).
	Attackers Traversal = "attackers"
	// Neighbourhood: nodes within two links in any direction (what a card shows around a node).
	Neighbourhood Traversal = "neighbourhood"
)

var Traversals = []Traversal{Downstream, Upstream, Attackers, Neighbourhood}

// MaxSupportDepth bounds support chains (argument trees are rarely deeper than a dozen levels).
const MaxSupportDepth = 24

const notRejected = `NOT IN ('REJECTED', 'RETRACTED')`

var sqlTraversal = map[Traversal]string{
	Downstream: `
WITH RECURSIVE down(id, depth) AS (
  SELECT i.conclusion_id, 1 FROM inference_premise p JOIN inference i ON i.id = p.inference_id
  WHERE p.statement_id = $1 AND i.debate_id = $2 AND i.review_status ` + notRejected + `
  UNION
  SELECT i.conclusion_id, d.depth + 1 FROM down d
  JOIN inference_premise p ON p.statement_id = d.id
  JOIN inference i ON i.id = p.inference_id AND i.debate_id = $2 AND i.review_status ` + notRejected + `
  WHERE d.depth < ` + fmt.Sprint(MaxSupportDepth) + `
) SELECT DISTINCT id::text FROM down WHERE id <> $1`,
	Upstream: `
WITH RECURSIVE up(id, depth) AS (
  SELECT p.statement_id, 1 FROM inference i JOIN inference_premise p ON p.inference_id = i.id
  WHERE i.conclusion_id = $1 AND i.debate_id = $2 AND i.review_status ` + notRejected + `
  UNION
  SELECT p.statement_id, u.depth + 1 FROM up u
  JOIN inference i ON i.conclusion_id = u.id AND i.debate_id = $2 AND i.review_status ` + notRejected + `
  JOIN inference_premise p ON p.inference_id = i.id
  WHERE u.depth < ` + fmt.Sprint(MaxSupportDepth) + `
) SELECT DISTINCT id::text FROM up WHERE id <> $1`,
	Attackers: `
WITH RECURSIVE live AS (
  SELECT COALESCE(source_inference_id, source_statement_id) AS src, COALESCE(target_inference_id, target_statement_id) AS dst
  FROM conflict c WHERE c.debate_id = $2 AND c.review_status ` + notRejected + `
    AND (c.source_inference_id IS NULL OR EXISTS (SELECT 1 FROM inference i WHERE i.id = c.source_inference_id AND i.review_status ` + notRejected + `))
    AND (c.target_inference_id IS NULL OR EXISTS (SELECT 1 FROM inference i WHERE i.id = c.target_inference_id AND i.review_status ` + notRejected + `))
), att(id, depth) AS (
  SELECT src, 1 FROM live WHERE dst = $1
  UNION
  SELECT l.src, a.depth + 1 FROM att a JOIN live l ON l.dst = a.id WHERE a.depth < 6
) SELECT DISTINCT id::text FROM att WHERE id <> $1`,
	Neighbourhood: `
WITH RECURSIVE edges AS (
  SELECT p.statement_id AS a, p.inference_id AS b FROM inference_premise p JOIN inference i ON i.id = p.inference_id
    WHERE i.debate_id = $2 AND i.review_status ` + notRejected + `
  UNION ALL SELECT i.id, i.conclusion_id FROM inference i WHERE i.debate_id = $2 AND i.review_status ` + notRejected + `
  UNION ALL SELECT COALESCE(c.source_inference_id, c.source_statement_id), COALESCE(c.target_inference_id, c.target_statement_id)
    FROM conflict c WHERE c.debate_id = $2 AND c.review_status ` + notRejected + `
), und AS (SELECT a, b FROM edges UNION ALL SELECT b, a FROM edges),
near(id, depth) AS (
  SELECT b, 1 FROM und WHERE a = $1
  UNION
  SELECT u.b, n.depth + 1 FROM near n JOIN und u ON u.a = n.id WHERE n.depth < 2
) SELECT DISTINCT id::text FROM near WHERE id <> $1`,
}

var cypherTraversal = map[Traversal]string{
	Downstream:    `MATCH (s:Statement {id: $id, debate_id: $debate})-[:SUPPORTS*1..` + fmt.Sprint(2*MaxSupportDepth) + `]->(t:Statement) RETURN DISTINCT t.id`,
	Upstream:      `MATCH (t:Statement)-[:SUPPORTS*1..` + fmt.Sprint(2*MaxSupportDepth) + `]->(s:Statement {id: $id, debate_id: $debate}) RETURN DISTINCT t.id`,
	Attackers:     `MATCH (x)-[:ATTACKS*1..6]->(t {id: $id, debate_id: $debate}) RETURN DISTINCT x.id`,
	Neighbourhood: `MATCH (n {id: $id, debate_id: $debate})-[*1..2]-(m) RETURN DISTINCT m.id`,
}

func sortedWithout(ids []string, start string) []string {
	out := ids[:0]
	seen := map[string]bool{}
	for _, id := range ids {
		if id != start && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	sort.Strings(out)
	return out
}

// TraverseSQL runs a traversal with recursive SQL on the source-of-truth tables.
func (s *Store) TraverseSQL(ctx context.Context, t Traversal, debate, start uuid.UUID) ([]string, error) {
	rows, err := s.Pool.Query(ctx, sqlTraversal[t], start, debate)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return sortedWithout(ids, start.String()), rows.Err()
}

// TraverseAGE runs the same traversal in Cypher on the AGE projection. The store must
// have been opened with AGE loaded (store.Open(…, true)).
func (s *Store) TraverseAGE(ctx context.Context, t Traversal, debate, start uuid.UUID) ([]string, error) {
	params, _ := json.Marshal(map[string]any{"id": start.String(), "debate": debate.String()})
	q := fmt.Sprintf(`SELECT v::text FROM ag_catalog.cypher('%s', $$ %s $$, $1) AS (v ag_catalog.agtype)`, Graph, cypherTraversal[t])
	rows, err := s.Pool.Query(ctx, q, string(params))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		ids = append(ids, strings.Trim(v, `"`))
	}
	return sortedWithout(ids, start.String()), rows.Err()
}
