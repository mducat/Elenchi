// Package queue implements the PostgreSQL-backed job queue (§3.2 "Job queue",
// ADR-002): enqueue inside the caller's transaction, lease with SKIP LOCKED,
// bounded concurrency, per-job timeouts, exponential backoff and a dead-letter state.
package queue

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"elenchi/internal/db"
	"elenchi/internal/metrics"
	"elenchi/internal/pg"
	"elenchi/internal/trace"
)

const (
	KindExtraction = "extraction"
	KindEvaluation = "evaluation"
	KindReading    = "reading" // of a page of the web, again
)

// Enqueue inserts a job using q (bind q to a transaction to enqueue atomically).
func Enqueue(ctx context.Context, q *db.Queries, kind string, payload any, maxAttempts int, actor uuid.NullUUID) (db.Job, error) {
	b, err := json.Marshal(payload)
	if err != nil {
		return db.Job{}, err
	}
	return q.EnqueueJob(ctx, db.EnqueueJobParams{
		ID: uuid.New(), Kind: kind, Payload: b, MaxAttempts: int32(maxAttempts), CreatedBy: actor,
		TraceID: pg.Text(trace.TraceID(ctx)), // the worker continues the request's trace
	})
}

// Handler processes one job and returns a JSON-serializable result.
type Handler func(ctx context.Context, job db.Job) (any, error)

// ErrPermanent marks failures that must not be retried; the job goes straight to DEAD.
var ErrPermanent = errors.New("permanent job failure")

type Runner struct {
	Q            *db.Queries
	Handlers     map[string]Handler
	Concurrency  int
	PollInterval time.Duration
	JobTimeout   time.Duration
	LeaseTimeout time.Duration
	WorkerID     string
	Log          *slog.Logger
	Metrics      *metrics.Worker // optional
}

// Run blocks until ctx is cancelled, processing jobs with bounded concurrency.
func (r *Runner) Run(ctx context.Context) error {
	kinds := make([]string, 0, len(r.Handlers))
	for k := range r.Handlers {
		kinds = append(kinds, k)
	}
	var wg sync.WaitGroup
	for i := 0; i < max(1, r.Concurrency); i++ {
		wg.Add(1)
		go func(slot int) {
			defer wg.Done()
			r.loop(ctx, kinds, fmt.Sprintf("%s/%d", r.WorkerID, slot))
		}(i)
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		t := time.NewTicker(time.Minute)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if n, err := r.Q.RequeueStaleJobs(ctx, r.LeaseTimeout.Seconds()); err == nil && n > 0 {
					r.Log.Warn("requeued stale jobs", "count", n)
				}
			}
		}
	}()
	wg.Wait()
	return nil
}

func (r *Runner) loop(ctx context.Context, kinds []string, id string) {
	for ctx.Err() == nil {
		job, err := r.Q.ClaimJob(ctx, db.ClaimJobParams{LockedBy: pg.Text(id), Kinds: kinds})
		if errors.Is(err, pgx.ErrNoRows) {
			select {
			case <-ctx.Done():
				return
			case <-time.After(r.PollInterval):
			}
			continue
		}
		if err != nil {
			if ctx.Err() == nil {
				r.Log.Error("claim job", "err", err)
				time.Sleep(r.PollInterval)
			}
			continue
		}
		r.process(ctx, job)
	}
}

func (r *Runner) process(ctx context.Context, job db.Job) {
	ctx = trace.Continue(ctx, job.TraceID.String)
	log := r.Log.With("job_id", job.ID, "kind", job.Kind, "attempt", job.Attempts, "trace_id", trace.TraceID(ctx))
	h := r.Handlers[job.Kind]
	jctx, cancel := context.WithTimeout(ctx, r.JobTimeout)
	defer cancel()
	start := time.Now()
	result, err := safeRun(jctx, h, job)
	if err == nil {
		b, merr := json.Marshal(result)
		if merr != nil {
			err = merr
		} else if cerr := r.Q.CompleteJob(ctx, db.CompleteJobParams{ID: job.ID, Result: b}); cerr != nil {
			log.Error("complete job", "err", cerr)
			return
		}
	}
	if err != nil {
		msg := err.Error()
		if len(msg) > 2000 {
			msg = msg[:2000]
		}
		var ferr error
		if errors.Is(err, ErrPermanent) {
			ferr = r.Q.DeadLetterJob(ctx, db.DeadLetterJobParams{ID: job.ID, LastError: pg.Text(msg)})
		} else {
			backoff := math.Min(300, math.Pow(2, float64(job.Attempts))*5)
			ferr = r.Q.FailJob(ctx, db.FailJobParams{ID: job.ID, LastError: pg.Text(msg), BackoffSeconds: backoff})
		}
		if ferr != nil {
			log.Error("record job failure", "err", ferr)
		}
		log.Warn("job failed", "err", msg, "permanent", errors.Is(err, ErrPermanent), "duration_ms", time.Since(start).Milliseconds())
		outcome := "retry"
		if errors.Is(err, ErrPermanent) || job.Attempts >= job.MaxAttempts {
			outcome = "dead"
		}
		r.Metrics.ObserveJob(job.Kind, outcome, time.Since(start))
		return
	}
	log.Info("job succeeded", "duration_ms", time.Since(start).Milliseconds())
	r.Metrics.ObserveJob(job.Kind, "succeeded", time.Since(start))
}

func safeRun(ctx context.Context, h Handler, job db.Job) (res any, err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("%w: panic: %v", ErrPermanent, p)
		}
	}()
	if h == nil {
		return nil, fmt.Errorf("%w: no handler for kind %q", ErrPermanent, job.Kind)
	}
	return h(ctx, job)
}
