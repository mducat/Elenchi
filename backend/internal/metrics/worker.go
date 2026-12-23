package metrics

import (
	"time"
)

// Worker instruments job processing in the worker process.
type Worker struct {
	jobs      *Counter
	jobTime   *Histogram
	projected *Counter
	projTime  *Histogram
}

func NewWorker(r *Registry) *Worker {
	return &Worker{
		jobs:      r.NewCounter("elenchi_worker_jobs_total", "Jobs processed by kind and outcome (succeeded, retry, dead).", "kind", "outcome"),
		jobTime:   r.NewHistogram("elenchi_worker_job_duration_seconds", "Job run time by kind.", SlowBuckets, "kind"),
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
