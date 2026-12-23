package pipeline

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/google/uuid"

	"elenchi/internal/argumentation"
	"elenchi/internal/db"
	"elenchi/internal/events"
	"elenchi/internal/pg"
	"elenchi/internal/queue"
	"elenchi/internal/store"
)

// EvaluationPayload is the job payload for queue.KindEvaluation.
type EvaluationPayload struct {
	EvaluationID uuid.UUID `json:"evaluation_id"`
}

type Evaluator struct {
	Store         *store.Store
	AGEProjection bool
	Log           *slog.Logger
}

func (e *Evaluator) Handle(ctx context.Context, job db.Job) (any, error) {
	var p EvaluationPayload
	if err := json.Unmarshal(job.Payload, &p); err != nil {
		return nil, fmt.Errorf("%w: bad payload: %v", queue.ErrPermanent, err)
	}
	ev, err := e.Store.Q.GetEvaluation(ctx, p.EvaluationID)
	if err != nil {
		return nil, err
	}
	snap, err := store.LoadSnapshot(ctx, e.Store.Q, ev.DebateID)
	if err != nil {
		return nil, err
	}
	hash, content, err := snap.Hash()
	if err != nil {
		return nil, err
	}

	profile := argumentation.Profile{}
	if ev.ValueProfileID.Valid {
		vp, err := e.Store.Q.GetValueProfile(ctx, ev.ValueProfileID.UUID)
		if err != nil {
			return nil, err
		}
		profile.ID = vp.ID.String()
		if err := json.Unmarshal(vp.Priorities, &profile.Priorities); err != nil {
			return nil, fmt.Errorf("%w: bad profile priorities: %v", queue.ErrPermanent, err)
		}
	}
	budget := argumentation.DefaultBudget()
	_ = json.Unmarshal(ev.Parameters, &struct {
		Budget *argumentation.Budget `json:"budget"`
	}{&budget})

	res, err := argumentation.Evaluate(ctx, snap, argumentation.Semantics(ev.Semantics), profile, budget)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", queue.ErrPermanent, err)
	}
	status := "COMPLETE"
	if !res.Complete {
		status = "PARTIAL"
	}
	resJSON, err := json.Marshal(res)
	if err != nil {
		return nil, err
	}
	err = e.Store.InTx(ctx, func(q *db.Queries) error {
		snapRow, err := q.InsertSnapshot(ctx, db.InsertSnapshotParams{ID: uuid.New(), DebateID: ev.DebateID, ContentHash: hash, Content: content})
		if err != nil {
			return err
		}
		if err := q.CompleteEvaluation(ctx, db.CompleteEvaluationParams{ID: ev.ID, Status: status, SnapshotID: pg.UUID(snapRow.ID), Result: resJSON}); err != nil {
			return err
		}
		return events.Append(ctx, q, service, events.Event{
			Type: events.EvaluationComputed, AggregateType: "evaluation", AggregateID: ev.ID, Actor: ev.RequestedBy,
			Payload: map[string]any{"snapshot_id": snapRow.ID, "semantics": ev.Semantics, "status": status, "engine_version": argumentation.EngineVersion},
		})
	})
	if err != nil {
		return nil, err
	}
	if e.AGEProjection {
		if _, err := store.ProjectToAGE(ctx, e.Store, snap); err != nil {
			// The projection is rebuildable and never the source of truth (App. E #11).
			e.Log.Warn("AGE projection failed", "err", err, "debate_id", ev.DebateID)
		}
	}
	return map[string]any{"evaluation_id": ev.ID, "status": status, "snapshot_hash": hash}, nil
}
