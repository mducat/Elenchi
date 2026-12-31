package httpapi

import (
	"encoding/base64"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	api "elenchi/internal/apigen"
	"elenchi/internal/db"
	"elenchi/internal/domain"
	"elenchi/internal/pg"
)

func toMap(raw json.RawMessage) map[string]any {
	m := map[string]any{}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &m)
	}
	return m
}

func toMapPtr(raw json.RawMessage) *map[string]any {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	m := toMap(raw)
	return &m
}

func fromMap(m *map[string]any) json.RawMessage {
	if m == nil {
		return json.RawMessage("{}")
	}
	b, err := json.Marshal(*m)
	if err != nil {
		return json.RawMessage("{}")
	}
	return b
}

func ts(t pgtype.Timestamptz) time.Time { return t.Time }

func intPtr2(i pgtype.Int2) *int {
	if !i.Valid {
		return nil
	}
	v := int(i.Int16)
	return &v
}

func encodeCursor(t time.Time) string {
	return base64.RawURLEncoding.EncodeToString([]byte(t.UTC().Format(time.RFC3339Nano)))
}

func decodeCursor(c *string) (pgtype.Timestamptz, error) {
	if c == nil || *c == "" {
		return pgtype.Timestamptz{}, nil
	}
	b, err := base64.RawURLEncoding.DecodeString(*c)
	if err != nil {
		return pgtype.Timestamptz{}, errBadRequest("invalid_cursor", "malformed cursor")
	}
	t, err := time.Parse(time.RFC3339Nano, string(b))
	if err != nil {
		return pgtype.Timestamptz{}, errBadRequest("invalid_cursor", "malformed cursor")
	}
	return pgtype.Timestamptz{Time: t, Valid: true}, nil
}

func limitOr(l *int, def int) int32 {
	if l == nil || *l <= 0 {
		return int32(def)
	}
	if *l > 200 {
		return 200
	}
	return int32(*l)
}

func toDebate(d db.Debate) api.Debate {
	return api.Debate{Id: d.ID, Title: d.Title, Question: d.Question, Kind: api.QuestionKind(d.Kind),
		Language: d.Language, Visibility: api.DebateVisibility(d.Visibility), CreatedBy: d.CreatedBy, CreatedAt: ts(d.CreatedAt),
		ConcludedAt: pg.TimePtr(d.ConcludedAt), ArchivedAt: pg.TimePtr(d.ArchivedAt), Themes: toThemes(d.Themes)}
}

func toContribution(c db.Contribution, handle string) api.Contribution {
	out := api.Contribution{
		Id: c.ID, DebateId: c.DebateID, AuthorId: c.AuthorID, Text: c.Text, Language: c.Language,
		Visibility: c.Visibility, ExtractionConsent: c.ExtractionConsent, CreatedAt: ts(c.CreatedAt),
		Redacted: c.RedactedAt.Valid, ExtractionJobId: pg.UUIDOrNil(c.ExtractionJobID),
		EditedAt: pg.TimePtr(c.EditedAt), WithdrawnAt: pg.TimePtr(c.WithdrawnAt),
	}
	if handle != "" {
		out.AuthorHandle = &handle
	}
	return out
}

func toStatement(s db.Statement, superseded bool) api.Statement {
	canon := s.ID
	if s.CanonicalID.Valid {
		canon = s.CanonicalID.UUID
	}
	return api.Statement{
		Id: s.ID, CanonicalId: canon, Text: s.Text, Kind: api.StatementKind(s.Kind), Language: s.Language,
		Granularity: api.GranularityLayer(s.Granularity), Scope: toMap(s.Scope), Structured: toMap(s.Structured),
		Status: api.EditorialStatus(s.Status), Version: int(s.Version), RevisionReason: pg.StrPtr(s.RevisionReason),
		CreatedBy: pg.UUIDOrNil(s.CreatedBy), CreatedAt: ts(s.CreatedAt), Supersedes: pg.UUIDOrNil(s.Supersedes),
		Superseded: superseded,
	}
}

func toSource(s db.Source) api.Source {
	return api.Source{
		Id: s.ID, SourceType: s.SourceType, HierarchyLevel: intPtr2(s.HierarchyLevel), Title: s.Title,
		Publisher: pg.StrPtr(s.Publisher), Uri: pg.StrPtr(s.Uri), PublishedAt: pg.TimePtr(s.PublishedAt),
		RetrievedAt: pg.TimePtr(s.RetrievedAt), Citation: toMap(s.Citation), CorrectionStatus: s.CorrectionStatus,
		CreatedAt: ts(s.CreatedAt),
	}
}

func toInference(i db.Inference, premises []uuid.UUID, values []uuid.UUID) api.Inference {
	if premises == nil {
		premises = []uuid.UUID{}
	}
	if values == nil {
		values = []uuid.UUID{}
	}
	return api.Inference{
		Id: i.ID, DebateId: i.DebateID, Scheme: i.Scheme, SchemeVersion: i.SchemeVersion, PremiseIds: premises,
		ConclusionId: i.ConclusionID, WarrantId: pg.UUIDOrNil(i.WarrantID), Qualifier: toMap(i.Qualifier),
		ReviewStatus: api.ReviewStatus(i.ReviewStatus), CreatedBy: pg.UUIDOrNil(i.CreatedBy),
		AssistantTrace: toMapPtr(i.AssistantTrace), ValueIds: values, CreatedAt: ts(i.CreatedAt),
	}
}

func toConflict(c db.Conflict) api.Conflict {
	return api.Conflict{
		Id: c.ID, DebateId: c.DebateID, Kind: api.ConflictKind(c.Kind),
		SourceInferenceId: pg.UUIDOrNil(c.SourceInferenceID), SourceStatementId: pg.UUIDOrNil(c.SourceStatementID),
		TargetStatementId: pg.UUIDOrNil(c.TargetStatementID), TargetInferenceId: pg.UUIDOrNil(c.TargetInferenceID),
		ReviewStatus: api.ReviewStatus(c.ReviewStatus), Rationale: pg.StrPtr(c.Rationale),
		CriticalQuestionId: pg.UUIDOrNil(c.CriticalQuestionID), CreatedBy: pg.UUIDOrNil(c.CreatedBy),
		ReviewedBy: pg.UUIDOrNil(c.ReviewedBy), CreatedAt: ts(c.CreatedAt),
	}
}

// toCQ localizes catalog questions to lang; custom questions keep their wording.
func toCQ(lang string, q db.CriticalQuestion) api.CriticalQuestion {
	return api.CriticalQuestion{
		Id: q.ID, InferenceId: pg.UUIDOrNil(q.InferenceID), Scheme: q.Scheme, CatalogId: pg.StrPtr(q.CatalogID),
		Prompt: cqPrompt(lang, q), Status: api.CriticalQuestionStatus(q.Status), AnswerStatementId: pg.UUIDOrNil(q.AnswerStatementID),
		AnsweredBy: pg.UUIDOrNil(q.AnsweredBy), AnswerAssessment: api.CriticalQuestionAnswerAssessment(q.AnswerAssessment),
		TaskId: pg.UUIDOrNil(q.TaskID), CreatedAt: ts(q.CreatedAt),
	}
}

func toSuggestion(s db.Suggestion) api.Suggestion {
	out := api.Suggestion{
		Id: s.ID, ContributionId: s.ContributionID, JobId: s.JobID, Kind: api.SuggestionKind(s.Kind), Ref: s.Ref,
		Payload: toMap(s.Payload), Provenance: toMap(s.Provenance), Status: api.SuggestionStatus(s.Status),
		ResultId: pg.UUIDOrNil(s.ResultID), ReviewedBy: pg.UUIDOrNil(s.ReviewedBy), ReviewedAt: pg.TimePtr(s.ReviewedAt),
		ReviewNote: pg.StrPtr(s.ReviewNote), CreatedAt: ts(s.CreatedAt),
	}
	if s.Confidence.Valid {
		c := s.Confidence.Float64
		out.Confidence = &c
	}
	return out
}

func toTask(t db.ResearchTask) api.ResearchTask {
	return api.ResearchTask{
		Id: t.ID, DebateId: t.DebateID, Title: t.Title, Description: t.Description, ClosureCriteria: t.ClosureCriteria,
		Status: api.ResearchTaskStatus(t.Status), OwnerId: pg.UUIDOrNil(t.OwnerID), DueAt: pg.TimePtr(t.DueAt),
		CreatedBy: t.CreatedBy, CreatedAt: ts(t.CreatedAt),
	}
}

func toJob(j db.Job) api.Job {
	return api.Job{
		Id: j.ID, Kind: j.Kind, Status: api.JobStatus(j.Status), Attempts: int(j.Attempts), MaxAttempts: int(j.MaxAttempts),
		LastError: pg.StrPtr(j.LastError), Result: toMapPtr(j.Result), CreatedAt: ts(j.CreatedAt), UpdatedAt: ts(j.UpdatedAt),
	}
}

func toRelation(r db.StatementRelation) api.StatementRelation {
	return api.StatementRelation{
		Id: r.ID, Kind: api.StatementRelationKind(r.Kind), FromId: r.FromID, ToId: r.ToID,
		ReviewStatus: api.ReviewStatus(r.ReviewStatus), Evidence: toMap(r.Evidence), CreatedAt: ts(r.CreatedAt),
	}
}

func toValueProfile(v db.ValueProfile) api.ValueProfile {
	var pr []uuid.UUID
	_ = json.Unmarshal(v.Priorities, &pr)
	if pr == nil {
		pr = []uuid.UUID{}
	}
	return api.ValueProfile{Id: v.ID, Name: v.Name, Priorities: pr, Context: toMapPtr(v.Context),
		OwnerId: pg.UUIDOrNil(v.OwnerID), IsPublic: v.IsPublic, CreatedAt: ts(v.CreatedAt)}
}

func toUser(u db.AppUser) api.User {
	return api.User{Id: u.ID, Handle: u.Handle, Role: string(u.Role), CreatedAt: ts(u.CreatedAt)}
}

func cqPrompt(lang string, q db.CriticalQuestion) string {
	return domain.CQPrompt(q.CatalogID.String, lang, q.Prompt)
}
