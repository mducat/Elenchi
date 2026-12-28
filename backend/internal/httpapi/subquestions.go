package httpapi

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	api "elenchi/internal/apigen"
	"elenchi/internal/auth"
	"elenchi/internal/db"
	"elenchi/internal/pg"
)

// A debate of models can open sub-questions. Each is a debate of its own, with its camps, its agents and its
// summary, and is read from the one that it comes from. The moderator proposes them: a person opens them, and
// asks for the summary of the first debate to take up what they came to. If who started the exchange let it, the
// moderator also opens one by itself, once in the debate: the exchange waits for it, whoever runs its agents runs
// those of the sub-question first, and what it came to is there for the turns that follow. A sub-question has none
// of its own.

const (
	maxQuestions  = 3   // proposed, that wait for a person
	mostWithWords = 200 // turns of an exchange, once its summary was brought up to date
	asideTurns    = 16  // of the sub-question that a moderator opens
)

// summaryOf gives the last summary of an exchange, and the number of its turn, or "" while there is none.
func summaryOf(x api.LLMExchange) (string, int) {
	number := 0
	if x.UpdatesAfter != nil { // until there is another
		number = *x.UpdatesAfter
	}
	if n := len(x.Turns); x.EndedAt != nil && n > 1 && *x.EndReason != api.ExchangeStopped && x.Turns[n-1].Role == api.RoleModerator {
		number = n
	}
	if number == 0 || number > len(x.Turns) || x.Turns[number-1].Note == nil {
		return "", 0
	}
	return *x.Turns[number-1].Note, number
}

// campAnswers lists the camps that debate, each with its answer.
func campAnswers(x api.LLMExchange) []api.CampAnswer {
	out := []api.CampAnswer{}
	for _, c := range x.Camps {
		if c.Joined {
			out = append(out, api.CampAnswer{Name: c.Name, Text: c.Text})
		}
	}
	return out
}

// speaker names who had a turn: its camp, or its role.
func speaker(t api.LLMTurn) string {
	if t.Camp != nil {
		return *t.Camp
	}
	return string(t.Role)
}

// A subDebate is a sub-question that was opened, with the summary of its latest exchange.
type subDebate struct {
	debate   db.Debate
	exchange *api.LLMExchange
	summary  string
	state    api.SubQuestionState
	counted  bool // a summary of the first debate took it up
}

// subDebatesOf reads those that were opened in a debate, whose latest exchange is given if there is one.
func (s *Server) subDebatesOf(ctx context.Context, q *db.Queries, d db.Debate, latest *api.LLMExchange) ([]subDebate, error) {
	children, err := q.ListSubDebates(ctx, pg.UUID(d.ID))
	out := []subDebate{}
	for _, c := range children {
		all, err := s.exchangesOf(ctx, q, c)
		if err != nil {
			return nil, err
		}
		v := subDebate{debate: c, state: api.SubWaiting}
		if len(all) > 0 {
			x := all[0]
			v.exchange, v.state = &x, api.SubRunning
			if x.EndedAt != nil {
				v.state = api.SubStopped
				if v.summary, _ = summaryOf(x); v.summary != "" {
					v.state = api.SubOver
				}
				if latest != nil && c.CountedAt.Valid && !x.EndedAt.After(c.CountedAt.Time) {
					_, summed := summaryOf(*latest)
					v.counted = summed > 0 && latest.Turns[summed-1].CreatedAt.After(c.CountedAt.Time)
				}
			}
		}
		out = append(out, v)
	}
	return out, err
}

// taken tells whether the exchange in progress in the first debate takes up what a sub-question came to.
func (v subDebate) taken() bool {
	return v.state == api.SubOver && v.debate.CountedAt.Valid && !v.exchange.EndedAt.After(v.debate.CountedAt.Time)
}

// withSubQuestions adds what the agents of an exchange know of other debates: the one that theirs is a sub-question
// of, or what the sub-questions of theirs came to.
func (s *Server) withSubQuestions(ctx context.Context, d db.Debate, x *api.LLMExchange) error {
	q := s.Store.Q
	if d.ParentID.Valid {
		p, err := s.readableDebate(ctx, d.ParentID.UUID)
		if err != nil {
			return err
		}
		all, err := s.exchangesOf(ctx, q, p)
		if err != nil {
			return err
		}
		v := api.LLMParent{DebateId: p.ID, Question: p.Question, Camps: []api.CampAnswer{}, Granted: []api.LLMGrantedBy{}}
		if len(all) > 0 {
			for _, c := range campAnswers(all[0]) {
				if slices.Contains(d.ParentCamps, c.Name) {
					v.Camps = append(v.Camps, c)
				}
			}
			v.Granted, v.Exchange = grantedIn(all[0]), &all[0]
			if text, _ := summaryOf(all[0]); text != "" {
				v.Summary = &text
			}
		}
		x.Parent = &v
		return nil
	}
	subs, err := s.subDebatesOf(ctx, q, d, x)
	if err != nil {
		return err
	}
	updating := x.UpdatesAfter != nil && x.EndedAt == nil
	taken, asked := []api.LLMSubQuestion{}, []string{}
	for _, v := range subs {
		asked = append(asked, v.debate.Question)
		if v.taken() && !(updating && v.counted) { // while it is brought up to date, those that its summary leaves out
			taken = append(taken, api.LLMSubQuestion{Question: v.debate.Question, Camps: campAnswers(*v.exchange), Summary: v.summary,
				Granted: grantedIn(*v.exchange), Checks: v.exchange.Checks})
		}
	}
	proposed, err := q.ListSubQuestions(ctx, d.ID)
	if err != nil {
		return err
	}
	room, once := maxQuestions, false
	for _, p := range proposed {
		once = once || p.ExchangeID.Valid
		if !slices.Contains(asked, p.Question) {
			asked = append(asked, p.Question)
		}
		if waits(p) {
			room--
		}
	}
	opens := !once && mayOpenAside(*x)
	x.SubQuestions, x.Asked, x.MayAsk, x.MayOpen = &taken, &asked, &room, &opens
	return nil
}

// mayOpenAside tells whether the turn in progress is one in which a moderator can open a sub-question, if it did not yet:
// the sides have said something, and each still has a turn before the summary to make use of the answer.
func mayOpenAside(x api.LLMExchange) bool {
	n := x.Next
	return x.OpensQuestions != nil && *x.OpensQuestions && n != nil && x.UpdatesAfter == nil && len(x.Turns) > 0 &&
		n.Role == api.RoleModerator && !n.Last && n.Phase == api.PhaseArgue && x.Digging == nil // it chooses first what to go into
}

// setAside tells what an exchange in progress waits for, or that another waits for it and runs it.
func setAside(ctx context.Context, q *db.Queries, d db.Debate, x db.LlmExchange, v *api.LLMExchange) error {
	if d.ParentID.Valid {
		led, err := q.WaitsFor(ctx, x.ID)
		if led {
			v.Led, v.CanRun, v.Run = &led, nil, nil
		}
		return err
	}
	a, err := q.AsideOf(ctx, d.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	v.Aside = &api.LLMAside{DebateId: a.DebateID, Question: a.Question, Turns: int(a.Turns), MaxTurns: int(a.MaxTurns)}
	return err
}

// openAside opens the sub-question that the moderator of an exchange chose, with every camp, and gets its agents ready.
// It is false when that question was asked before.
func (s *Server) openAside(ctx context.Context, q *db.Queries, d db.Debate, key db.LlmKey, x api.LLMExchange, asked api.SubQuestionCreate) (bool, error) {
	known, _, err := knownQuestions(ctx, q, d)
	if err != nil {
		return false, err
	}
	question := strings.Join(strings.Fields(asked.Question), " ")
	if len([]rune(question)) < 3 || slices.Contains(known, strings.ToLower(question)) {
		return false, nil
	}
	camps := []string{}
	for _, c := range campAnswers(x) {
		camps = append(camps, c.Name)
	}
	made, err := openSubDebate(ctx, q, d, key.UserID, question, camps)
	if err != nil {
		return false, err
	}
	k, err := q.CreateLLMKey(ctx, db.CreateLLMKeyParams{ID: uuid.New(), UserID: key.UserID, Model: key.Model, KeyHash: auth.HashToken(auth.RandomToken())}) // see TakeAside
	if err != nil {
		return false, err
	}
	run, err := q.CreateExchange(ctx, db.CreateExchangeParams{ID: uuid.New(), DebateID: made.ID, KeyID: k.ID, MaxTurns: asideTurns, Camps: true})
	if err != nil {
		return false, err
	}
	return true, q.OpenedByModerator(ctx, db.OpenedByModeratorParams{ID: uuid.New(), DebateID: d.ID, Question: question, Why: reasonOf(asked),
		OpenedAs: pg.UUID(made.ID), ExchangeID: pg.UUID(run.ID)})
}

func reasonOf(q api.SubQuestionCreate) pgtype.Text {
	if q.Why == nil {
		return pgtype.Text{}
	}
	return pg.Text(strings.TrimSpace(*q.Why))
}

func (s *Server) TakeAside(ctx context.Context, _ api.TakeAsideRequestObject) (api.TakeAsideResponseObject, error) {
	x, err := s.myExchange(ctx)
	if err != nil {
		return nil, err
	}
	out := api.TakeAside200JSONResponse{Secret: llmKeyPrefix + auth.RandomToken()}
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		if _, err := q.LockDebate(ctx, x.DebateId); err != nil {
			return err
		}
		a, err := q.AsideOf(ctx, x.DebateId)
		if errors.Is(err, pgx.ErrNoRows) || x.EndedAt != nil {
			return errConflict("no_aside", "this exchange waits for no sub-question")
		}
		if err != nil {
			return err
		}
		if err := q.RenewLLMKey(ctx, db.RenewLLMKeyParams{ID: a.KeyID, KeyHash: auth.HashToken(out.Secret)}); err != nil {
			return err
		}
		d, err := q.GetDebate(ctx, a.DebateID)
		if err != nil {
			return err
		}
		all, err := s.exchangesOf(ctx, q, d)
		if err != nil {
			return err
		}
		out.Exchange = all[slices.IndexFunc(all, func(v api.LLMExchange) bool { return v.Id == a.ExchangeID })]
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// grantedIn lists what was granted in an exchange, each point once, with everyone who granted it.
func grantedIn(x api.LLMExchange) []api.LLMGrantedBy {
	out, at := []api.LLMGrantedBy{}, map[uuid.UUID]int{}
	for _, t := range x.Turns {
		for _, g := range t.Granted {
			i, ok := at[g.Id]
			if !ok {
				i = len(out)
				at[g.Id], out = i, append(out, api.LLMGrantedBy{Text: g.Text})
			}
			if by := speaker(t); !slices.Contains(out[i].By, by) {
				out[i].By = append(out[i].By, by)
			}
		}
	}
	return out
}

func waits(p db.SubQuestion) bool { return !p.DismissedAt.Valid && !p.OpenedAs.Valid }

// knownQuestions lists what a debate and its sub-questions ask, in lower case, and how many more can wait for a person.
func knownQuestions(ctx context.Context, q *db.Queries, d db.Debate) (known []string, room int, err error) {
	before, err := q.ListSubQuestions(ctx, d.ID)
	if err != nil {
		return nil, 0, err
	}
	opened, err := q.ListSubDebates(ctx, pg.UUID(d.ID))
	if err != nil {
		return nil, 0, err
	}
	known, room = []string{strings.ToLower(d.Question)}, maxQuestions
	for _, p := range before {
		if known = append(known, strings.ToLower(p.Question)); waits(p) {
			room--
		}
	}
	for _, c := range opened {
		known = append(known, strings.ToLower(c.Question))
	}
	return known, room, nil
}

// proposeSubQuestions keeps those that are new, while there is room: the summary that they come with is not refused
// for them.
func proposeSubQuestions(ctx context.Context, q *db.Queries, d db.Debate, asked []api.SubQuestionCreate) error {
	if d.ParentID.Valid || len(asked) == 0 {
		return nil
	}
	known, room, err := knownQuestions(ctx, q, d)
	if err != nil {
		return err
	}
	for _, a := range asked {
		text := strings.Join(strings.Fields(a.Question), " ")
		if room <= 0 || len([]rune(text)) < 3 || slices.Contains(known, strings.ToLower(text)) {
			continue
		}
		if err := q.ProposeSubQuestion(ctx, db.ProposeSubQuestionParams{ID: uuid.New(), DebateID: d.ID, Question: text, Why: reasonOf(a)}); err != nil {
			return err
		}
		known, room = append(known, strings.ToLower(text)), room-1
	}
	return nil
}

// A family is a debate of models with its sub-questions, as one caller sees them.
type family struct {
	latest *api.LLMExchange
	key    uuid.UUID // of the latest exchange
	subs   []subDebate
	runs   bool // the caller may open sub-questions and have the summary take them up
	turns  int  // that bringing the summary up to date takes, or 0 when there is nothing to take up
}

func (s *Server) familyOf(ctx context.Context, q *db.Queries, d db.Debate) (family, error) {
	f := family{}
	all, err := s.exchangesOf(ctx, q, d)
	if err != nil {
		return f, err
	}
	u, signedIn := currentUser(ctx)
	f.runs = signedIn && (d.CreatedBy == u.ID || isReviewer(u))
	if len(all) > 0 {
		f.latest = &all[0]
		rows, err := q.ListExchanges(ctx, d.ID)
		if err != nil {
			return f, err
		}
		f.key, f.runs = rows[0].LlmExchange.KeyID, f.runs || signedIn && rows[0].UserID == u.ID
	}
	if d.Visibility != "PUBLIC" && signedIn {
		a, err := accessWith(ctx, q, d.ID)
		if err != nil {
			return f, err
		}
		f.runs = a.groupModerator() || f.runs && a.groupRole != ""
	}
	f.runs = f.runs && !d.ConcludedAt.Valid && modelsOnly(d) && !d.ParentID.Valid
	if f.subs, err = s.subDebatesOf(ctx, q, d, f.latest); err != nil {
		return f, err
	}
	if f.latest == nil || f.latest.EndedAt == nil {
		return f, nil
	}
	sides := 2
	if f.latest.BetweenCamps {
		sides = len(campAnswers(*f.latest))
	}
	text, _ := summaryOf(*f.latest)
	fresh := slices.ContainsFunc(f.subs, func(v subDebate) bool { return v.state == api.SubOver && !v.counted })
	if text != "" && fresh && sides >= minCamps && len(f.latest.Turns)+sides+1 <= mostWithWords {
		f.turns = sides + 1
	}
	return f, nil
}

func (s *Server) ListSubQuestions(ctx context.Context, req api.ListSubQuestionsRequestObject) (api.ListSubQuestionsResponseObject, error) {
	d, err := s.readableDebate(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	f, err := s.familyOf(ctx, s.Store.Q, d)
	if err != nil {
		return nil, err
	}
	out := api.ListSubQuestions200JSONResponse{Opened: []api.SubQuestion{}, Proposed: []api.ProposedSubQuestion{}, Camps: []string{},
		CanOpen: f.runs, CanUpdate: f.runs && f.turns > 0}
	if out.CanUpdate {
		out.UpdateTurns = &f.turns
	}
	if f.latest != nil {
		for _, c := range campAnswers(*f.latest) {
			out.Camps = append(out.Camps, c.Name)
		}
	}
	proposed, err := s.Store.Q.ListSubQuestions(ctx, d.ID)
	if err != nil {
		return nil, err
	}
	from := map[uuid.UUID]db.SubQuestion{}
	for _, p := range proposed {
		from[p.OpenedAs.UUID] = p
	}
	for _, v := range f.subs {
		p := from[v.debate.ID]
		item := api.SubQuestion{ByModerator: &p.ExchangeID.Valid, Why: pg.StrPtr(p.Why), Id: v.debate.ID, Question: v.debate.Question, Camps: []api.CampAnswer{}, State: v.state, Counted: v.counted}
		if v.exchange != nil {
			item.Camps, item.Turns, item.MaxTurns = campAnswers(*v.exchange), len(v.exchange.Turns), &v.exchange.MaxTurns
		}
		if v.summary != "" {
			first, _, _ := strings.Cut(strings.TrimSpace(v.summary), "\n\n")
			item.Summary = &first
		}
		out.Opened = append(out.Opened, item)
	}
	for _, p := range proposed {
		if waits(p) {
			out.Proposed = append(out.Proposed, api.ProposedSubQuestion{Id: p.ID, Question: p.Question, Why: pg.StrPtr(p.Why)})
		}
	}
	return out, nil
}

func errCannotOpen() error {
	return errForbidden("cannot_open", "whoever started the latest exchange, or runs the debate, opens its sub-questions, while only models write there. A sub-question has none")
}

// openSubDebate makes the debate of a sub-question, to which some camps of the first one come.
func openSubDebate(ctx context.Context, q *db.Queries, d db.Debate, by uuid.UUID, question string, camps []string) (db.Debate, error) {
	title := []rune(question)
	if len(title) > 200 {
		title = append(title[:199], '…')
	}
	settings := debateSettings(d)
	settings.Defining = false
	made, err := newDebate(ctx, q, db.CreateDebateParams{ID: uuid.New(), Title: string(title), Question: question, Kind: d.Kind,
		Language: d.Language, Visibility: d.Visibility, CreatedBy: by, GroupID: d.GroupID, Themes: d.Themes}, settings)
	if err != nil {
		return made, err
	}
	return q.SetDebateParent(ctx, db.SetDebateParentParams{ID: made.ID, ParentID: pg.UUID(d.ID), ParentCamps: camps})
}

func (s *Server) OpenSubQuestion(ctx context.Context, req api.OpenSubQuestionRequestObject) (api.OpenSubQuestionResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	d, err := s.unconcluded(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	question := strings.Join(strings.Fields(req.Body.Question), " ")
	if len([]rune(question)) < 3 {
		return nil, errBadRequest("invalid_text", "write the question")
	}
	var made db.Debate
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		if d, err = q.LockDebate(ctx, d.ID); err != nil {
			return err
		}
		f, err := s.familyOf(ctx, q, d)
		if err != nil {
			return err
		}
		if !f.runs {
			return errCannotOpen()
		}
		camps := []string{}
		if req.Body.Camps != nil {
			for _, name := range *req.Body.Camps {
				if f.latest == nil || !slices.ContainsFunc(campAnswers(*f.latest), func(c api.CampAnswer) bool { return c.Name == name }) {
					return errBadRequest("not_a_camp", "choose camps of the debate")
				}
				if !slices.Contains(camps, name) {
					camps = append(camps, name)
				}
			}
		}
		if len(camps) == 1 {
			return errBadRequest("too_few_camps", "two camps at least debate")
		}
		if made, err = openSubDebate(ctx, q, d, u.ID, question, camps); err != nil {
			return err
		}
		if req.Body.Proposed == nil {
			return nil
		}
		n, err := q.OpenSubQuestion(ctx, db.OpenSubQuestionParams{ID: *req.Body.Proposed, DebateID: d.ID, OpenedAs: pg.UUID(made.ID)})
		if err == nil && n == 0 {
			err = errConflict("question_gone", "this sub-question is not proposed any more")
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return api.OpenSubQuestion201JSONResponse(s.debateView(ctx, made)), nil
}

func (s *Server) DismissSubQuestion(ctx context.Context, req api.DismissSubQuestionRequestObject) (api.DismissSubQuestionResponseObject, error) {
	if _, err := requireUser(ctx); err != nil {
		return nil, err
	}
	d, err := s.unconcluded(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	f, err := s.familyOf(ctx, s.Store.Q, d)
	if err != nil {
		return nil, err
	}
	if !f.runs {
		return nil, errCannotOpen()
	}
	n, err := s.Store.Q.DismissSubQuestion(ctx, db.DismissSubQuestionParams{ID: req.QuestionId, DebateID: d.ID})
	if err == nil && n == 0 {
		err = errConflict("question_gone", "this sub-question is not proposed any more")
	}
	if err != nil {
		return nil, err
	}
	return api.DismissSubQuestion204Response{}, nil
}

func (s *Server) UpdateSummary(ctx context.Context, req api.UpdateSummaryRequestObject) (api.UpdateSummaryResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	d, err := s.unconcluded(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	out := api.UpdateSummary200JSONResponse{Secret: llmKeyPrefix + auth.RandomToken()}
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		if d, err = q.LockDebate(ctx, d.ID); err != nil {
			return err
		}
		f, err := s.familyOf(ctx, q, d)
		if err != nil {
			return err
		}
		switch {
		case !f.runs:
			return errForbidden("cannot_update", "whoever started the latest exchange, or runs the debate, has its summary brought up to date")
		case f.latest == nil || f.latest.Id != req.ExchangeId:
			return errNotFound("exchange")
		case f.turns == 0:
			return errConflict("nothing_to_update", "no sub-question ended since the summary, or the exchange is not over")
		}
		ids := []uuid.UUID{}
		for _, v := range f.subs {
			if v.state == api.SubOver && !v.counted {
				ids = append(ids, v.debate.ID)
			}
		}
		if err := q.CountSubQuestions(ctx, ids); err != nil {
			return err
		}
		_, summary := summaryOf(*f.latest)
		if err := q.UpdateExchangeSummary(ctx, db.UpdateExchangeSummaryParams{ID: f.latest.Id, MaxTurns: int32(len(f.latest.Turns) + f.turns), UpdatesAfter: pg.Int4(summary)}); err != nil {
			return err
		}
		if err := q.RenewLLMKey(ctx, db.RenewLLMKeyParams{ID: f.key, KeyHash: auth.HashToken(out.Secret)}); err != nil {
			return err
		}
		if err := passOn(ctx, q, d, pg.UUID(u.ID), nil); err != nil {
			return err
		}
		all, err := s.exchangesOf(ctx, q, d)
		if err != nil {
			return err
		}
		out.Exchange = all[0]
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
