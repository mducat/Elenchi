package vocabulary

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/google/uuid"

	"elenchi/internal/db"
	"elenchi/internal/pg"
)

// Links that are not stored: they follow from the effects of the actions.
const (
	LinkOpposite   = "OPPOSITE"    // same process, other direction
	LinkSameEffect = "SAME_EFFECT" // same process, same direction
	LinkActsOn     = "ACTS_ON"     // the concept measures the process of the action
)

// Link joins two terms by key.
type Link struct {
	Source, Target, Kind string
	Directed             bool // false when it reads the same both ways
}

// Links returns the links between terms, those stored, whatever their kind, then those that
// follow from effects. A stored link to a missing term is left out, as in Graph.
func Links(ctx context.Context, q *db.Queries, debate uuid.UUID, terms []Term) ([]Link, error) {
	rows, err := q.ListVocabularyLinks(ctx, pg.UUID(debate))
	if err != nil {
		return nil, err
	}
	keys := map[uuid.UUID]string{}
	known := map[string]bool{}
	for _, t := range terms {
		keys[t.ID] = t.Key
		known[t.Key] = true
	}
	var out []Link
	for _, r := range rows {
		if source := keys[r.TermID]; source != "" && known[r.TargetKey] {
			out = append(out, Link{Source: source, Target: r.TargetKey, Kind: r.Kind, Directed: true})
		}
	}
	effects, err := effectLinks(terms)
	if err != nil {
		return nil, err
	}
	out = append(out, effects...)
	// A debate may repeat a shared link.
	slices.SortFunc(out, func(a, b Link) int {
		return cmp.Or(cmp.Compare(a.Source, b.Source), cmp.Compare(a.Target, b.Target), cmp.Compare(a.Kind, b.Kind))
	})
	return slices.Compact(out), nil
}

func effectLinks(terms []Term) ([]Link, error) {
	type action struct {
		key       string
		direction int
	}
	actions := map[string][]action{} // by process
	measures := map[string][]string{}
	var processes []string
	for _, t := range terms {
		var a Attributes
		if err := json.Unmarshal(t.Attributes, &a); err != nil {
			return nil, fmt.Errorf("vocabulary term %q: %w", t.Key, err)
		}
		if a.Measures != "" {
			measures[a.Measures] = append(measures[a.Measures], t.Key)
		}
		if t.Kind == KindAction && a.Process != "" {
			if actions[a.Process] == nil {
				processes = append(processes, a.Process)
			}
			actions[a.Process] = append(actions[a.Process], action{t.Key, a.Direction})
		}
	}
	var out []Link
	for _, p := range processes {
		for i, a := range actions[p] {
			for _, b := range actions[p][i+1:] {
				kind := LinkSameEffect
				if a.direction != b.direction {
					kind = LinkOpposite
				}
				out = append(out, Link{Source: a.key, Target: b.key, Kind: kind})
			}
			for _, c := range measures[p] {
				out = append(out, Link{Source: a.key, Target: c, Kind: LinkActsOn, Directed: true})
			}
		}
	}
	return out, nil
}
