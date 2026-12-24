package httpapi

import (
	"context"
	"strings"

	"github.com/google/uuid"

	api "elenchi/internal/apigen"
	"elenchi/internal/db"
	"elenchi/internal/events"
	"elenchi/internal/notify"
	"elenchi/internal/pg"
)

// A research is what somebody asks to look for, most often to answer a question left open on an
// argument. Anybody who takes part ends it, saying what was found or why it is given up, and
// anybody takes it up again.

func (s *Server) CreateTask(ctx context.Context, req api.CreateTaskRequestObject) (api.CreateTaskResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	b := req.Body
	if _, err := s.openDebate(ctx, b.DebateId); err != nil {
		return nil, err
	}
	title, until := strings.TrimSpace(b.Title), strings.TrimSpace(b.ClosureCriteria)
	if title == "" || until == "" {
		return nil, errUnprocessable("research_incomplete", "say what to look for, and when it will be found")
	}
	desc := ""
	if b.Description != nil {
		desc = *b.Description
	}
	var t db.ResearchTask
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		var err error
		t, err = q.CreateResearchTask(ctx, db.CreateResearchTaskParams{
			ID: uuid.New(), DebateID: b.DebateId, Title: title, Description: desc,
			ClosureCriteria: until, OwnerID: pg.UUIDPtr(b.OwnerId), DueAt: pg.Time(b.DueAt), CreatedBy: u.ID,
		})
		if err != nil {
			return err
		}
		if b.CriticalQuestionId != nil {
			cq, err := q.GetCriticalQuestion(ctx, *b.CriticalQuestionId)
			if err != nil {
				return err
			}
			if cq.InferenceID.Valid {
				inf, err := q.GetInference(ctx, cq.InferenceID.UUID)
				if err != nil {
					return err
				}
				if inf.DebateID != b.DebateId {
					return errUnprocessable("debate_mismatch", "critical question belongs to another debate")
				}
			}
			linked, err := q.LinkCriticalQuestionTask(ctx, db.LinkCriticalQuestionTaskParams{ID: cq.ID, TaskID: pg.UUID(t.ID)})
			if err != nil {
				return err
			}
			if linked == 0 {
				return errConflict("already_searched", "a research was already started on this question")
			}
		}
		return events.Append(ctx, q, service, events.Event{Type: events.ResearchTaskCreated, AggregateType: "research_task",
			AggregateID: t.ID, Actor: pg.UUID(u.ID), Payload: map[string]any{"critical_question_id": b.CriticalQuestionId}})
	})
	if err != nil {
		return nil, err
	}
	return api.CreateTask201JSONResponse(toTask(t)), nil
}

func (s *Server) ListDebateTasks(ctx context.Context, req api.ListDebateTasksRequestObject) (api.ListDebateTasksResponseObject, error) {
	if _, err := s.readableDebate(ctx, req.DebateId); err != nil {
		return nil, err
	}
	rows, err := s.Store.Q.ListDebateTasks(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	out := make([]api.ResearchTask, 0, len(rows))
	for _, r := range rows {
		t := toTask(r.ResearchTask)
		if r.Outcome.Valid {
			t.Outcome = &api.ResearchOutcome{Status: api.ResearchOutcomeStatus(r.Outcome.TaskStatus), Note: r.Note.String,
				Author: r.EndedBy.String, CreatedAt: ts(r.EndedAt)}
		}
		out = append(out, t)
	}
	return api.ListDebateTasks200JSONResponse(out), nil
}

// changeTask does something to a research, which nobody else changes meanwhile.
func (s *Server) changeTask(ctx context.Context, id uuid.UUID, do func(q *db.Queries, t db.ResearchTask, u db.AppUser, over bool) error) error {
	u, err := requireUser(ctx)
	if err != nil {
		return err
	}
	return s.Store.InTx(ctx, func(q *db.Queries) error {
		t, err := q.LockTask(ctx, id)
		if err != nil {
			return err
		}
		return do(q, t, u, over(t))
	})
}

// over tells whether nobody looks for it any more.
func over(t db.ResearchTask) bool {
	return t.Status == db.TaskStatusDONE || t.Status == db.TaskStatusABANDONED
}

func (s *Server) EndTask(ctx context.Context, req api.EndTaskRequestObject) (api.EndTaskResponseObject, error) {
	note := strings.TrimSpace(req.Body.Note)
	if len([]rune(note)) < minReason {
		return nil, errUnprocessable("outcome_required", "say what was found, or why this research is given up (≥ 10 characters)")
	}
	status := db.TaskStatus(req.Body.Status)
	err := s.changeTask(ctx, req.TaskId, func(q *db.Queries, t db.ResearchTask, u db.AppUser, over bool) error {
		if over {
			return errConflict("research_over", "somebody ended this research meanwhile")
		}
		if err := q.SetTaskStatus(ctx, db.SetTaskStatusParams{ID: t.ID, Status: status}); err != nil {
			return err
		}
		if err := q.AddResearchOutcome(ctx, db.AddResearchOutcomeParams{
			ID: uuid.New(), TaskID: t.ID, Status: status, Note: note, CreatedBy: u.ID,
		}); err != nil {
			return err
		}
		if err := notify.Send(ctx, q, notify.Notification{To: pg.UUID(t.CreatedBy), Type: notify.ResearchEnded, DebateID: t.DebateID,
			SubjectType: "research_task", SubjectID: t.ID, Actor: pg.UUID(u.ID)}); err != nil {
			return err
		}
		return events.Append(ctx, q, service, events.Event{Type: events.ResearchTaskEnded, AggregateType: "research_task",
			AggregateID: t.ID, Actor: pg.UUID(u.ID), Payload: map[string]any{"status": status}})
	})
	if err != nil {
		return nil, err
	}
	return api.EndTask204Response{}, nil
}

func (s *Server) ResumeTask(ctx context.Context, req api.ResumeTaskRequestObject) (api.ResumeTaskResponseObject, error) {
	err := s.changeTask(ctx, req.TaskId, func(q *db.Queries, t db.ResearchTask, u db.AppUser, over bool) error {
		if !over {
			return nil
		}
		if err := q.SetTaskStatus(ctx, db.SetTaskStatusParams{ID: t.ID, Status: db.TaskStatusOPEN}); err != nil {
			return err
		}
		return events.Append(ctx, q, service, events.Event{Type: events.ResearchTaskResumed, AggregateType: "research_task",
			AggregateID: t.ID, Actor: pg.UUID(u.ID)})
	})
	if err != nil {
		return nil, err
	}
	return api.ResumeTask204Response{}, nil
}
