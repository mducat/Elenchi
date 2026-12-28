package httpapi

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	api "elenchi/internal/apigen"
	"elenchi/internal/argumentation"
	"elenchi/internal/auth"
	"elenchi/internal/db"
	"elenchi/internal/i18n"
	"elenchi/internal/notify"
	"elenchi/internal/pg"
	"elenchi/internal/snapshot"
	"elenchi/internal/store"
)

// An exchange has three agents debate in turn in a debate of models: one for an answer, one against
// it, and a moderator. They run outside, with scripts/agents.py, which wakes each when its turn comes.
// The server decides whose turn it is, what a role may write and when to stop, so that no agent can
// make it last. They share one key, made for the exchange: the turn says which of them writes. Instead of
// the first two, an exchange can have several camps: see camps.go.

const (
	maxPerTurn       = 5  // claims
	roundsPerSummary = 2  // turns of each side, between two turns of the moderator
	longExchange     = 20 // turns: from there, each side has two turns to define the concepts, instead of one
)

// A side is who argues in an exchange: for or against its answer, or one of its camps.
type side struct {
	role api.LLMRole
	camp string
}

func sideOf(t db.LlmTurn) side { return side{api.LLMRole(t.Role), t.Camp.String} }

// sidesOf lists them in the order in which they speak: first a camp for which an exchange that was over goes on. There is none yet between camps that nobody named.
func sidesOf(x db.LlmExchange, camps []db.LlmCamp) []side {
	if !x.Camps {
		return []side{{role: api.RoleFor}, {role: api.RoleAgainst}}
	}
	out := []side{}
	for _, c := range camps {
		switch {
		case c.JoinedAt.Valid && c.Reopens:
			out = slices.Insert(out, 0, side{api.RoleCamp, c.Name})
		case c.JoinedAt.Valid:
			out = append(out, side{api.RoleCamp, c.Name})
		}
	}
	return out
}

// nextTurn tells who speaks after some turns, and whether that turn is the last. The moderator
// speaks first, to give directions. In a debate that defines its concepts first, so do the sides, and these
// turns count like the others. Once the moderator closed the exchange, each side has a last word before the
// summary, and so do they in the last round that fits. When the exchange `digs`, the moderator also speaks after the first
// round in which they argued, to choose what they go into: see dig.go.
func nextTurn(turns []db.LlmTurn, sides []side, limit int, defining, closed, digs bool) api.LLMNextTurn {
	next := api.LLMNextTurn{Number: len(turns) + 1, Role: api.RoleModerator, Phase: api.PhaseArgue}
	since, at, argued := 0, 0, 0 // the moderator spoke, and whose turn it is among the sides, and how often they argued
	fresh := 0                   // how often they did since then
	for _, t := range turns {
		if since++; api.LLMRole(t.Role) == api.RoleModerator {
			since, at, fresh = 0, 0, 0
		} else {
			at = slices.Index(sides, sideOf(t)) + 1
			if !t.Defining {
				argued++
				fresh++
			}
		}
	}
	n := len(sides)
	left, round := limit-len(turns), n == 0 || at%n == 0 // each side speaks as often as the others, then the moderator sums up
	// Whether only a summary fits after a round, `spoken` turns after the moderator spoke and with `left` to come.
	ends := func(spoken, left int) bool {
		if spoken >= roundsPerSummary*n { // the moderator would speak before the next round
			left--
		}
		return left < n+1
	}
	switch {
	case len(turns) == 0:
	case closed && since >= n:
		next.Last = true
	case digs && !closed && !defining && round && digTurn(argued, fresh, n, left) && !silent(turns, n):
	case !closed && round && since >= roundsPerSummary*n:
		next.Last = ends(since, left) || silent(turns, n)
	case !closed && round && (ends(since, left) || silent(turns, n)):
		next.Last = true
	default:
		next.Role = sides[at%n].role
		if sides[at%n].camp != "" {
			next.Camp = &sides[at%n].camp
		}
		spoken := at % n // in this round
		next.Closing = closed || ends(since+n-spoken, left-n+spoken) && argued-spoken >= n && !defining
	}
	if defining && next.Role != api.RoleModerator {
		next.Phase = api.PhaseDefine
	}
	return next
}

// turnAfter is the turn in progress of an exchange. A camp that joined during it does not take it from who writes it,
// and has yet to speak: that turn ends nothing.
func turnAfter(x db.LlmExchange, turns []db.LlmTurn, sides []side, defining bool) api.LLMNextTurn {
	next := nextTurn(turns, sides, int(x.MaxTurns), defining, x.ClosedBy.Valid, x.Digs)
	if !keptTurn(x, next.Number) {
		return next
	}
	next = api.LLMNextTurn{Number: next.Number, Role: api.RoleModerator, Phase: api.PhaseArgue}
	if x.KeptBy.Valid {
		next.Role, next.Camp = api.RoleCamp, &x.KeptBy.String
		if defining {
			next.Phase = api.PhaseDefine
		}
	}
	return next
}

func keptTurn(x db.LlmExchange, turn int) bool {
	return x.KeptTurn.Valid && int(x.KeptTurn.Int32) == turn
}

// defined tells whether the sides have said what the concepts mean, and can argue.
func defined(turns []db.LlmTurn, sides, limit int) bool {
	turns = slices.DeleteFunc(slices.Clone(turns), func(t db.LlmTurn) bool { return !t.Defining })
	n, most := len(turns), sides
	if limit >= longExchange {
		most = 2 * sides
	}
	return n > 0 && n%sides == 0 && (n >= most || !slices.ContainsFunc(turns[n-sides:], func(t db.LlmTurn) bool { return t.Written > 0 }))
}

// silent tells whether no side had anything to add when they last argued.
func silent(turns []db.LlmTurn, sides int) bool {
	n := len(turns)
	return n >= sides && !slices.ContainsFunc(turns[n-sides:], func(t db.LlmTurn) bool {
		return t.Written > 0 || t.Defining || api.LLMRole(t.Role) == api.RoleModerator
	})
}

// answerOf finds the answer that an exchange is about, or "" while there is none.
func answerOf(x db.LlmExchange, snap *snapshot.Snapshot) string { return claimNow(x.StatementID, snap) }

// claimNow gives a claim as it stands from its first version, or "".
func claimNow(first uuid.NullUUID, snap *snapshot.Snapshot) string {
	for _, st := range snap.Statements {
		if first.Valid && st.CanonicalID == first.UUID.String() {
			return argumentation.Finder(snap)(st.ID)
		}
	}
	return ""
}

func turnsOf(ctx context.Context, q *db.Queries, x db.LlmExchange) ([]db.LlmTurn, error) {
	all, err := q.ListDebateTurns(ctx, x.DebateID)
	return slices.DeleteFunc(all, func(t db.LlmTurn) bool { return t.ExchangeID != x.ID }), err
}

// turn is the one in progress in the exchange that a key was made for.
type turn struct {
	exchange db.LlmExchange
	next     api.LLMNextTurn
	turns    []db.LlmTurn
	camps    []db.LlmCamp
	sides    []side
	silent   bool // all sides were, before it
	written  int
}

// turnOf is nil for a key that was not made for an exchange.
func turnOf(ctx context.Context, q *db.Queries, key db.LlmKey, d db.Debate) (*turn, error) {
	x, err := q.ExchangeOfKey(ctx, key.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if x.DebateID != d.ID {
		return nil, errForbidden("exchange_elsewhere", "this key was made for an exchange in another debate")
	}
	if x.EndedAt.Valid {
		return nil, errConflict("exchange_over", "the exchange that this key was made for is over")
	}
	turns, err := turnsOf(ctx, q, x)
	if err != nil {
		return nil, err
	}
	camps, err := campsOf(ctx, q, x)
	if err != nil {
		return nil, err
	}
	sides := sidesOf(x, camps)
	seats, err := seatsOf(ctx, q, x)
	if err != nil {
		return nil, err
	}
	next := turnAfter(x, turns, sides, debateSettings(d).Defining)
	held, err := waitedFor(ctx, q, x, next, len(turns), seats)
	if err != nil {
		return nil, err
	}
	next.Person = held != nil
	written, err := q.CountWrittenSinceTurn(ctx, db.CountWrittenSinceTurnParams{KeyID: key.ID, ExchangeID: x.ID, Role: string(next.Role)})
	return &turn{x, next, turns, camps, sides, silent(turns, len(sides)), int(written)}, err
}

// may refuses what the role whose turn it is does not write.
func (t *turn) may(kind api.LLMGapKind, target uuid.NullUUID, snap *snapshot.Snapshot) error {
	if t == nil {
		return nil
	}
	if t.written >= maxPerTurn && !t.next.Person { // a person sends their whole turn at once, whatever an agent began
		return errConflict("turn_full", "enough was written in this turn: end it")
	}
	about := target.Valid && target.UUID.String() == answerOf(t.exchange, snap)
	var ok bool
	switch t.next.Role {
	case api.RoleFor:
		ok = kind != api.LLMGapKindANSWER && !(about && kind == api.LLMGapKindOBJECTION)
	case api.RoleAgainst:
		ok = kind != api.LLMGapKindANSWER && !(about && kind == api.LLMGapKindREASON)
	case api.RoleModerator:
		ok = kind == api.LLMGapKindANSWER && t.written == 0 && !t.next.Last && !t.exchange.Camps
	case api.RoleCamp: // it neither attacks its own answer nor backs that of another
		ok = kind != api.LLMGapKindANSWER
		for _, c := range t.camps {
			if ok && target.Valid && target.UUID.String() == claimNow(c.StatementID, snap) {
				ok = kind != api.LLMGapKindOBJECTION && c.Name == *t.next.Camp || kind != api.LLMGapKindREASON && c.Name != *t.next.Camp
			}
		}
	}
	if !ok {
		return errForbidden("not_your_role", "it is the turn of "+strings.TrimSpace(string(t.next.Role)+" "+t.camp().String)+", which does not write this")
	}
	return nil
}

func (t *turn) stored() pgtype.Text {
	if t == nil {
		return pgtype.Text{}
	}
	return pg.Text(string(t.next.Role))
}

func (t *turn) camp() pgtype.Text {
	if t == nil {
		return pgtype.Text{}
	}
	return pg.TextPtr(t.next.Camp)
}

var roleNames = map[string]i18n.Words{
	"FOR":       {i18n.EN: "for", i18n.FR: "pour", i18n.ES: "a favor", i18n.DE: "dafür", i18n.IT: "a favore", i18n.PT: "a favor"},
	"AGAINST":   {i18n.EN: "against", i18n.FR: "contre", i18n.ES: "en contra", i18n.DE: "dagegen", i18n.IT: "contro", i18n.PT: "contra"},
	"MODERATOR": {i18n.EN: "moderator", i18n.FR: "modérateur", i18n.ES: "moderador", i18n.DE: "Moderator", i18n.IT: "moderatore", i18n.PT: "moderador"},
}

// inRole names a model with the part it played, in the language of the reader, or the camp it spoke for.
func inRole(ctx context.Context, model, role, camp string) string {
	if camp != "" {
		return model + " (" + camp + ")"
	}
	name, ok := roleNames[role]
	if !ok || model == "" {
		return model
	}
	return model + " (" + name.For(ctx) + ")"
}

// An ask is what the moderator expects from one side, as it is stored.
type ask struct {
	To    string        `json:"to"`
	Claim uuid.NullUUID `json:"claim"` // its first version
	Text  string        `json:"text"`
}

// asksOf reads what the moderator asked in its turn, with the claims as they stand.
func asksOf(t db.LlmTurn, snap *snapshot.Snapshot) ([]api.LLMAsk, error) {
	var asks []ask
	if err := json.Unmarshal(t.Asks, &asks); err != nil {
		return nil, err
	}
	out := []api.LLMAsk{}
	for _, a := range asks {
		out = append(out, api.LLMAsk{To: a.To, Claim: claimRef(snap.StatementByID(), claimNow(a.Claim, snap)), Text: a.Text})
	}
	return out, nil
}

// storedAsks checks what the moderator asks: of a side that debates, about a claim of the debate if any.
func storedAsks(asks []api.LLMAskCreate, sides []side, snap *snapshot.Snapshot) (json.RawMessage, error) {
	out := []ask{}
	for _, a := range asks {
		if !slices.ContainsFunc(sides, func(s side) bool { return a.To == cmp.Or(s.camp, string(s.role)) }) {
			return nil, errBadRequest("not_a_side", "something is asked of a side of the exchange")
		}
		v := ask{To: a.To, Text: strings.TrimSpace(a.Text)}
		if a.Claim != nil {
			st, ok := snap.StatementByID()[a.Claim.String()]
			if !ok {
				return nil, errBadRequest("not_a_claim", "what is asked is about a claim of the debate, or none")
			}
			v.Claim = pg.UUID(uuid.MustParse(st.CanonicalID))
		}
		out = append(out, v)
	}
	return json.Marshal(out)
}

// wordsThen gives what the claims granted in some turns said at that time, by version.
func (s *Server) wordsThen(ctx context.Context, q *db.Queries, turns []db.LlmTurn) (map[uuid.UUID]string, error) {
	var ids []uuid.UUID
	for _, t := range turns {
		ids = append(ids, t.GrantedAs...)
	}
	out := map[uuid.UUID]string{}
	if len(ids) == 0 {
		return out, nil
	}
	words, err := q.ListStatementWords(ctx, ids)
	hidden := s.hiddenSet(ctx, q, "statement", ids)
	for _, w := range words {
		if out[w.ID] = w.Text; hidden[w.ID] {
			out[w.ID] = hiddenText(ctx)
		}
	}
	return out, err
}

// exchangesOf reads the exchanges of a debate, the latest first.
func (s *Server) exchangesOf(ctx context.Context, q *db.Queries, d db.Debate) ([]api.LLMExchange, error) {
	out := []api.LLMExchange{}
	rows, err := q.ListExchanges(ctx, d.ID)
	if err != nil || len(rows) == 0 {
		return out, err
	}
	turns, err := q.ListDebateTurns(ctx, d.ID)
	if err != nil {
		return nil, err
	}
	camps, err := q.ListDebateCamps(ctx, d.ID)
	if err != nil {
		return nil, err
	}
	seats, err := q.ListDebateSeats(ctx, d.ID)
	if err != nil {
		return nil, err
	}
	issues, err := issuesOf(ctx, q, d.ID)
	if err != nil {
		return nil, err
	}
	cruxes, err := cruxesOf(ctx, q, d.ID)
	if err != nil {
		return nil, err
	}
	looked := lookedUp(issues)
	snap, err := store.LoadSnapshot(ctx, q, d.ID)
	if err != nil {
		return nil, err
	}
	s.maskSnapshot(ctx, q, snap)
	bearing, err := claimsOnIssues(ctx, q, d.ID, snap)
	if err != nil {
		return nil, err
	}
	for _, all := range issues {
		for i := range all {
			all[i].Claims = append(all[i].Claims, bearing[all[i].Id]...)
		}
	}
	then, err := s.wordsThen(ctx, q, turns)
	if err != nil {
		return nil, err
	}
	checks, checked, err := checksOf(ctx, q, d.ID, snap)
	if err != nil {
		return nil, err
	}
	facts, missing, err := situationOf(ctx, q, d)
	if err != nil {
		return nil, err
	}
	u, signedIn := currentUser(ctx)
	runs := signedIn && (d.CreatedBy == u.ID || isReviewer(u))
	private, inside := d.Visibility != "PUBLIC", true
	if private && signedIn {
		a, err := accessWith(ctx, q, d.ID)
		if err != nil {
			return nil, err
		}
		runs, inside = runs || a.groupModerator(), a.groupRole != "" // an administrator from outside can only stop it
	}
	for _, r := range rows {
		x := r.LlmExchange
		v := api.LLMExchange{Id: x.ID, DebateId: d.ID, Model: r.Model, Answer: claimRef(snap.StatementByID(), answerOf(x, snap)), MaxTurns: int(x.MaxTurns),
			Digs: &x.Digs, Cruxes: append([]api.LLMCrux{}, cruxes[x.ID]...), OpensQuestions: &x.OpensQuestions, Private: &private, Turns: []api.LLMTurn{}, Seats: []api.LLMSeat{}, BetweenCamps: x.Camps, Camps: []api.LLMCamp{}, Issues: append([]api.LLMIssue{}, issues[x.ID]...), CreatedAt: ts(x.CreatedAt), EndedAt: pg.TimePtr(x.EndedAt),
			Checks: append([]api.FactCheck{}, checks[x.ID]...), CheckedBefore: int(x.CheckedBefore), MayCheck: mayCheck(d, checked+looked), Situation: facts, SituationMissing: missing}
		if x.UpdatesAfter.Valid {
			after := int(x.UpdatesAfter.Int32)
			v.UpdatesAfter = &after
		}
		if !r.OwnerDeletedAt.Valid {
			v.By = &r.Handle
		}
		var his []db.LlmTurn
		for _, t := range turns {
			if t.ExchangeID == x.ID {
				his = append(his, t)
				granted := []api.LLMGranted{}
				for i, id := range t.Granted {
					if now := claimRef(snap.StatementByID(), claimNow(pg.UUID(id), snap)); now != nil {
						g := api.LLMGranted{Id: now.Id, Text: now.Text}
						if said := then[t.GrantedAs[i]]; said != now.Text { // it was worded again since
							g.Said = &said
						}
						granted = append(granted, g)
					}
				}
				asks, err := asksOf(t, snap)
				if err != nil {
					return nil, err
				}
				v.Turns = append(v.Turns, api.LLMTurn{Number: int(t.Number), Role: api.LLMRole(t.Role), Camp: pg.StrPtr(t.Camp), Written: int(t.Written), Note: pg.StrPtr(t.Note), NotOpened: pg.StrPtr(t.NotOpened), Directions: t.Directions, Asks: asks, Granted: granted, Person: t.AuthorID.Valid, CreatedAt: ts(t.CreatedAt)})
			}
		}
		theirs := slices.DeleteFunc(slices.Clone(camps), func(c db.LlmCamp) bool { return c.ExchangeID != x.ID })
		for _, c := range theirs {
			v.Camps = append(v.Camps, toCamp(c, snap))
		}
		held := slices.DeleteFunc(slices.Clone(seats), func(h db.ListDebateSeatsRow) bool { return h.ExchangeID != x.ID })
		for _, h := range held {
			v.Seats = append(v.Seats, api.LLMSeat{Side: pg.StrPtr(h.Side), By: &h.Handle})
		}
		if signedIn && r.UserID == u.ID && !x.EndedAt.Valid {
			setRun(&v, r)
		}
		mayStop := signedIn && (runs || r.UserID == u.ID)
		mayRun := mayStop && inside
		v.CanContest = mayRun && !d.ConcludedAt.Valid
		if sides := sidesOf(x, theirs); mayRun && len(sides) >= minCamps && len(sides) < maxCamps && x.Camps && !d.ConcludedAt.Valid && modelsOnly(d) {
			latest := len(out) == 0
			v.CanJoin = &latest
			if latest {
				more := longer(int(x.MaxTurns), len(his), len(sides), x.EndedAt.Valid)
				if x.EndedAt.Valid { // maybe before its limit
					more -= len(his)
				} else {
					more -= int(x.MaxTurns)
				}
				v.MoreTurns = &more
			}
		}
		if x.EndedAt.Valid {
			reason := api.LLMExchangeEndReason(x.EndReason.String)
			v.EndReason = &reason
		} else {
			next := turnAfter(x, his, sidesOf(x, theirs), debateSettings(d).Defining)
			next.Person = holder(next, len(his), held) != nil
			v.Next, v.CanStop = &next, mayStop
			if len(his) == 0 && missing == nil && looksAhead(d) {
				yes := true
				v.MaySituate = &yes
			}
			if err := setAside(ctx, q, d, x, &v); err != nil {
				return nil, err
			}
			next.Person = next.Person && v.Aside == nil
			if digging(x, his, next, len(sidesOf(x, theirs))) {
				yes := true
				v.Digging = &yes
			}
			v.CanDefend = mayRun && !d.ConcludedAt.Valid && modelsOnly(d) && v.Led == nil // agents answer what a moderator asks by itself
		}
		if len(out) == 0 && x.Camps { // the latest
			if err := setCalculation(ctx, q, d, x, his, sidesOf(x, theirs), held, &v); err != nil {
				return nil, err
			}
		}
		out = append(out, v)
	}
	return out, nil
}

func (s *Server) ListExchanges(ctx context.Context, req api.ListExchangesRequestObject) (api.ListExchangesResponseObject, error) {
	d, err := s.readableDebate(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	out, err := s.exchangesOf(ctx, s.Store.Q, d)
	return api.ListExchanges200JSONResponse(out), err
}

func (s *Server) StartExchange(ctx context.Context, req api.StartExchangeRequestObject) (api.StartExchangeResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	d, err := s.unconcluded(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	if a, err := s.accessTo(ctx, d.ID); err != nil {
		return nil, err
	} else if d.Visibility != "PUBLIC" && a.groupRole == "" { // an administrator reads it, and sends it nowhere
		return nil, errForbidden("members_only", "only a member of the group has agents read its private debate")
	}
	model := strings.TrimSpace(req.Body.Model)
	if model == "" {
		return nil, errBadRequest("name_required", "name the model")
	}
	between := req.Body.Camps != nil && *req.Body.Camps // each camp has its own answer
	held := pgtype.Text{}                               // the side that the caller holds; none until the camps are named
	if req.Body.Defend != nil {
		if role := *req.Body.Defend; role == api.RoleModerator || (role == api.RoleCamp) != between {
			return nil, errBadRequest("not_a_side", "hold FOR or AGAINST or, between camps, CAMP")
		} else if !between {
			held = pg.Text(string(role))
		}
	}
	secret := llmKeyPrefix + auth.RandomToken()
	var out api.StartExchange201JSONResponse
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		if d, err = q.LockDebate(ctx, d.ID); err != nil {
			return err
		}
		if d.ConcludedAt.Valid { // meanwhile
			return errDebateConcluded()
		}
		if !modelsOnly(d) {
			return errConflict("not_among_models", "agents take turns in a debate of language models only")
		}
		before, err := q.ListExchanges(ctx, d.ID)
		if err != nil {
			return err
		}
		if len(before) > 0 && !before[0].LlmExchange.EndedAt.Valid {
			return errConflict("exchange_running", "agents already debate here: stop them first")
		}
		snap, err := store.LoadSnapshot(ctx, q, d.ID)
		if err != nil {
			return err
		}
		answers, answer := argumentation.AnswerIDs(snap), uuid.NullUUID{}
		chosen := ""
		if len(answers) > 0 {
			chosen = answers[0]
		}
		if req.Body.Answer != nil {
			if chosen = req.Body.Answer.String(); !slices.Contains(answers, chosen) {
				return errBadRequest("not_an_answer", "choose one of the possible answers of the debate")
			}
		}
		if chosen != "" && !between {
			answer = pg.UUID(uuid.MustParse(snap.StatementByID()[chosen].CanonicalID))
		}
		k, err := q.CreateLLMKey(ctx, db.CreateLLMKeyParams{ID: uuid.New(), UserID: u.ID, Model: model, KeyHash: auth.HashToken(secret)})
		if err != nil {
			return err
		}
		opens := req.Body.OpensQuestions != nil && *req.Body.OpensQuestions && !d.ParentID.Valid
		x, err := q.CreateExchange(ctx, db.CreateExchangeParams{ID: uuid.New(), DebateID: d.ID, KeyID: k.ID, StatementID: answer, MaxTurns: int32(req.Body.MaxTurns), Camps: between, OpensQuestions: opens, Digs: between && !d.ParentID.Valid})
		if err != nil {
			return err
		}
		if req.Body.Defend != nil {
			if err := q.TakeSeat(ctx, db.TakeSeatParams{ExchangeID: x.ID, DebateID: d.ID, UserID: u.ID, Side: held}); err != nil {
				return err
			}
		}
		all, err := s.exchangesOf(ctx, q, d)
		if err != nil {
			return err
		}
		out = api.StartExchange201JSONResponse{Exchange: all[0], Secret: secret}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// stopExchanges stops the exchange in progress in a debate: only the latest one goes on. The one that waited for it does then.
func stopExchanges(ctx context.Context, q *db.Queries, d db.Debate) error {
	rows, err := q.ListExchanges(ctx, d.ID)
	if err != nil {
		return err
	}
	led := false
	if d.ParentID.Valid && len(rows) > 0 && !rows[0].LlmExchange.EndedAt.Valid {
		if led, err = q.WaitsFor(ctx, rows[0].LlmExchange.ID); err != nil {
			return err
		}
	}
	if err := q.StopDebateExchanges(ctx, d.ID); err != nil || !led {
		return err
	}
	return goOn(ctx, q, d, uuid.NullUUID{})
}

func (s *Server) StopExchange(ctx context.Context, req api.StopExchangeRequestObject) (api.StopExchangeResponseObject, error) {
	if _, err := requireUser(ctx); err != nil {
		return nil, err
	}
	d, err := s.unconcluded(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	all, err := s.exchangesOf(ctx, s.Store.Q, d)
	if err != nil {
		return nil, err
	}
	at := slices.IndexFunc(all, func(x api.LLMExchange) bool { return x.Id == req.ExchangeId })
	if at < 0 {
		return nil, errNotFound("exchange")
	}
	if all[at].EndedAt == nil {
		if !all[at].CanStop {
			return nil, errForbidden("cannot_stop", "only whoever started this exchange or runs the debate can stop it")
		}
		if err := s.Store.InTx(ctx, func(q *db.Queries) error { return stopExchanges(ctx, q, d) }); err != nil {
			return nil, err
		}
	}
	return api.StopExchange204Response{}, nil
}

// ---- routes of the agents ------------------------------------------------------------------

// myExchange reads the exchange that a key was made for, over or not.
func (s *Server) myExchange(ctx context.Context) (api.LLMExchange, error) {
	key, ok := currentLLM(ctx)
	if !ok {
		return api.LLMExchange{}, errUnauthenticated()
	}
	x, err := s.Store.Q.ExchangeOfKey(ctx, key.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return api.LLMExchange{}, errNotFound("exchange")
	}
	if err != nil {
		return api.LLMExchange{}, err
	}
	d, err := s.readableDebate(ctx, x.DebateID)
	if err != nil {
		return api.LLMExchange{}, err
	}
	all, err := s.exchangesOf(ctx, s.Store.Q, d)
	if err != nil {
		return api.LLMExchange{}, err
	}
	at := slices.IndexFunc(all, func(v api.LLMExchange) bool { return v.Id == x.ID })
	mine := all[at]
	if err := s.withSubQuestions(ctx, d, &mine); err != nil {
		return mine, err
	}
	err = s.withPrediction(ctx, d, x, &mine)
	return mine, err
}

func (s *Server) GetMyExchange(ctx context.Context, _ api.GetMyExchangeRequestObject) (api.GetMyExchangeResponseObject, error) {
	x, err := s.myExchange(ctx)
	if err != nil {
		return nil, err
	}
	return api.GetMyExchange200JSONResponse(x), nil
}

func (s *Server) EndTurn(ctx context.Context, req api.EndTurnRequestObject) (api.EndTurnResponseObject, error) {
	x, err := s.myExchange(ctx)
	if err != nil {
		return nil, err
	}
	key, _ := currentLLM(ctx)
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		d, err := q.LockDebate(ctx, x.DebateId)
		if err != nil {
			return err
		}
		t, err := turnOf(ctx, q, key, d)
		if err != nil {
			return err
		}
		if req.Body.Number != t.next.Number {
			return errTurnOver()
		}
		if x.Aside != nil {
			return errConflict("waits", "the exchange waits for a sub-question: take it aside first")
		}
		if t.next.Person {
			return errHeld()
		}
		return s.endTurn(ctx, q, d, key, x, t, *req.Body, uuid.NullUUID{})
	})
	if err != nil {
		return nil, err
	}
	if x, err = s.myExchange(ctx); err != nil {
		return nil, err
	}
	return api.EndTurn200JSONResponse(x), nil
}

// endTurn ends the turn in progress, by an agent or by the person who holds its side, and tells who comes next if it is a person.
func (s *Server) endTurn(ctx context.Context, q *db.Queries, d db.Debate, key db.LlmKey, x api.LLMExchange, t *turn, b api.EndTurnJSONRequestBody, by uuid.NullUUID) error {
	if err := s.recordTurn(ctx, q, d, key, x, t, b, by); err != nil {
		return err
	}
	if x.Led != nil {
		return goOn(ctx, q, d, by)
	}
	return passOn(ctx, q, d, by, nil)
}

// passOn settles where the exchange in progress in a debate runs, and tells the person whose turn it is, if it is one's,
// unless the same turn waited for them before.
func passOn(ctx context.Context, q *db.Queries, d db.Debate, by uuid.NullUUID, before *db.ListDebateSeatsRow) error {
	to, err := settleRun(ctx, q, d)
	if err != nil || to == nil || before != nil && before.UserID == to.UserID {
		return err
	}
	return notify.Send(ctx, q, notify.Notification{To: pg.UUID(to.UserID), Type: notify.YourTurn, DebateID: d.ID, SubjectType: "debate", SubjectID: d.ID, Actor: by})
}

// goOn does the same in the larger debate, once the sub-question that it waited for is over.
func goOn(ctx context.Context, q *db.Queries, d db.Debate, by uuid.NullUUID) error {
	if _, err := q.AsideOf(ctx, d.ParentID.UUID); !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	larger, err := q.GetDebate(ctx, d.ParentID.UUID)
	if err != nil {
		return err
	}
	return passOn(ctx, q, larger, by, nil)
}

// relateAnswers keeps what a moderator says of two possible answers: whether they can both be right.
func relateAnswers(ctx context.Context, q *db.Queries, d db.Debate, exchange uuid.UUID, said []api.LLMAnswerRelation) error {
	snap, err := store.LoadSnapshot(ctx, q, d.ID)
	if err != nil {
		return err
	}
	statements, answers := snap.StatementByID(), argumentation.AnswerIDs(snap)
	for _, r := range said {
		one, other := r.First.String(), r.Second.String()
		if one == other || !slices.Contains(answers, one) || !slices.Contains(answers, other) {
			return errBadRequest("not_answers", "tell of two possible answers of the debate")
		}
		if err := q.RelateAnswers(ctx, db.RelateAnswersParams{DebateID: d.ID, One: uuid.MustParse(statements[one].CanonicalID), Other: uuid.MustParse(statements[other].CanonicalID),
			Exclusive: r.Exclusive, Reason: strings.TrimSpace(r.Reason), ExchangeID: exchange}); err != nil {
			return err
		}
	}
	return nil
}

// wordAnswer words again the answer of the side whose turn ends, when this side admitted an objection that contradicts it, or something
// else that the answer has to agree with: the objections to it then stay as they are.
func wordAnswer(ctx context.Context, q *db.Queries, d db.Debate, t *turn, text string, agrees *uuid.UUID, actor uuid.UUID) error {
	snap, err := store.LoadSnapshot(ctx, q, d.ID)
	if err != nil {
		return err
	}
	answer := t.answer(snap)
	find := argumentation.Finder(snap)
	refused := errUnprocessable("nothing_admitted", "a side words its answer again once it granted an objection that contradicts it, or something that it says in answer_for")
	if answer == "" {
		return refused
	}
	was, err := q.GetStatement(ctx, uuid.MustParse(answer))
	if err != nil {
		return err
	}
	reason := ""
	if !slices.ContainsFunc(snap.Conflicts, func(c snapshot.Conflict) bool {
		return c.Admitted && !c.Answered && find(c.TargetStatementID) == answer
	}) {
		if agrees == nil {
			return refused
		}
		held, ok := snap.StatementByID()[find(agrees.String())]
		if !ok {
			return refused
		}
		if granted, err := q.GrantedSince(ctx, db.GrantedSinceParams{ExchangeID: t.exchange.ID, Role: string(t.next.Role), Camp: t.camp(),
			Claim: uuid.MustParse(held.CanonicalID), Since: was.CreatedAt}); err != nil {
			return err
		} else if !granted {
			return refused
		}
		reason = i18n.Words{
			i18n.EN: "To agree with what its side granted: ", i18n.FR: "Pour s’accorder avec ce que son camp a admis\u00a0: ",
			i18n.ES: "Para concordar con lo que su lado ha concedido: ", i18n.DE: "Um zu dem zu passen, was seine Seite zugestanden hat: ",
			i18n.IT: "Per accordarsi con ciò che la sua parte ha concesso: ", i18n.PT: "Para concordar com o que o seu lado concedeu: ",
		}.In(i18n.Parse(d.Language)) + held.Text
	}
	text = strings.Join(strings.Fields(text), " ")
	old := snap.StatementByID()[answer]
	if len([]rune(text)) < minProposal || text == old.Text {
		return errUnprocessable("same_words", "say in one sentence what the answer is from now on")
	}
	if same, err := claimWorded(ctx, q, snap, d, text); err != nil {
		return err
	} else if same != "" && same != answer {
		return errConflict("already_there", "another claim of the debate already says it")
	}
	now, err := revise(ctx, q, was, actor, reason, func(p *db.CreateStatementParams) { p.Text = text })
	if err != nil {
		return err
	}
	return q.WordAnswerInTurn(ctx, db.WordAnswerInTurnParams{ExchangeID: t.exchange.ID, Number: int32(t.next.Number), AnswerID: pg.UUID(now.ID)})
}

func (s *Server) recordTurn(ctx context.Context, q *db.Queries, d db.Debate, key db.LlmKey, x api.LLMExchange, t *turn, b api.EndTurnJSONRequestBody, by uuid.NullUUID) error {
	moderates := t.next.Role == api.RoleModerator
	note, done := pgtype.Text{}, moderates && b.Done != nil && *b.Done && !keptTurn(t.exchange, t.next.Number) && x.Digging == nil // it did not know of the camp that joined, or nobody went into what it chooses
	if (moderates || t.exchange.UpdatesAfter.Valid) && b.Note != nil {
		note = pg.Text(strings.TrimSpace(*b.Note))
	}
	if moderates && t.next.Last && b.Questions != nil {
		if err := proposeSubQuestions(ctx, q, d, *b.Questions); err != nil {
			return err
		}
	}
	if moderates && t.next.Last && b.Exclusions != nil {
		if err := relateAnswers(ctx, q, d, t.exchange.ID, *b.Exclusions); err != nil {
			return err
		}
	}
	if b.ObjectionTypes != nil && len(*b.ObjectionTypes) > 0 {
		if err := s.sayTypes(ctx, q, d, t, *b.ObjectionTypes, by); err != nil {
			return err
		}
	}
	directions := []string{}
	if moderates && b.Directions != nil {
		directions = *b.Directions
	}
	asks := json.RawMessage("[]")
	if moderates && !t.next.Last && b.Asks != nil && len(*b.Asks) > 0 {
		snap, err := store.LoadSnapshot(ctx, q, d.ID)
		if err != nil {
			return err
		}
		if asks, err = storedAsks(*b.Asks, t.sides, snap); err != nil {
			return err
		}
	}
	granted, grantedAs := []uuid.UUID{}, []uuid.UUID{} // the first version of each claim, and what it says now
	if !moderates && b.Granted != nil {
		snap, err := store.LoadSnapshot(ctx, q, d.ID)
		if err != nil {
			return err
		}
		for _, id := range *b.Granted {
			if st, ok := snap.StatementByID()[id.String()]; ok { // what it wrote is known by the first version
				id = uuid.MustParse(st.CanonicalID)
			}
			if !slices.Contains(granted, id) {
				as := id
				if now := claimNow(pg.UUID(id), snap); now != "" {
					as = uuid.MustParse(now)
				}
				granted, grantedAs = append(granted, id), append(grantedAs, as)
			}
		}
		theirs, err := q.CountWrittenByOthers(ctx, db.CountWrittenByOthersParams{KeyID: key.ID, Role: string(t.next.Role), Camp: t.camp(), Claims: granted})
		if err != nil {
			return err
		}
		if int(theirs) != len(granted) {
			return errBadRequest("not_theirs", "a side only grants what another wrote")
		}
	}
	if !moderates && b.Facts != nil {
		if err := answerChecks(ctx, q, d, t, *b.Facts, by); err != nil {
			return err
		}
	}
	if !moderates && b.Disputes != nil {
		for _, w := range *b.Disputes {
			if !slices.ContainsFunc(x.Situation, func(f api.StartingFact) bool { return f.Id == w.Fact }) {
				return errBadRequest("not_a_starting_fact", "contest a fact that the debate starts from")
			}
			if err := q.DisputeStartingFact(ctx, db.DisputeStartingFactParams{ID: uuid.New(), FactID: w.Fact, DebateID: situated(d), Side: sideNow(t), Text: strings.TrimSpace(w.Text), AuthorID: by}); err != nil {
				return err
			}
		}
	}
	if err := predictInTurn(ctx, q, d, key, x, b); err != nil {
		return err
	}
	if moderates && b.Wordings != nil {
		snap, err := store.LoadSnapshot(ctx, q, d.ID)
		if err != nil {
			return err
		}
		for _, w := range *b.Wordings {
			if err := proposeWording(ctx, q, d, snap, w, key.UserID, pg.UUID(t.exchange.ID)); err != nil {
				return err
			}
		}
	}
	if t.exchange.Camps {
		switch {
		case moderates:
			if b.Camps != nil && !t.next.Last {
				if err := s.nameCamps(ctx, q, d, key, t, *b.Camps); err != nil {
					return err
				}
			}
			if b.Issues != nil {
				if err := raiseIssues(ctx, q, d, t, *b.Issues); err != nil {
					return err
				}
			}
			if b.IssueClaims != nil {
				if err := fillIssues(ctx, q, d, t, *b.IssueClaims); err != nil {
					return err
				}
			}
		case !moderates && b.Stances != nil:
			if err := takeStances(ctx, q, d, t, *b.Stances); err != nil {
				return err
			}
		}
		if err := digInTurn(ctx, q, d, x, t, b); err != nil {
			return err
		}
	}
	notOpened := pgtype.Text{}
	if x.MayOpen != nil && *x.MayOpen && b.Opens == nil && b.NotOpened != nil {
		notOpened = pg.Text(strings.TrimSpace(*b.NotOpened))
	}
	over := db.LlmTurn{ExchangeID: t.exchange.ID, DebateID: d.ID, Number: int32(t.next.Number),
		Role: string(t.next.Role), Camp: t.camp(), Written: int32(t.written), Note: note, Defining: t.next.Phase == api.PhaseDefine}
	if err := q.AddTurn(ctx, db.AddTurnParams{ExchangeID: over.ExchangeID, DebateID: over.DebateID, Number: over.Number,
		Role: over.Role, Written: over.Written, Note: over.Note, Defining: over.Defining, Directions: directions, Granted: granted, Camp: over.Camp, GrantedAs: grantedAs, Asks: asks, AuthorID: by, NotOpened: notOpened}); err != nil {
		return err
	}
	if !moderates && b.Answer != nil {
		if err := wordAnswer(ctx, q, d, t, *b.Answer, b.AnswerFor, key.UserID); err != nil {
			return err
		}
	}
	if over.Defining && defined(append(t.turns, over), len(t.sides), int(t.exchange.MaxTurns)) {
		if _, err := startArguing(ctx, q, d, key.UserID); err != nil {
			return err
		}
	}
	nothing := moderates && !t.exchange.StatementID.Valid // it found nothing to argue about
	if t.exchange.Camps {
		nothing = len(t.turns) == 0 && (b.Camps == nil || len(*b.Camps) < minCamps)
	}
	if b.Opens != nil && x.MayOpen != nil && *x.MayOpen {
		opened, err := s.openAside(ctx, q, d, key, x, *b.Opens)
		if opened || err != nil { // it goes on, also if the moderator meant to end it
			return err
		}
	}
	reason := api.ExchangeDone
	switch {
	case t.next.Last && !t.silent && !t.exchange.ClosedBy.Valid:
		reason = api.ExchangeLimit
	case t.next.Last, nothing:
	case done:
		return q.CloseExchange(ctx, db.CloseExchangeParams{ID: t.exchange.ID, ClosedBy: pg.Int4(t.next.Number)})
	default:
		return nil
	}
	if _, err := q.EndExchange(ctx, db.EndExchangeParams{ID: t.exchange.ID, EndReason: pg.Text(string(reason))}); err != nil || x.Led == nil {
		return err
	}
	return q.CountSubQuestions(ctx, []uuid.UUID{d.ID}) // the one that waits for it takes it up
}
