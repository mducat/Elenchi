package store

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"elenchi/internal/snapshot"
)

// The Apache AGE projection of the argument graph (§3.3 Storage, ADR-006).
//
// Relational tables stay the source of truth; the graph `elenchi` is a disposable,
// rebuildable copy (App. E #11), refreshed by the worker when a debate changes. The graph
// is not named after the application: see migration 0003 for why. Vertices
// carry ids and enums only — never text — so nothing hidden by moderation can leak
// through it. Model:
//
//	(:Statement {id, debate_id, kind, status})
//	(:Inference {id, debate_id, scheme, status})
//	(:Statement)-[:SUPPORTS {role:'premise'}]->(:Inference)-[:SUPPORTS {role:'conclusion'}]->(:Statement)
//	(x)-[:ATTACKS {id, kind, status}]->(y)            x, y: Statement or Inference
//
// Support edges share one label because AGE (1.5) has no label alternation in
// variable-length patterns: `-[:SUPPORTS*]->` follows support chains, `-[:ATTACKS*]->`
// attack chains. Rejected inferences and conflicts are not projected.

// Graph is the AGE graph name (also the name of the schema AGE creates for it).
const Graph = "argument_graph"

// cypher runs a Cypher statement with its parameters bound as one agtype map ($1).
func cypher(ctx context.Context, tx pgx.Tx, query string, params map[string]any) error {
	b, err := json.Marshal(params)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, fmt.Sprintf(`SELECT * FROM ag_catalog.cypher('%s', $$ %s $$, $1) AS (v ag_catalog.agtype)`, Graph, query), string(b))
	return err
}

// EnsureAGESchema creates the graph, its labels and the property indexes used by
// lookups by id. Idempotent; requires the AGE extension (migration 0003).
func EnsureAGESchema(ctx context.Context, s *Store) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM ag_catalog.ag_graph WHERE name = $1)`, Graph).Scan(&exists); err != nil {
			return fmt.Errorf("apache AGE is not installed in this database: %w", err)
		}
		if !exists {
			if _, err := tx.Exec(ctx, `SELECT ag_catalog.create_graph($1)`, Graph); err != nil {
				return err
			}
		}
		for _, l := range []struct{ name, kind string }{{"Statement", "v"}, {"Inference", "v"}, {"SUPPORTS", "e"}, {"ATTACKS", "e"}} {
			var has bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM ag_catalog.ag_label l JOIN ag_catalog.ag_graph g ON g.graphid = l.graph
				WHERE g.name = $1 AND l.name = $2)`, Graph, l.name).Scan(&has); err != nil {
				return err
			}
			if !has {
				fn := "create_vlabel"
				if l.kind == "e" {
					fn = "create_elabel"
				}
				if _, err := tx.Exec(ctx, fmt.Sprintf(`SELECT ag_catalog.%s($1, $2)`, fn), Graph, l.name); err != nil {
					return err
				}
			}
		}
		// Containment indexes serve MATCH (n:Label {id: …}); edge-endpoint indexes serve expansion.
		for _, stmt := range []string{
			`CREATE INDEX IF NOT EXISTS statement_props_idx ON %s."Statement" USING gin (properties)`,
			`CREATE INDEX IF NOT EXISTS inference_props_idx ON %s."Inference" USING gin (properties)`,
			`CREATE INDEX IF NOT EXISTS supports_start_idx ON %s."SUPPORTS" (start_id)`,
			`CREATE INDEX IF NOT EXISTS supports_end_idx ON %s."SUPPORTS" (end_id)`,
			`CREATE INDEX IF NOT EXISTS attacks_start_idx ON %s."ATTACKS" (start_id)`,
			`CREATE INDEX IF NOT EXISTS attacks_end_idx ON %s."ATTACKS" (end_id)`,
		} {
			if _, err := tx.Exec(ctx, fmt.Sprintf(stmt, Graph)); err != nil {
				return err
			}
		}
		return nil
	})
}

// ProjectionResult describes one rebuild.
type ProjectionResult struct {
	Hash     string
	Nodes    int
	Edges    int
	Duration time.Duration
	Skipped  bool // the projection already matched the snapshot
}

// ProjectToAGE rebuilds one debate's projection from a snapshot, unless the recorded
// projection was built from the same snapshot content.
func ProjectToAGE(ctx context.Context, s *Store, snap *snapshot.Snapshot) (ProjectionResult, error) {
	start := time.Now()
	hash, _, err := snap.Hash()
	if err != nil {
		return ProjectionResult{}, err
	}
	debateID, err := uuid.Parse(snap.DebateID)
	if err != nil {
		return ProjectionResult{}, err
	}
	var current string
	_ = s.Pool.QueryRow(ctx, `SELECT content_hash FROM graph_projection WHERE debate_id = $1`, debateID).Scan(&current)
	if current == hash {
		return ProjectionResult{Hash: hash, Skipped: true}, nil
	}

	type row = map[string]any
	var stmts, infs, prem, concl []row
	attacks := map[[2]string][]row{} // by (source label, target label)
	kept := map[string]string{}      // id → label of projected vertices
	for _, st := range snap.Statements {
		stmts = append(stmts, row{"id": st.ID, "kind": st.Kind, "status": st.Status})
		kept[st.ID] = "Statement"
	}
	for _, inf := range snap.Inferences {
		if inf.Status == "REJECTED" || inf.Status == "RETRACTED" {
			continue
		}
		infs = append(infs, row{"id": inf.ID, "scheme": inf.Scheme, "status": inf.Status})
		kept[inf.ID] = "Inference"
	}
	for _, inf := range snap.Inferences {
		if kept[inf.ID] == "" {
			continue
		}
		for _, p := range inf.Premises {
			if kept[p] == "Statement" {
				prem = append(prem, row{"from": p, "to": inf.ID})
			}
		}
		if kept[inf.ConclusionID] == "Statement" {
			concl = append(concl, row{"from": inf.ID, "to": inf.ConclusionID})
		}
	}
	for _, c := range snap.Conflicts {
		if c.Status == "REJECTED" || c.Status == "RETRACTED" {
			continue
		}
		from, to := c.SourceStatementID, c.TargetStatementID
		if c.SourceInferenceID != "" {
			from = c.SourceInferenceID
		}
		if c.TargetInferenceID != "" {
			to = c.TargetInferenceID
		}
		if kept[from] == "" || kept[to] == "" {
			continue
		}
		k := [2]string{kept[from], kept[to]}
		attacks[k] = append(attacks[k], row{"from": from, "to": to, "id": c.ID, "kind": c.Kind, "status": c.Status})
	}

	edges := len(prem) + len(concl)
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		d := snap.DebateID
		for _, q := range []string{
			`MATCH (n:Statement {debate_id: $debate}) DETACH DELETE n`,
			`MATCH (n:Inference {debate_id: $debate}) DETACH DELETE n`,
		} {
			if err := cypher(ctx, tx, q, row{"debate": d}); err != nil {
				return fmt.Errorf("clear projection: %w", err)
			}
		}
		// Batches keep each statement's parameter map small.
		batch := func(query string, rows []row) error {
			for i := 0; i < len(rows); i += 500 {
				j := min(i+500, len(rows))
				if err := cypher(ctx, tx, query, row{"debate": d, "rows": rows[i:j]}); err != nil {
					return err
				}
			}
			return nil
		}
		if err := batch(`UNWIND $rows AS r CREATE (:Statement {id: r.id, debate_id: $debate, kind: r.kind, status: r.status})`, stmts); err != nil {
			return err
		}
		if err := batch(`UNWIND $rows AS r CREATE (:Inference {id: r.id, debate_id: $debate, scheme: r.scheme, status: r.status})`, infs); err != nil {
			return err
		}
		if err := batch(`UNWIND $rows AS r MATCH (a:Statement {id: r.from, debate_id: $debate}), (b:Inference {id: r.to, debate_id: $debate})
			CREATE (a)-[:SUPPORTS {role: 'premise'}]->(b)`, prem); err != nil {
			return err
		}
		if err := batch(`UNWIND $rows AS r MATCH (a:Inference {id: r.from, debate_id: $debate}), (b:Statement {id: r.to, debate_id: $debate})
			CREATE (a)-[:SUPPORTS {role: 'conclusion'}]->(b)`, concl); err != nil {
			return err
		}
		for k, rows := range attacks {
			edges += len(rows)
			q := fmt.Sprintf(`UNWIND $rows AS r MATCH (a:%s {id: r.from, debate_id: $debate}), (b:%s {id: r.to, debate_id: $debate})
				CREATE (a)-[:ATTACKS {id: r.id, kind: r.kind, status: r.status}]->(b)`, k[0], k[1])
			if err := batch(q, rows); err != nil {
				return err
			}
		}
		_, err := tx.Exec(ctx, `INSERT INTO graph_projection (debate_id, content_hash, nodes, edges, duration_ms)
			VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (debate_id) DO UPDATE SET content_hash = EXCLUDED.content_hash, nodes = EXCLUDED.nodes,
				edges = EXCLUDED.edges, duration_ms = EXCLUDED.duration_ms, projected_at = now()`,
			debateID, hash, len(stmts)+len(infs), edges, time.Since(start).Milliseconds())
		return err
	})
	if err != nil {
		return ProjectionResult{}, err
	}
	return ProjectionResult{Hash: hash, Nodes: len(stmts) + len(infs), Edges: edges, Duration: time.Since(start)}, nil
}
