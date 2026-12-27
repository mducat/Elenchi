// Package events appends domain events (App. B) to the append-only domain_event table.
// Payloads carry identifiers and enums only — never free text or personal data,
// because the log is immutable (App. B, §12.8).
package events

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"

	"elenchi/internal/db"
	"elenchi/internal/pg"
	"elenchi/internal/trace"
)

// Event type names (App. B).
const (
	ContributionCreated         = "ContributionCreated"
	ContributionEdited          = "ContributionEdited"
	ContributionWithdrawn       = "ContributionWithdrawn"
	ContributionPutBack         = "ContributionPutBack"
	ExtractionJobQueued         = "ExtractionJobQueued"
	ExtractionProposalGenerated = "ExtractionProposalGenerated"
	ExtractionProposalReviewed  = "ExtractionProposalReviewed"
	StatementCreated            = "StatementCreated"
	StatementRevised            = "StatementRevised"
	StatementMerged             = "StatementMerged"
	RepeatProposed              = "RepeatProposed"
	RepeatRejected              = "RepeatRejected"
	RepeatWithdrawn             = "RepeatWithdrawn"
	StatementSeparated          = "StatementSeparated"
	StatementLinked             = "StatementLinked"
	StatementUnlinked           = "StatementUnlinked"
	SourceAttached              = "SourceAttached"
	InferenceProposed           = "InferenceProposed"
	InferenceReviewed           = "InferenceReviewed"
	PremiseSchemeSet            = "PremiseSchemeSet"
	ConflictProposed            = "ConflictProposed"
	ConflictValidated           = "ConflictValidated"
	ConflictRejected            = "ConflictRejected"
	ReviewContested             = "ReviewContested"
	ProposalWithdrawn           = "ProposalWithdrawn"
	ProposalPutBack             = "ProposalPutBack"
	CriticalQuestionAnswered    = "CriticalQuestionAnswered"
	CriticalQuestionAssessed    = "CriticalQuestionAssessed"
	ResearchTaskCreated         = "ResearchTaskCreated"
	ResearchTaskEnded           = "ResearchTaskEnded"
	ResearchTaskResumed         = "ResearchTaskResumed"
	EvaluationRequested         = "EvaluationRequested"
	EvaluationComputed          = "EvaluationComputed"
	ModerationReportCreated     = "ModerationReportCreated"
	ModerationActionRecorded    = "ModerationActionRecorded"
	DebateSettingsChanged       = "DebateSettingsChanged"
	DebateCreated               = "DebateCreated"
	DebateAnswerAdded           = "DebateAnswerAdded"
	DebateAnswerRemoved         = "DebateAnswerRemoved"
	ConceptAdded                = "ConceptAdded"
	ConceptRemoved              = "ConceptRemoved"
	MeaningAdded                = "MeaningAdded"
	MeaningRemoved              = "MeaningRemoved"
	ConceptUseSet               = "ConceptUseSet"
	DebateConcluded             = "DebateConcluded"
	DebateReopened              = "DebateReopened"
	QuestionReworded            = "QuestionReworded"
	DebateThemesChosen          = "DebateThemesChosen"
	IdeaOpened                  = "IdeaOpened"
	IdeaClosed                  = "IdeaClosed"
	IdeaNamed                   = "IdeaNamed"
	IdeaNameRemoved             = "IdeaNameRemoved"
	IdeaDefined                 = "IdeaDefined"
	ExpressionDismissed         = "ExpressionDismissed"
	ExpressionProposedAgain     = "ExpressionProposedAgain"
	UserExportRequested         = "UserExportRequested"
	UserDeletionRequested       = "UserDeletionRequested"
)

// SchemaVersion of event payloads.
const SchemaVersion = 1

// Event is a domain event to append.
type Event struct {
	Type          string
	AggregateType string
	AggregateID   uuid.UUID
	Actor         uuid.NullUUID
	CorrelationID string
	Payload       map[string]any
}

// Append writes an event using q, which should be bound to the same transaction
// as the state change ("every structural relation mutation emits a versioning event", §4.8).
func Append(ctx context.Context, q *db.Queries, service string, e Event) error {
	if e.CorrelationID == "" {
		e.CorrelationID = trace.TraceID(ctx) // joins events with logs and jobs of the same action
	}
	payload := []byte("{}")
	if e.Payload != nil {
		b, err := json.Marshal(e.Payload)
		if err != nil {
			return err
		}
		payload = b
	}
	return q.AppendEvent(ctx, db.AppendEventParams{
		ID:            uuid.New(),
		Type:          e.Type,
		AggregateType: e.AggregateType,
		AggregateID:   e.AggregateID,
		SchemaVersion: SchemaVersion,
		ActorID:       e.Actor,
		Service:       service,
		CorrelationID: pg.Text(e.CorrelationID),
		Payload:       payload,
	})
}
