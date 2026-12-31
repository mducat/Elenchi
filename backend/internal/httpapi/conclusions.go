package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	api "elenchi/internal/apigen"
	"elenchi/internal/db"
	"elenchi/internal/events"
	"elenchi/internal/i18n"
	"elenchi/internal/notify"
	"elenchi/internal/pg"
	"elenchi/internal/snapshot"
	"elenchi/internal/store"
	"elenchi/internal/synthesis"
)

// A debate is concluded on its synthesis, which is kept with its date. Nothing changes in it from
// then on, until somebody who has something new to say opens it again. It may then be concluded
// once more, on another synthesis: every one of them can still be read.

func errDebateConcluded() error {
	return errConflict("debate_concluded", "this debate is concluded: reopen it to add something")
}

func errModelsOnly() error {
	return errForbidden("models_only", "only language models write in this debate, until it is opened to people")
}

func errDebateArchived() error {
	return errConflict("debate_archived", "this debate is archived: nothing changes in it any more")
}

// frozen says why nothing changes in a debate, if so.
func frozen(d db.Debate) error {
	if d.ArchivedAt.Valid {
		return errDebateArchived()
	}
	if d.ConcludedAt.Valid {
		return errDebateConcluded()
	}
	return nil
}

// unconcluded is a debate that the caller may read and in which things may change.
func (s *Server) unconcluded(ctx context.Context, id uuid.UUID) (db.Debate, error) {
	d, err := s.readableDebate(ctx, id)
	if err == nil {
		err = frozen(d)
	}
	return d, err
}

// openDebate is one in which people may write.
func (s *Server) openDebate(ctx context.Context, id uuid.UUID) (db.Debate, error) {
	d, err := s.unconcluded(ctx, id)
	if err == nil && modelsOnly(d) {
		err = errModelsOnly()
	}
	return d, err
}

// debateRoute matches what is addressed to something in a debate.
var debateRoute = regexp.MustCompile(`^/api/v1/debates/([0-9a-fA-F-]{36})/(.+)$`)

// ownBusiness is what somebody can do about a debate at any time, since it changes nothing in it or takes back what is theirs,
// and what moderation does.
func ownBusiness(method, path string) bool {
	return path == "moderation" || path == "own-view" || path == "visit" || strings.HasPrefix(path, "points/") && strings.HasSuffix(path, "/choice") ||
		path == "side" && method == http.MethodDelete || strings.HasPrefix(path, "documents/") && (method == http.MethodDelete || strings.HasSuffix(path, "/agents"))
}

// refuseClosed refuses whatever would change something in a concluded debate, or in one where only
// models write except its settings, its wordings, its first step, its sub-questions, the exchanges of agents, the way out that they look for, its calculation, that visitors criticise as well, what they checked or started from and the documents added for them, before any handler
// runs. What somebody accepts, answers for themselves, or takes as their view on a point, is not in the debate, nor are its themes, nor what the pages that it cites have become, and a document can be deleted, or kept from agents, at any time, as a side can stop being shown. Requests that name their debate in their body
// are refused by their handler, which calls openDebate. So are those about predictions, whose date can come after the conclusion.
// In an archived debate, only what somebody keeps for themselves or takes back can change, besides what moderation does.
func (s *Server) refuseClosed(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions || strings.HasSuffix(r.URL.Path, "/acceptance") {
			next.ServeHTTP(w, r)
			return
		}
		var err error
		if m := debateRoute.FindStringSubmatch(r.URL.Path); m != nil {
			if id, bad := uuid.Parse(m[1]); bad == nil && !ownBusiness(r.Method, m[2]) {
				switch {
				case m[2] == "conclusions" || m[2] == "reopening" || m[2] == "themes" || strings.HasPrefix(m[2], "watches") || strings.HasPrefix(m[2], "predictions"):
					var d db.Debate
					if d, err = s.readableDebate(r.Context(), id); err == nil && d.ArchivedAt.Valid {
						err = errDebateArchived()
					}
				case m[2] == "settings" || strings.HasPrefix(m[2], "wordings") || m[2] == "arguing" || strings.HasPrefix(m[2], "exchanges") || strings.HasPrefix(m[2], "subquestions") || strings.HasPrefix(m[2], "resolutions") || strings.HasPrefix(m[2], "calculation") || strings.HasPrefix(m[2], "checks") || strings.HasPrefix(m[2], "situation") || m[2] == "documents" || m[2] == "documents/page":
					_, err = s.unconcluded(r.Context(), id)
				default:
					_, err = s.openDebate(r.Context(), id)
				}
			}
		} else if m := objectRoute.FindStringSubmatch(r.URL.Path); m != nil {
			if id, bad := uuid.Parse(m[2]); bad == nil {
				err = s.objectOpen(r.Context(), routeKind[m[1]], id)
			}
		}
		if err != nil {
			mapError(s.Log, w, r, err)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// objectOpen refuses to change an object whose debates are all closed to people. A claim can still change
// for another debate that it belongs to: the synthesis keeps its former words.
func (s *Server) objectOpen(ctx context.Context, kind string, id uuid.UUID) error {
	debates, err := s.Store.Q.DebatesOfObject(ctx, db.DebatesOfObjectParams{Kind: kind, ID: id})
	if err != nil || len(debates) == 0 {
		return err
	}
	open, err := s.Store.Q.AnyOpen(ctx, debates)
	if err == nil && !open.Unconcluded && open.Archived {
		err = errDebateArchived()
	} else if err == nil && !open.Unconcluded {
		err = errDebateConcluded()
	} else if err == nil && !open.ToPeople {
		err = errModelsOnly()
	}
	return err
}

// synthesized is a synthesis with the state of the debate that it was made from, where its words are.
type synthesized struct {
	synthesis.Content
	from   *snapshot.Snapshot
	hash   string
	stored []byte // the snapshot, as it is hashed
}

// oldestFirst puts what a debate holds in the order it was written, which is kept wherever nothing
// else decides.
func oldestFirst(snap *snapshot.Snapshot, written []db.ListDebateAuthorshipRow) {
	age := map[string]int{}
	for i, w := range written {
		age[w.ID.String()] = i
	}
	slices.SortStableFunc(snap.Statements, func(a, b snapshot.Statement) int { return age[a.ID] - age[b.ID] })
	slices.SortStableFunc(snap.Inferences, func(a, b snapshot.Inference) int { return age[a.ID] - age[b.ID] })
	slices.SortStableFunc(snap.Conflicts, func(a, b snapshot.Conflict) int { return age[a.ID] - age[b.ID] })
}

// synthesize makes the synthesis of a debate as it is now.
func synthesize(ctx context.Context, q *db.Queries, debate uuid.UUID) (synthesized, error) {
	var out synthesized
	snap, err := store.LoadSnapshot(ctx, q, debate)
	if err != nil {
		return out, err
	}
	if out.hash, out.stored, err = snap.Hash(); err != nil {
		return out, err
	}
	written, err := q.ListDebateAuthorship(ctx, debate)
	if err != nil {
		return out, err
	}
	oldestFirst(snap, written)
	out.from = snap
	if out.Content, err = synthesis.Read(ctx, snap); err != nil {
		return out, err
	}
	tasks, err := q.ListDebateTasks(ctx, debate)
	if err != nil {
		return out, err
	}
	for _, t := range tasks {
		if !over(t.ResearchTask) {
			out.Research = append(out.Research, t.ResearchTask.ID.String())
		}
	}
	people, err := q.ListDebatePeople(ctx, debate)
	for _, p := range people {
		out.People = append(out.People, p.ID.String())
	}
	return out, err
}

// keptSynthesis gives the synthesis of one conclusion.
func (s *Server) keptSynthesis(ctx context.Context, debate uuid.UUID, number int) (synthesized, error) {
	out := synthesized{from: &snapshot.Snapshot{}}
	row, err := s.Store.Q.GetConclusion(ctx, db.GetConclusionParams{DebateID: debate, Number: int32(number)})
	if err != nil {
		return out, err
	}
	out.hash = row.ContentHash
	if err := json.Unmarshal(row.Words, out.from); err != nil {
		return out, err
	}
	return out, json.Unmarshal(row.Content, &out.Content)
}

func (s *Server) GetDebateSynthesis(ctx context.Context, req api.GetDebateSynthesisRequestObject) (api.GetDebateSynthesisResponseObject, error) {
	d, err := s.readableDebate(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	rows, err := s.Store.Q.ListConclusions(ctx, d.ID)
	if err != nil {
		return nil, err
	}
	past := []api.Conclusion{}
	for _, c := range rows {
		past = append(past, api.Conclusion{Number: int(c.Number), ConcludedAt: ts(c.ConcludedAt), ConcludedBy: c.ConcludedBy,
			ReopenedAt: pg.TimePtr(c.ReopenedAt), ReopenedBy: pg.StrPtr(c.ReopenedBy), ReopenedFor: pg.StrPtr(c.ReopenedFor)})
	}
	var kept *api.Conclusion
	if n := req.Params.Number; n != nil {
		i := slices.IndexFunc(past, func(c api.Conclusion) bool { return c.Number == *n })
		if i < 0 {
			return nil, errNotFound("synthesis")
		}
		kept = &past[i]
	} else if d.ConcludedAt.Valid {
		kept = &past[0]
	}
	var read synthesized
	if kept == nil {
		read, err = synthesize(ctx, s.Store.Q, d.ID)
	} else {
		read, err = s.keptSynthesis(ctx, d.ID, kept.Number)
	}
	if err != nil {
		return nil, err
	}
	out, err := s.synthesisView(ctx, d, read)
	if err != nil {
		return nil, err
	}
	out.Conclusion, out.Conclusions, out.Question = kept, past, d.Question
	if kept != nil {
		wordings, err := s.Store.Q.ListQuestionWordings(ctx, d.ID)
		if err != nil {
			return nil, err
		}
		for _, w := range wordings {
			if !ts(w.Since).After(kept.ConcludedAt) || w.Number == 1 {
				out.Question = w.Text
			}
		}
	}
	return api.GetDebateSynthesis200JSONResponse(out), nil
}

func parseIDs(ids []string) []uuid.UUID {
	out := make([]uuid.UUID, len(ids))
	for i, id := range ids {
		out[i] = uuid.MustParse(id)
	}
	return out
}

// synthesisView puts words on a synthesis: those of its day, except what moderation hid since.
func (s *Server) synthesisView(ctx context.Context, d db.Debate, read synthesized) (api.Synthesis, error) {
	// Package synthesis owns the shape; the generated type has the same names for it.
	out := api.Synthesis{SnapshotHash: read.hash, People: []string{}, Claims: []api.SynthesisClaim{}, Prompts: map[string]string{},
		Sources: []api.Source{}, Research: []api.ResearchRef{}}
	b, err := json.Marshal(read.Content)
	if err != nil {
		return out, err
	}
	if err := json.Unmarshal(b, &out); err != nil {
		return out, err
	}

	claims, questions := read.Named()
	s.maskSnapshot(ctx, s.Store.Q, read.from)
	statements, at := read.from.StatementByID(), map[uuid.UUID]int{}
	var ids []uuid.UUID
	for i, id := range claims {
		st := statements[id]
		c := api.SynthesisClaim{Id: uuid.MustParse(id), CanonicalId: uuid.MustParse(st.CanonicalID), Text: st.Text, Kind: api.StatementKind(st.Kind), Sources: []api.SourceRef{}}
		out.Claims, ids, at[c.Id] = append(out.Claims, c), append(ids, c.Id), i
	}
	given := map[[2]string]bool{}
	for _, l := range read.from.Sources {
		given[[2]string{l.StatementID, l.SourceID}] = true
	}
	sources, err := s.Store.Q.ListSourcesOfClaims(ctx, ids)
	if err != nil {
		return out, err
	}
	for _, l := range sources {
		if !given[[2]string{l.ClaimID.String(), l.Source.ID.String()}] { // since then
			continue
		}
		c := &out.Claims[at[l.ClaimID]]
		if !slices.ContainsFunc(c.Sources, func(x api.SourceRef) bool { return x.Id == l.Source.ID }) {
			c.Sources = append(c.Sources, api.SourceRef{Id: l.Source.ID, Role: l.Role})
		}
		if !slices.ContainsFunc(out.Sources, func(x api.Source) bool { return x.Id == l.Source.ID }) {
			out.Sources = append(out.Sources, toSource(l.Source))
		}
	}

	asked, err := s.Store.Q.ListCriticalQuestions(ctx, parseIDs(questions))
	if err != nil {
		return out, err
	}
	for _, q := range asked {
		out.Prompts[q.ID.String()] = cqPrompt(i18n.FromContext(ctx), q)
	}
	tasks, err := s.Store.Q.ListDebateTasks(ctx, d.ID)
	if err != nil {
		return out, err
	}
	for _, t := range tasks {
		if slices.Contains(read.Research, t.ResearchTask.ID.String()) {
			out.Research = append(out.Research, api.ResearchRef{Id: t.ResearchTask.ID, Title: t.ResearchTask.Title})
		}
	}
	people := parseIDs(read.People)
	users, err := s.Store.Q.ListHandles(ctx, people)
	if err != nil {
		return out, err
	}
	for _, id := range people { // in the order they came
		if i := slices.IndexFunc(users, func(u db.ListHandlesRow) bool { return u.ID == id }); i >= 0 && !strings.HasPrefix(users[i].Handle, "deleted-") {
			out.People = append(out.People, users[i].Handle)
		}
	}
	return out, nil
}

func (s *Server) ConcludeDebate(ctx context.Context, req api.ConcludeDebateRequestObject) (api.ConcludeDebateResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	d, err := s.readableDebate(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	if !s.debateView(ctx, d).CanConclude {
		return nil, errForbidden("cannot_conclude", "the rules of this debate do not let you conclude it")
	}
	var number int32
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		d, err := q.LockDebate(ctx, d.ID)
		if err != nil {
			return err
		}
		if err := frozen(d); err != nil {
			return err
		}
		read, err := synthesize(ctx, q, d.ID)
		if err != nil {
			return err
		}
		if read.hash != req.Body.SnapshotHash {
			return errConflict("debate_changed", "the debate changed since: read its synthesis again")
		}
		if !read.Counts.Reviewed() {
			return errUnprocessable("nothing_to_conclude", "no argument nor objection was reviewed yet")
		}
		content, err := json.Marshal(read.Content)
		if err != nil {
			return err
		}
		snap, err := q.InsertSnapshot(ctx, db.InsertSnapshotParams{ID: uuid.New(), DebateID: d.ID, ContentHash: read.hash, Content: read.stored})
		if err != nil {
			return err
		}
		now := pgtype.Timestamptz{Time: time.Now(), Valid: true}
		if number, err = q.CreateConclusion(ctx, db.CreateConclusionParams{DebateID: d.ID, SnapshotID: snap.ID, Content: content, ConcludedBy: u.ID, ConcludedAt: now}); err != nil {
			return err
		}
		if err := q.SetDebateConcluded(ctx, db.SetDebateConcludedParams{ID: d.ID, ConcludedAt: now}); err != nil {
			return err
		}
		if err := stopExchanges(ctx, q, d); err != nil {
			return err
		}
		return tellEverybody(ctx, q, d.ID, u.ID, notify.DebateConcluded, events.DebateConcluded, number)
	})
	if err != nil {
		return nil, err
	}
	return api.ConcludeDebate201JSONResponse{Number: int(number)}, nil
}

func (s *Server) ReopenDebate(ctx context.Context, req api.ReopenDebateRequestObject) (api.ReopenDebateResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	d, err := s.readableDebate(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	if !s.debateView(ctx, d).CanReopen {
		return nil, errForbidden("cannot_reopen", "the rules of this debate do not let you reopen it")
	}
	reason := strings.TrimSpace(req.Body.Reason)
	if len([]rune(reason)) < minReason {
		return nil, errUnprocessable("reason_required", "say what is new (≥ 10 characters)")
	}
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		d, err := q.LockDebate(ctx, req.DebateId)
		if err != nil {
			return err
		}
		if d.ArchivedAt.Valid {
			return errDebateArchived()
		}
		if !d.ConcludedAt.Valid {
			return errConflict("not_concluded", "this debate is already open")
		}
		number, err := q.ReopenConclusion(ctx, db.ReopenConclusionParams{DebateID: d.ID, ReopenedBy: u.ID, Reason: reason})
		if err != nil {
			return err
		}
		if err := q.SetDebateConcluded(ctx, db.SetDebateConcludedParams{ID: d.ID}); err != nil {
			return err
		}
		return tellEverybody(ctx, q, d.ID, u.ID, notify.DebateReopened, events.DebateReopened, number)
	})
	if err != nil {
		return nil, err
	}
	return api.ReopenDebate204Response{}, nil
}

// tellEverybody records that a debate was concluded, reopened or its question reworded, and tells whoever took part in it.
func tellEverybody(ctx context.Context, q *db.Queries, debate, actor uuid.UUID, notification, event string, number int32) error {
	people, err := q.ListDebatePeople(ctx, debate)
	if err != nil {
		return err
	}
	for _, p := range people {
		if err := notify.Send(ctx, q, notify.Notification{To: pg.UUID(p.ID), Type: notification, DebateID: debate,
			SubjectType: "debate", SubjectID: debate, Actor: pg.UUID(actor)}); err != nil {
			return err
		}
	}
	return events.Append(ctx, q, service, events.Event{Type: event, AggregateType: "debate", AggregateID: debate,
		Actor: pg.UUID(actor), Payload: map[string]any{"number": number}})
}
