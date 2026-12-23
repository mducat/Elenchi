package metrics

import (
	"strings"
	"testing"
)

func TestExposition(t *testing.T) {
	r := &Registry{}
	c := r.NewCounter("x_total", "help x", "route")
	h := r.NewHistogram("lat_seconds", "help lat", []float64{0.1, 1}, "route")
	c.Inc("/a")
	c.Add(2, "/a")
	h.Observe(0.05, "/a")
	h.Observe(0.5, "/a")
	r.Collect(func(emit Emitter) {
		emit("q_depth", "queue", "gauge", 3, "kind", `ex"tr`)
		emit("q_depth", "queue", "gauge", 1, "kind", "eval")
	})
	var b strings.Builder
	r.Write(&b)
	out := b.String()
	for _, want := range []string{
		`x_total{route="/a"} 3`,
		`lat_seconds_bucket{route="/a",le="0.1"} 1`,
		`lat_seconds_bucket{route="/a",le="1"} 2`,
		`lat_seconds_bucket{route="/a",le="+Inf"} 2`,
		`lat_seconds_count{route="/a"} 2`,
		`q_depth{kind="ex\"tr"} 3`,
		"# TYPE q_depth gauge",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Count(out, "# TYPE q_depth") != 1 {
		t.Errorf("HELP/TYPE repeated:\n%s", out)
	}
}
