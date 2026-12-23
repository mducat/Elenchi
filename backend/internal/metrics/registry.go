// Package metrics exposes Prometheus metrics (text exposition format 0.0.4) without a
// client library: counters, gauges and histograms with labels, plus collectors that
// compute figures at scrape time (queue depth, extraction acceptance, model usage).
// Observability is part of the architecture's requirements (§12.9): extraction quality,
// queue health and model cost, never message content.
package metrics

import (
	"fmt"
	"io"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// Registry holds metric families and scrape-time collectors.
type Registry struct {
	mu         sync.Mutex
	families   []*family
	collectors []func(emit Emitter)
}

type family struct {
	name, help, typ string
	labels          []string
	buckets         []float64
	mu              sync.Mutex
	series          map[string]*series
}

type series struct {
	values []string
	value  float64   // counter, gauge
	counts []float64 // histogram: per bucket (cumulative at write time)
	sum    float64
	count  float64
}

func (r *Registry) add(f *family) *family {
	r.mu.Lock()
	defer r.mu.Unlock()
	f.series = map[string]*series{}
	r.families = append(r.families, f)
	return f
}

// Counter is a monotonically increasing metric with labels.
type Counter struct{ f *family }

// Gauge can go up and down.
type Gauge struct{ f *family }

// Histogram observes values into buckets.
type Histogram struct{ f *family }

func (r *Registry) NewCounter(name, help string, labels ...string) *Counter {
	return &Counter{r.add(&family{name: name, help: help, typ: "counter", labels: labels})}
}

func (r *Registry) NewGauge(name, help string, labels ...string) *Gauge {
	return &Gauge{r.add(&family{name: name, help: help, typ: "gauge", labels: labels})}
}

// DefaultBuckets suit request latencies in seconds.
var DefaultBuckets = []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10}

// SlowBuckets suit model calls and jobs (seconds to minutes).
var SlowBuckets = []float64{0.5, 1, 2, 5, 10, 20, 30, 60, 120, 300, 600}

func (r *Registry) NewHistogram(name, help string, buckets []float64, labels ...string) *Histogram {
	return &Histogram{r.add(&family{name: name, help: help, typ: "histogram", labels: labels, buckets: buckets})}
}

// Collect registers a function called at every scrape to emit computed samples.
func (r *Registry) Collect(fn func(emit Emitter)) {
	r.mu.Lock()
	r.collectors = append(r.collectors, fn)
	r.mu.Unlock()
}

func (f *family) get(values []string) *series {
	if len(values) != len(f.labels) {
		panic(fmt.Sprintf("metrics: %s takes %d labels, got %d", f.name, len(f.labels), len(values)))
	}
	key := strings.Join(values, "\xff")
	s := f.series[key]
	if s == nil {
		s = &series{values: append([]string(nil), values...)}
		if f.typ == "histogram" {
			s.counts = make([]float64, len(f.buckets))
		}
		f.series[key] = s
	}
	return s
}

func (c *Counter) Add(v float64, labels ...string) {
	if v < 0 {
		return
	}
	c.f.mu.Lock()
	c.f.get(labels).value += v
	c.f.mu.Unlock()
}

func (c *Counter) Inc(labels ...string) { c.Add(1, labels...) }

func (g *Gauge) Set(v float64, labels ...string) {
	g.f.mu.Lock()
	g.f.get(labels).value = v
	g.f.mu.Unlock()
}

func (h *Histogram) Observe(v float64, labels ...string) {
	h.f.mu.Lock()
	s := h.f.get(labels)
	for i, b := range h.f.buckets {
		if v <= b {
			s.counts[i]++
		}
	}
	s.sum += v
	s.count++
	h.f.mu.Unlock()
}

// Emitter writes one computed sample: Emit(name, help, type, value, "label", "value", ...).
type Emitter func(name, help, typ string, value float64, labelPairs ...string)

func escape(v string) string {
	return strings.NewReplacer(`\`, `\\`, "\n", `\n`, `"`, `\"`).Replace(v)
}

func labelString(names, values []string, extra ...string) string {
	parts := make([]string, 0, len(names)+len(extra)/2)
	for i, n := range names {
		parts = append(parts, n+`="`+escape(values[i])+`"`)
	}
	for i := 0; i+1 < len(extra); i += 2 {
		parts = append(parts, extra[i]+`="`+escape(extra[i+1])+`"`)
	}
	if len(parts) == 0 {
		return ""
	}
	return "{" + strings.Join(parts, ",") + "}"
}

func num(v float64) string {
	switch {
	case math.IsInf(v, 1):
		return "+Inf"
	case math.IsNaN(v):
		return "NaN"
	}
	return strconv.FormatFloat(v, 'g', -1, 64)
}

// Write renders every family and collector in the Prometheus text format.
func (r *Registry) Write(w io.Writer) {
	r.mu.Lock()
	families := append([]*family(nil), r.families...)
	collectors := append([]func(Emitter){}, r.collectors...)
	r.mu.Unlock()
	for _, f := range families {
		f.mu.Lock()
		keys := make([]string, 0, len(f.series))
		for k := range f.series {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		fmt.Fprintf(w, "# HELP %s %s\n# TYPE %s %s\n", f.name, f.help, f.name, f.typ)
		for _, k := range keys {
			s := f.series[k]
			if f.typ != "histogram" {
				fmt.Fprintf(w, "%s%s %s\n", f.name, labelString(f.labels, s.values), num(s.value))
				continue
			}
			for i, b := range f.buckets {
				fmt.Fprintf(w, "%s_bucket%s %s\n", f.name, labelString(f.labels, s.values, "le", num(b)), num(s.counts[i]))
			}
			fmt.Fprintf(w, "%s_bucket%s %s\n", f.name, labelString(f.labels, s.values, "le", "+Inf"), num(s.count))
			fmt.Fprintf(w, "%s_sum%s %s\n%s_count%s %s\n", f.name, labelString(f.labels, s.values), num(s.sum),
				f.name, labelString(f.labels, s.values), num(s.count))
		}
		f.mu.Unlock()
	}
	// Computed samples, grouped by metric name so HELP/TYPE appear once.
	type sample struct {
		labels string
		value  float64
	}
	type group struct {
		help, typ string
		samples   []sample
	}
	groups := map[string]*group{}
	var order []string
	emit := func(name, help, typ string, value float64, pairs ...string) {
		g := groups[name]
		if g == nil {
			g = &group{help: help, typ: typ}
			groups[name] = g
			order = append(order, name)
		}
		g.samples = append(g.samples, sample{labelString(nil, nil, pairs...), value})
	}
	for _, c := range collectors {
		c(emit)
	}
	for _, name := range order {
		g := groups[name]
		fmt.Fprintf(w, "# HELP %s %s\n# TYPE %s %s\n", name, g.help, name, g.typ)
		for _, s := range g.samples {
			fmt.Fprintf(w, "%s%s %s\n", name, s.labels, num(s.value))
		}
	}
}
