package metrics

import (
	"strings"
	"time"
)

// Worker instruments job processing and model calls in the worker process.
type Worker struct {
	jobs      *Counter
	jobTime   *Histogram
	calls     *Counter
	callTime  *Histogram
	tokens    *Counter
	projected *Counter
	projTime  *Histogram
}

func NewWorker(r *Registry) *Worker {
	return &Worker{
		jobs:      r.NewCounter("elenchi_worker_jobs_total", "Jobs processed by kind and outcome (succeeded, retry, dead).", "kind", "outcome"),
		jobTime:   r.NewHistogram("elenchi_worker_job_duration_seconds", "Job run time by kind.", SlowBuckets, "kind"),
		calls:     r.NewCounter("elenchi_model_calls_total", "Extraction model calls by model and outcome.", "model", "outcome"),
		callTime:  r.NewHistogram("elenchi_model_call_duration_seconds", "Extraction model latency by model.", SlowBuckets, "model"),
		tokens:    r.NewCounter("elenchi_model_tokens_total", "Tokens reported by the model provider.", "model", "direction"),
		projected: r.NewCounter("elenchi_graph_projections_total", "Graph-store projections by outcome.", "outcome"),
		projTime:  r.NewHistogram("elenchi_graph_projection_duration_seconds", "Time to rebuild one debate's graph projection.", DefaultBuckets),
	}
}

func (w *Worker) ObserveJob(kind, outcome string, d time.Duration) {
	if w == nil {
		return
	}
	w.jobs.Inc(kind, outcome)
	w.jobTime.Observe(d.Seconds(), kind)
}

func (w *Worker) ObserveModelCall(model string, d time.Duration, err error, in, out int64) {
	if w == nil {
		return
	}
	outcome := "ok"
	if err != nil {
		outcome = "error"
		if strings.Contains(err.Error(), "deadline") {
			outcome = "timeout"
		}
	}
	w.calls.Inc(model, outcome)
	w.callTime.Observe(d.Seconds(), model)
	w.tokens.Add(float64(in), model, "input")
	w.tokens.Add(float64(out), model, "output")
}

func (w *Worker) ObserveProjection(d time.Duration, err error) {
	if w == nil {
		return
	}
	outcome := "ok"
	if err != nil {
		outcome = "error"
	}
	w.projected.Inc(outcome)
	w.projTime.Observe(d.Seconds())
}
