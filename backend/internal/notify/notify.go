// Package notify records notifications for the people a change concerns. A
// notification stores identifiers only; text is resolved when it is read.
package notify

import (
	"context"

	"github.com/google/uuid"

	"elenchi/internal/db"
)

const (
	Objection         = "OBJECTION"          // someone objected to your statement or argument
	QuestionAnswered  = "QUESTION_ANSWERED"  // a critical question on your argument was answered
	AnswerAssessed    = "ANSWER_ASSESSED"    // someone judged your answer
	ProposalValidated = "PROPOSAL_VALIDATED" // what you proposed was validated
	ProposalRejected  = "PROPOSAL_REJECTED"  // … or rejected as malformed / off target
	BreakdownReady    = "BREAKDOWN_READY"    // the proposed breakdown of your post is ready
	Reply             = "REPLY"              // someone answered your post, or a claim of yours
	ResearchEnded     = "RESEARCH_ENDED"     // someone ended a research you started
	DebateConcluded   = "DEBATE_CONCLUDED"   // a debate you took part in was concluded
	DebateReopened    = "DEBATE_REOPENED"    // … or opened again
	QuestionReworded  = "QUESTION_REWORDED"  // the question of a debate you took part in was reworded
	WordingProposed   = "WORDING_PROPOSED"   // someone proposed other words for the question you asked, or your answer to one
	ClaimRepeats      = "CLAIM_REPEATS"      // your claim was confirmed to say the same as another, which stands for it
	YourTurn          = "YOUR_TURN"          // agents wait for what you say for the side that you hold
	FactChanged       = "FACT_CHANGED"       // a page that a debate you follow cites is not what it was
	FactDue           = "FACT_DUE"           // a fact of a debate you follow comes to the day that it names
	PredictionDue     = "PREDICTION_DUE"     // the date of a prediction whose page you asked to open has come
	Moderation        = "MODERATION"         // a moderation action or appeal decision concerns you
)

// Notification is one thing to tell one person.
type Notification struct {
	To          uuid.NullUUID
	Type        string
	DebateID    uuid.UUID
	SubjectType string // statement | inference | conflict | critical_question | research_task | contribution | debate | moderation_action
	SubjectID   uuid.UUID
	Actor       uuid.NullUUID
}

// Send stores n unless there is no recipient or the recipient caused it.
func Send(ctx context.Context, q *db.Queries, n Notification) error {
	if !n.To.Valid || (n.Actor.Valid && n.Actor.UUID == n.To.UUID) {
		return nil
	}
	debate := uuid.NullUUID{UUID: n.DebateID, Valid: n.DebateID != uuid.Nil}
	return q.CreateNotification(ctx, db.CreateNotificationParams{
		ID: uuid.New(), UserID: n.To.UUID, Type: n.Type, DebateID: debate,
		SubjectType: n.SubjectType, SubjectID: n.SubjectID, ActorID: n.Actor,
	})
}
