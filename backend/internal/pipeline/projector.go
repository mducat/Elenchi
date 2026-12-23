package pipeline

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"

	"elenchi/internal/live"
	"elenchi/internal/metrics"
	"elenchi/internal/store"
)

// Projector keeps the Apache AGE projection in step with the relational graph
// (ADR-006): at start it projects every debate whose projection is missing or stale,
// then it rebuilds a debate shortly after the database announces a change to it.
// Rebuilds are skipped when the snapshot content is unchanged.
type Projector struct {
	Store    *store.Store
	Hub      *live.Hub
	Log      *slog.Logger
	Metrics  *metrics.Worker
	Debounce time.Duration // wait for a burst of writes to settle (default 2s)
}

func (p *Projector) Run(ctx context.Context) {
	if err := store.EnsureAGESchema(ctx, p.Store); err != nil {
		p.Log.Error("graph projection disabled", "err", err)
		return
	}
	var legacy bool
	_ = p.Store.Pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM ag_catalog.ag_graph WHERE name = 'elenchi')`).Scan(&legacy)
	if legacy {
		p.Log.Warn("an AGE graph named 'elenchi' exists (created by an earlier migration 0003): its schema can shadow the " +
			"application's tables when the database role is also named elenchi. It is no longer used; see docs/GRAPH_BENCHMARK.md to remove it")
	}
	changes, stop := p.Hub.Subscribe(uuid.Nil)
	defer stop()
	go p.catchUp(ctx)
	debounce := p.Debounce
	if debounce <= 0 {
		debounce = 2 * time.Second
	}
	var mu sync.Mutex
	timers := map[uuid.UUID]*time.Timer{}
	for {
		select {
		case <-ctx.Done():
			return
		case c, ok := <-changes:
			if !ok {
				return
			}
			if len(c.What) == 1 && c.What[0] == "contribution" {
				continue // posts alone do not change the argument graph
			}
			mu.Lock()
			if t := timers[c.Debate]; t != nil {
				t.Reset(debounce)
			} else {
				id := c.Debate
				timers[id] = time.AfterFunc(debounce, func() {
					mu.Lock()
					delete(timers, id)
					mu.Unlock()
					p.project(ctx, id)
				})
			}
			mu.Unlock()
		}
	}
}

func (p *Projector) catchUp(ctx context.Context) {
	rows, err := p.Store.Pool.Query(ctx, `SELECT d.id FROM debate d LEFT JOIN graph_projection g ON g.debate_id = d.id
		WHERE g.debate_id IS NULL ORDER BY d.created_at DESC`)
	if err != nil {
		p.Log.Warn("graph projection catch-up", "err", err)
		return
	}
	var ids []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	for _, id := range ids {
		if ctx.Err() != nil {
			return
		}
		p.project(ctx, id)
	}
	if len(ids) > 0 {
		p.Log.Info("graph projection caught up", "debates", len(ids))
	}
}

func (p *Projector) project(ctx context.Context, debate uuid.UUID) {
	start := time.Now()
	snap, err := store.LoadSnapshot(ctx, p.Store.Q, debate)
	if err == nil {
		var res store.ProjectionResult
		res, err = store.ProjectToAGE(ctx, p.Store, snap)
		if err == nil && !res.Skipped {
			p.Log.Debug("graph projected", "debate_id", debate, "nodes", res.Nodes, "edges", res.Edges, "ms", res.Duration.Milliseconds())
		}
		if err == nil && res.Skipped {
			return
		}
	}
	p.Metrics.ObserveProjection(time.Since(start), err)
	if err != nil {
		p.Log.Warn("graph projection failed (the relational graph is unaffected)", "debate_id", debate, "err", err)
	}
}
