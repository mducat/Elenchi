package httpapi

import (
	"context"
	"time"

	api "elenchi/internal/apigen"
	"elenchi/internal/metrics"
)

// APIMetrics is the API's Prometheus registry: request metrics, plus figures read from
// the database at scrape time (queue health, extraction acceptance, model usage). The
// worker exposes its own process metrics (job and model-call latency) separately.
type APIMetrics struct {
	Registry *metrics.Registry
	HTTP     *metrics.HTTP
}

// NewAPIMetrics builds the registry; collectors query the database at each scrape.
func NewAPIMetrics(s *Server) *APIMetrics {
	reg := &metrics.Registry{}
	m := &APIMetrics{Registry: reg, HTTP: metrics.NewHTTP(reg)}
	reg.Collect(func(emit metrics.Emitter) {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		pm, err := s.platformMetrics(ctx)
		if err != nil {
			emit("elenchi_metrics_collection_errors", "Scrape-time collection failures (1 = failed this scrape).", "gauge", 1)
			return
		}
		emit("elenchi_metrics_collection_errors", "Scrape-time collection failures (1 = failed this scrape).", "gauge", 0)
		for _, k := range pm.Extraction.ByKind {
			for status, n := range map[string]int{"accepted": k.Accepted, "edited": k.Edited, "rejected": k.Rejected, "pending": k.Pending} {
				emit("elenchi_extraction_suggestions", "Extraction proposals by kind and review outcome.", "gauge", float64(n), "kind", k.Kind, "status", status)
			}
		}
		emit("elenchi_extraction_acceptance_ratio", "Share of reviewed proposals kept (accepted or edited).", "gauge", float64(pm.Extraction.AcceptanceRate))
		emit("elenchi_extraction_correction_ratio", "Share of kept proposals that reviewers had to edit.", "gauge", float64(pm.Extraction.CorrectionRate))
		for _, q := range pm.Queue {
			for status, n := range map[string]int{"queued": q.Queued, "running": q.Running, "failed": q.Failed, "dead": q.Dead} {
				emit("elenchi_jobs", "Jobs by kind and status.", "gauge", float64(n), "kind", q.Kind, "status", status)
			}
			emit("elenchi_jobs_oldest_queued_seconds", "Age of the oldest job waiting to run.", "gauge", float64(q.OldestQueuedSeconds), "kind", q.Kind)
			emit("elenchi_jobs_succeeded_24h", "Jobs that succeeded in the last 24 hours.", "gauge", float64(q.Succeeded24h), "kind", q.Kind)
			emit("elenchi_job_run_seconds_p50", "Median job run time over the last 24 hours.", "gauge", float64(q.P50Seconds), "kind", q.Kind)
			emit("elenchi_job_run_seconds_p95", "95th percentile job run time over the last 24 hours.", "gauge", float64(q.P95Seconds), "kind", q.Kind)
		}
		for _, md := range pm.Models {
			emit("elenchi_model_extractions", "Successful extractions per model.", "gauge", float64(md.Jobs), "model", md.ModelId)
			emit("elenchi_model_tokens", "Tokens used per model and direction (all time).", "gauge", float64(md.InputTokens), "model", md.ModelId, "direction", "input")
			emit("elenchi_model_tokens", "Tokens used per model and direction (all time).", "gauge", float64(md.OutputTokens), "model", md.ModelId, "direction", "output")
			emit("elenchi_model_estimated_cost", "Estimated model cost from ELENCHI_LLM_PRICES (all time).", "gauge", float64(md.EstimatedCost), "model", md.ModelId)
		}
		emit("elenchi_live_subscribers", "Open debate event streams.", "gauge", float64(pm.Live.Subscribers))
		emit("elenchi_live_debates_followed", "Debates with at least one open event stream.", "gauge", float64(pm.Live.DebatesFollowed))
	})
	return m
}

func (s *Server) platformMetrics(ctx context.Context) (api.PlatformMetrics, error) {
	out := api.PlatformMetrics{GeneratedAt: time.Now().UTC(), Queue: []api.QueueMetrics{}, Models: []api.ModelMetrics{},
		Extraction: api.ExtractionMetrics{ByKind: []api.ExtractionKindMetrics{}}}
	sugg, err := s.Store.Q.SuggestionStatusCounts(ctx)
	if err != nil {
		return out, err
	}
	byKind := map[string]int{}
	ex := &out.Extraction
	for _, r := range sugg {
		i, ok := byKind[r.Kind]
		if !ok {
			i = len(ex.ByKind)
			byKind[r.Kind] = i
			ex.ByKind = append(ex.ByKind, api.ExtractionKindMetrics{Kind: r.Kind})
		}
		n := int(r.N)
		k := &ex.ByKind[i]
		switch r.Status {
		case "ACCEPTED":
			k.Accepted += n
			ex.Accepted += n
		case "EDITED":
			k.Edited += n
			ex.Edited += n
		case "REJECTED":
			k.Rejected += n
			ex.Rejected += n
		default: // PENDING, DEFERRED
			k.Pending += n
			ex.Pending += n
		}
	}
	ex.Reviewed = ex.Accepted + ex.Edited + ex.Rejected
	if ex.Reviewed > 0 {
		ex.AcceptanceRate = float32(float64(ex.Accepted+ex.Edited) / float64(ex.Reviewed))
	}
	if ex.Accepted+ex.Edited > 0 {
		ex.CorrectionRate = float32(float64(ex.Edited) / float64(ex.Accepted+ex.Edited))
	}

	qs, err := s.Store.Q.QueueStatusCounts(ctx)
	if err != nil {
		return out, err
	}
	idx := map[string]int{}
	queue := func(kind string) *api.QueueMetrics {
		i, ok := idx[kind]
		if !ok {
			i = len(out.Queue)
			idx[kind] = i
			out.Queue = append(out.Queue, api.QueueMetrics{Kind: kind})
		}
		return &out.Queue[i]
	}
	for _, r := range qs {
		q := queue(r.Kind)
		switch r.Status {
		case "QUEUED":
			q.Queued = int(r.N)
			q.OldestQueuedSeconds = float32(r.OldestQueuedSeconds)
		case "RUNNING":
			q.Running = int(r.N)
		case "FAILED":
			q.Failed = int(r.N)
		case "DEAD":
			q.Dead = int(r.N)
		}
	}
	times, err := s.Store.Q.JobRunTimes24h(ctx)
	if err != nil {
		return out, err
	}
	for _, r := range times {
		q := queue(r.Kind)
		q.Succeeded24h, q.P50Seconds, q.P95Seconds = int(r.N), float32(r.P50), float32(r.P95)
	}

	usage, err := s.Store.Q.ModelUsage(ctx)
	if err != nil {
		return out, err
	}
	for _, r := range usage {
		price := s.Cfg.LLMPrices[r.ModelID]
		cost := float64(r.InputTokens)/1e6*price[0] + float64(r.OutputTokens)/1e6*price[1]
		out.Models = append(out.Models, api.ModelMetrics{ModelId: r.ModelID, Jobs: int(r.Jobs), InputTokens: int(r.InputTokens),
			OutputTokens: int(r.OutputTokens), EstimatedCost: float32(cost)})
	}
	if s.Live != nil {
		subs, debates := s.Live.Stats()
		out.Live.Subscribers, out.Live.DebatesFollowed = subs, debates
	}
	return out, nil
}

func (s *Server) GetPlatformMetrics(ctx context.Context, _ api.GetPlatformMetricsRequestObject) (api.GetPlatformMetricsResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	if !isAdmin(u) {
		return nil, errForbidden("admins_only", "platform metrics are for administrators")
	}
	pm, err := s.platformMetrics(ctx)
	if err != nil {
		return nil, err
	}
	return api.GetPlatformMetrics200JSONResponse(pm), nil
}
