package trace

import "testing"

func TestNewContinuesValidParent(t *testing.T) {
	in := "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"
	ids := New(in)
	if ids.TraceID != "4bf92f3577b34da6a3ce929d0e0e4736" || ids.Parent != "00f067aa0ba902b7" || len(ids.SpanID) != 16 {
		t.Fatalf("unexpected %+v", ids)
	}
	for _, bad := range []string{"", "garbage", "00-00000000000000000000000000000000-00f067aa0ba902b7-01"} {
		if got := New(bad); len(got.TraceID) != 32 || got.Parent != "" {
			t.Fatalf("%q: %+v", bad, got)
		}
	}
}
