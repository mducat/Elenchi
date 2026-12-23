package vocabulary

import "testing"

func TestOrigin(t *testing.T) {
	entries, err := Origin("voiture")
	if err != nil {
		t.Fatal(err)
	}
	at := map[string]Definition{}
	for i, e := range entries {
		at[e.ID] = e
		if i > 0 && e.Distance < entries[i-1].Distance {
			t.Errorf("%s comes too late", e.ID)
		}
	}
	if len(entries) == 0 || entries[0].Name != "voiture" || at["vehicule"].Distance != 1 || at["vehicule"].Name != "véhicule" {
		t.Fatalf("unexpected origin of voiture: %+v", entries)
	}
	basic := 0
	for _, e := range entries {
		if e.Basic {
			basic++
			continue
		}
		if e.Definition == "" || e.Steps == nil {
			t.Errorf("%s is neither basic nor resting on basic notions", e.ID)
		}
		for _, w := range e.Words {
			if _, listed := at[w.Target]; w.Target != "" && !listed {
				t.Errorf("%s uses %s, which is missing", e.ID, w.Target)
			}
		}
	}
	if basic == 0 {
		t.Error("the way down does not reach a basic notion")
	}
	if none, err := Origin("no-such-notion"); none != nil || err != nil {
		t.Errorf("unknown notion: %v, %v", none, err)
	}
}
