package store

import (
	"context"
	"slices"

	"github.com/google/uuid"

	"elenchi/internal/db"
	"elenchi/internal/domain"
	"elenchi/internal/snapshot"
)

// MaxSnapshotRows bounds the claims, the arguments and the objections of a snapshot
// (adversarial-graph protection). The first ones written are kept.
const MaxSnapshotRows = 20_000

// LoadSnapshot assembles the immutable computation input for a debate. References to
// superseded statement versions are resolved to the current head of their chain so a
// revision never silently detaches an inference. A claim that was withdrawn is left out, and
// the links it has a part in are withdrawn with it. So is one beyond MaxSnapshotRows.
func LoadSnapshot(ctx context.Context, q *db.Queries, debateID uuid.UUID) (*snapshot.Snapshot, error) {
	stmts, err := q.ListDebateStatements(ctx, db.ListDebateStatementsParams{DebateID: debateID, Limit: MaxSnapshotRows})
	if err != nil {
		return nil, err
	}
	infs, err := q.ListDebateInferences(ctx, db.ListDebateInferencesParams{DebateID: debateID, Limit: MaxSnapshotRows})
	if err != nil {
		return nil, err
	}
	prems, err := q.ListDebatePremises(ctx, debateID)
	if err != nil {
		return nil, err
	}
	confs, err := q.ListDebateConflicts(ctx, db.ListDebateConflictsParams{DebateID: debateID, Limit: MaxSnapshotRows})
	if err != nil {
		return nil, err
	}
	cqs, err := q.ListDebateCriticalQuestions(ctx, debateID)
	if err != nil {
		return nil, err
	}
	rels, err := q.ListDebateStatementRelations(ctx, debateID)
	if err != nil {
		return nil, err
	}
	links, err := q.ListDebateSourceLinks(ctx, debateID)
	if err != nil {
		return nil, err
	}
	vals, err := q.ListDebateInferenceValues(ctx, debateID)
	if err != nil {
		return nil, err
	}
	answers, err := q.ListDebateAnswers(ctx, debateID)
	if err != nil {
		return nil, err
	}
	meanings, err := q.ListMeanings(ctx, debateID)
	if err != nil {
		return nil, err
	}

	steps, err := q.ListAnsweredConflicts(ctx, debateID)
	if err != nil {
		return nil, err
	}

	said, err := q.ListObjectionTypes(ctx, debateID)
	if err != nil {
		return nil, err
	}
	types := map[uuid.UUID]string{}
	for _, t := range said {
		if t.ObjectionType.SaidBy != "TARGET" { // disputed only, until somebody else decides
			types[t.ObjectionType.ConflictID] = t.ObjectionType.Type
		}
	}

	// Collect every referenced statement id and resolve to current versions.
	var refs []uuid.UUID
	for _, i := range infs {
		refs = append(refs, i.ConclusionID)
		if i.WarrantID.Valid {
			refs = append(refs, i.WarrantID.UUID)
		}
	}
	for _, p := range prems {
		refs = append(refs, p.StatementID)
	}
	for _, c := range confs {
		if c.SourceStatementID.Valid {
			refs = append(refs, c.SourceStatementID.UUID)
		}
		if c.TargetStatementID.Valid {
			refs = append(refs, c.TargetStatementID.UUID)
		}
	}
	for _, c := range cqs {
		if c.AnswerStatementID.Valid {
			refs = append(refs, c.AnswerStatementID.UUID)
		}
	}
	for _, r := range rels {
		refs = append(refs, r.FromID, r.ToID)
	}
	for _, l := range links {
		refs = append(refs, l.StatementID)
	}
	current := map[uuid.UUID]uuid.UUID{}
	if len(refs) > 0 {
		rows, err := q.ResolveCurrentVersions(ctx, refs)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			current[r.VersionID] = r.CurrentID
		}
	}
	cur := func(id uuid.UUID) string {
		if c, ok := current[id]; ok {
			return c.String()
		}
		return id.String()
	}

	s := &snapshot.Snapshot{DebateID: debateID.String(), SchemeCatalog: domain.CatalogVersion}
	withdrawn := map[string]bool{} // claims, then arguments
	status := func(review db.ReviewStatus, ends ...string) string {
		if slices.ContainsFunc(ends, func(id string) bool { return withdrawn[id] }) {
			return string(db.ReviewStatusRETRACTED)
		}
		return string(review)
	}
	for _, st := range stmts {
		if st.Status == db.EditorialStatusRETRACTED {
			withdrawn[st.ID.String()] = true
			continue
		}
		canon := st.ID.String()
		if st.CanonicalID.Valid {
			canon = st.CanonicalID.UUID.String()
		}
		s.Statements = append(s.Statements, snapshot.Statement{
			ID: st.ID.String(), CanonicalID: canon, Text: st.Text, Kind: string(st.Kind),
			Status: string(st.Status), Version: int(st.Version),
		})
	}
	if len(stmts) == MaxSnapshotRows {
		listed := map[uuid.UUID]bool{}
		for _, st := range stmts {
			listed[st.ID] = true
		}
		for _, id := range refs {
			if c, ok := current[id]; ok {
				id = c
			}
			if !listed[id] {
				withdrawn[id.String()] = true
			}
		}
	}
	premisesOf := map[uuid.UUID][]string{}
	schemesOf := map[uuid.UUID]map[string]string{}
	assumedIn := map[uuid.UUID][]string{}
	for _, p := range prems {
		premisesOf[p.InferenceID] = append(premisesOf[p.InferenceID], cur(p.StatementID))
		if p.PremiseRole == snapshot.RoleAssumption {
			assumedIn[p.InferenceID] = append(assumedIn[p.InferenceID], cur(p.StatementID))
		}
		if p.Scheme.Valid {
			if schemesOf[p.InferenceID] == nil {
				schemesOf[p.InferenceID] = map[string]string{}
			}
			schemesOf[p.InferenceID][cur(p.StatementID)] = p.Scheme.String
		}
	}
	valuesOf := map[uuid.UUID][]string{}
	for _, v := range vals {
		valuesOf[v.InferenceID] = append(valuesOf[v.InferenceID], v.ValueID.String())
	}
	for _, i := range infs {
		si := snapshot.Inference{
			ID: i.ID.String(), Scheme: i.Scheme, SchemeVersion: i.SchemeVersion,
			Premises: premisesOf[i.ID], ConclusionID: cur(i.ConclusionID),
			Status: status(i.ReviewStatus, append(premisesOf[i.ID], cur(i.ConclusionID))...), Values: valuesOf[i.ID], PremiseSchemes: schemesOf[i.ID], Assumed: assumedIn[i.ID],
		}
		if i.WarrantID.Valid {
			si.WarrantID = cur(i.WarrantID.UUID)
		}
		withdrawn[si.ID] = si.Status == string(db.ReviewStatusRETRACTED)
		s.Inferences = append(s.Inferences, si)
	}
	if len(infs) == MaxSnapshotRows {
		listed := map[uuid.UUID]bool{}
		for _, i := range infs {
			listed[i.ID] = true
		}
		for _, c := range confs {
			for _, id := range []uuid.NullUUID{c.SourceInferenceID, c.TargetInferenceID} {
				if id.Valid && !listed[id.UUID] {
					withdrawn[id.UUID.String()] = true
				}
			}
		}
	}
	for _, c := range confs {
		sc := snapshot.Conflict{ID: c.ID.String(), Kind: string(c.Kind), Answered: slices.Contains(steps, c.ID), Type: types[c.ID]}
		if c.SourceInferenceID.Valid {
			sc.SourceInferenceID = c.SourceInferenceID.UUID.String()
		}
		if c.SourceStatementID.Valid {
			sc.SourceStatementID = cur(c.SourceStatementID.UUID)
		}
		if c.TargetStatementID.Valid {
			sc.TargetStatementID = cur(c.TargetStatementID.UUID)
		}
		if c.TargetInferenceID.Valid {
			sc.TargetInferenceID = c.TargetInferenceID.UUID.String()
		}
		sc.Status = status(c.ReviewStatus, sc.SourceStatementID, sc.SourceInferenceID, sc.TargetStatementID, sc.TargetInferenceID)
		s.Conflicts = append(s.Conflicts, sc)
	}
	if err := markAdmitted(ctx, q, debateID, s, confs); err != nil {
		return nil, err
	}
	for _, c := range cqs {
		sq := snapshot.CriticalQuestion{ID: c.ID.String(), Status: string(c.Status), Assessment: c.AnswerAssessment}
		if c.InferenceID.Valid {
			sq.InferenceID = c.InferenceID.UUID.String()
		}
		if c.AnswerStatementID.Valid {
			sq.AnswerStatementID = cur(c.AnswerStatementID.UUID)
		}
		s.CriticalQuestions = append(s.CriticalQuestions, sq)
	}
	for _, r := range rels {
		if r.ReviewStatus != db.ReviewStatusVALIDATED || withdrawn[cur(r.FromID)] || withdrawn[cur(r.ToID)] {
			continue
		}
		s.Relations = append(s.Relations, snapshot.Relation{Kind: string(r.Kind), FromID: cur(r.FromID), ToID: cur(r.ToID)})
	}
	for _, l := range links {
		sl := snapshot.SourceLink{StatementID: cur(l.StatementID), SourceID: l.SourceID.String()}
		if l.IndependenceGroup.Valid {
			sl.IndependenceGroup = l.IndependenceGroup.String
		}
		if l.HierarchyLevel.Valid {
			sl.HierarchyLevel = int(l.HierarchyLevel.Int16)
		}
		s.Sources = append(s.Sources, sl)
	}
	for _, a := range answers {
		s.Answers = append(s.Answers, a.CurrentID.String())
	}
	// What says what a concept means is a definition, however it was read when it was written.
	defines := map[string]bool{}
	for _, m := range meanings {
		defines[m.CurrentID.String()] = true
	}
	for i := range s.Statements {
		if defines[s.Statements[i].ID] {
			s.Statements[i].Kind = "DEF"
		}
	}
	s.Normalize()
	return s, nil
}
