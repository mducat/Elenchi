package store

import (
	"context"
	"slices"

	"github.com/google/uuid"

	"elenchi/internal/db"
	"elenchi/internal/snapshot"
)

// markAdmitted applies the only rule about what a side admits against its own answer. To admit an objection that contradicts it
// is to say that the answer, as it is worded, is wrong: what the side had replied does not defend it any more, and it falls unless
// somebody else holds the objection off. Once the side words its answer again, the objection is answered, as by a step. To admit a
// doubt or a limit changes nothing, nor does an objection of which nobody said what it does. It counts no more once either was
// worded otherwise, or once the side objected to it again. Without the call to this function, admitting changes nothing at all.
func markAdmitted(ctx context.Context, q *db.Queries, debate uuid.UUID, s *snapshot.Snapshot, confs []db.Conflict) error {
	rows, err := q.ListAdmissions(ctx, debate)
	if err != nil || len(rows) == 0 {
		return err
	}
	at := map[uuid.UUID]int{} // conflicts are in the same order in both
	for i, c := range confs {
		at[c.ID] = i
	}
	for _, r := range rows {
		i, ok := at[r.ConflictID]
		if !ok || s.Conflicts[i].Type != "CONTRADICTION" || s.Conflicts[i].SourceStatementID != r.Said.String() {
			continue
		}
		if r.Met {
			s.Conflicts[i].Admitted, s.Conflicts[i].Answered = true, true
			continue
		}
		again := slices.ContainsFunc(r.Replies, func(id uuid.UUID) bool {
			k, ok := at[id]
			return ok && confs[k].CreatedAt.Time.After(r.CreatedAt.Time) && !s.Conflicts[k].Limits()
		})
		if r.Outdated || again {
			continue
		}
		s.Conflicts[i].Admitted = true
		for _, id := range r.Replies {
			if k, ok := at[id]; ok {
				s.Conflicts[k].GivenUp = true
			}
		}
	}
	return nil
}
