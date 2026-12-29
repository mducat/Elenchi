package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	api "elenchi/internal/apigen"
	"elenchi/internal/calc"
	"elenchi/internal/db"
	"elenchi/internal/pg"
)

// A debate can argue about a calculation that all share: an answer is what it changes there, and a critique what it
// would put instead. A critique changes nothing by itself: whoever wrote what it aims at makes the change, or says why
// not. Visitors criticise as well, even where only models argue. internal/calc reads the formulas, within bounds.

const (
	maxVersions  = 12
	maxCritiques = 200 // in a debate
)

// calculation is that of a debate, with its versions and critiques.
type calculation struct {
	row       db.GetCalculationRow
	shared    calc.Model
	first     calc.Model
	versions  []calculationVersion
	critiques []db.ListCalculationCritiquesRow
}

type calculationVersion struct {
	db.CalculationVersion
	handle         string
	changes, first []calc.Change
	behind         []api.CalculationBehind // what was corrected for everybody, where it keeps its own
}

// calculationOf reads the calculation of a debate, or nil when it has none.
func calculationOf(ctx context.Context, q *db.Queries, debate uuid.UUID) (*calculation, error) {
	row, err := q.GetCalculation(ctx, debate)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	c := &calculation{row: row}
	if err := errors.Join(json.Unmarshal(row.Calculation.Content, &c.shared), json.Unmarshal(row.Calculation.First, &c.first)); err != nil {
		return nil, err
	}
	versions, err := q.ListCalculationVersions(ctx, debate)
	if err != nil {
		return nil, err
	}
	for _, r := range versions {
		v := calculationVersion{CalculationVersion: r.CalculationVersion, handle: r.Handle}
		if err := errors.Join(json.Unmarshal(v.Changes, &v.changes), json.Unmarshal(v.FirstChanges, &v.first), json.Unmarshal(v.Behind, &v.behind)); err != nil {
			return nil, err
		}
		c.versions = append(c.versions, v)
	}
	c.critiques, err = q.ListCalculationCritiques(ctx, debate)
	return c, err
}

// version finds one, or nil.
func (c *calculation) version(id uuid.NullUUID) *calculationVersion {
	at := slices.IndexFunc(c.versions, func(v calculationVersion) bool { return id.Valid && v.ID == id.UUID })
	if at < 0 {
		return nil
	}
	return &c.versions[at]
}

func (c *calculation) untouched() bool { return len(c.versions)+len(c.critiques) == 0 }

// errCalculation has whoever wrote a calculation know what is wrong with it.
func errCalculation(err error) error {
	var e *calc.Error
	if errors.As(err, &e) {
		return errUnprocessable("invalid_calculation", e.Error())
	}
	return err
}

// workedOut makes some changes, and checks what comes out of them.
func workedOut(m calc.Model, changes []calc.Change) (calc.Model, float64, error) {
	m, err := calc.Apply(m, changes)
	if err == nil {
		err = calc.Check(m)
	}
	if err != nil {
		return m, 0, errCalculation(err)
	}
	result, err := calc.Result(m)
	return m, result, errCalculation(err)
}

// calculationRights is what a person can do with the calculation of a debate.
type calculationRights struct {
	runs   bool // they run the debate
	writes bool // people write there
	on     bool // they are signed in, and the debate is not concluded
	user   uuid.UUID
}

func (s *Server) calculationRights(ctx context.Context, d db.Debate) calculationRights {
	u, signedIn := currentUser(ctx)
	r := calculationRights{on: signedIn && !d.ConcludedAt.Valid, user: u.ID, runs: signedIn && s.debateView(ctx, d).CanSet}
	r.writes = r.on && (r.runs || !modelsOnly(d))
	return r
}

// replies tells whether a person answers for what somebody wrote, themselves or through a model.
func (r calculationRights) replies(author uuid.UUID, model pgtype.Text) bool {
	return r.on && (author == r.user || r.runs && model.Valid)
}

func (r calculationRights) sets(c *calculation) bool {
	return r.writes && (c == nil || c.untouched() && (r.runs || c.row.Calculation.AuthorID == r.user))
}

func (r calculationRights) deletes(c *calculation) bool {
	return c != nil && r.on && (r.runs || c.untouched() && c.row.Calculation.AuthorID == r.user)
}

func shownHandle(h string) *string {
	if h == "" || strings.HasPrefix(h, "deleted-") {
		return nil
	}
	return &h
}

func floatPtr(f pgtype.Float8) *float64 {
	if !f.Valid {
		return nil
	}
	return &f.Float64
}

func (s *Server) calculationView(ctx context.Context, d db.Debate) (api.DebateCalculation, error) {
	c, err := calculationOf(ctx, s.Store.Q, d.ID)
	may := s.calculationRights(ctx, d)
	out := api.DebateCalculation{Versions: []api.CalculationVersion{}, Critiques: []api.CalculationCritique{},
		CanWrite: may.sets(c), CanDelete: may.deletes(c), CanAdd: c != nil && may.writes && len(c.versions) < maxVersions, CanCriticize: c != nil && may.on && len(c.critiques) < maxCritiques}
	if err != nil || c == nil {
		return out, err
	}
	of := c.row.Calculation
	out.Shared, out.First, out.Author, out.Model = &c.shared, &c.first, shownHandle(c.row.Handle), pg.StrPtr(of.Model)
	at := ts(of.CreatedAt)
	out.CreatedAt = &at
	for _, v := range c.versions {
		w := api.CalculationVersion{Id: v.ID, Name: v.Name, Answer: v.Answer, FirstAnswer: pg.StrPtr(v.FirstAnswer), Reading: pg.StrPtr(v.Reading), Changes: v.changes, FirstChanges: v.first, Behind: v.behind,
			Author: shownHandle(v.handle), Model: pg.StrPtr(v.Model), CreatedAt: ts(v.CreatedAt), CanDelete: may.on && (may.runs || v.AuthorID == may.user), CanReply: may.replies(v.AuthorID, v.Model)}
		if err := json.Unmarshal(v.LeftOut, &w.LeftOut); err != nil {
			return out, err
		}
		out.Versions = append(out.Versions, w)
	}
	for _, r := range c.critiques {
		k := r.CalculationCritique
		w := api.CalculationCritique{Id: k.ID, VersionId: pg.UUIDOrNil(k.VersionID), Kind: api.CalculationCritiqueKind(k.Kind), Target: pg.StrPtr(k.Target), Text: k.Text,
			Was: floatPtr(k.Was), Would: floatPtr(k.Would), Url: pg.StrPtr(k.Url), Quote: pg.StrPtr(k.Quote), Speaker: pg.StrPtr(k.Speaker), Author: shownHandle(r.Handle),
			Model: pg.StrPtr(k.Model), CreatedAt: ts(k.CreatedAt), CanDelete: may.on && (may.runs || k.AuthorID == may.user && !k.Verdict.Valid)}
		if err := json.Unmarshal(k.Changes, &w.Changes); err != nil {
			return out, err
		}
		if k.Verdict.Valid {
			w.Reply = &api.CalculationReply{Verdict: api.CalculationVerdict(k.Verdict.String), Text: pg.StrPtr(k.Reply), Changes: []calc.Change{}, Author: shownHandle(r.Replier.String), Model: pg.StrPtr(k.ReplyModel), CreatedAt: ts(k.RepliedAt)}
			if err := json.Unmarshal(k.ReplyChanges, &w.Reply.Changes); err != nil {
				return out, err
			}
			if k.NotApplied {
				w.Reply.NotApplied = &k.NotApplied
			}
		}
		if k.Verdict.Valid && !k.NotApplied {
			w.CanReply = false
		} else if v := c.version(k.VersionID); v != nil {
			w.CanReply = may.replies(v.AuthorID, v.Model)
		} else {
			w.CanReply = may.replies(of.AuthorID, of.Model)
		}
		out.Critiques = append(out.Critiques, w)
	}
	return out, nil
}

func (s *Server) GetCalculation(ctx context.Context, req api.GetCalculationRequestObject) (api.GetCalculationResponseObject, error) {
	d, err := s.readableDebate(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	out, err := s.calculationView(ctx, d)
	return api.GetCalculation200JSONResponse{CalculationJSONResponse: api.CalculationJSONResponse(out)}, err
}

// onCalculation does something to the calculation of a debate, for somebody signed in, while nobody else does.
func (s *Server) onCalculation(ctx context.Context, debate uuid.UUID, do func(q *db.Queries, c *calculation, may calculationRights) error) (out api.CalculationJSONResponse, err error) {
	if _, err := requireUser(ctx); err != nil {
		return out, err
	}
	d, err := s.unconcluded(ctx, debate)
	if err != nil {
		return out, err
	}
	may := s.calculationRights(ctx, d)
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		now, err := q.LockDebate(ctx, d.ID)
		if err != nil {
			return err
		}
		if now.ConcludedAt.Valid { // meanwhile
			return errDebateConcluded()
		}
		c, err := calculationOf(ctx, q, d.ID)
		if err != nil {
			return err
		}
		return do(q, c, may)
	})
	if err != nil {
		return out, err
	}
	view, err := s.calculationView(ctx, d)
	return api.CalculationJSONResponse(view), err
}

func errNoCalculation() error { return errNotFound("calculation") }

// writer is who writes about a calculation: a person, or a model for them, that may speak for a camp.
type writer struct {
	user          uuid.UUID
	model, speaks string
}

func (w writer) sets(ctx context.Context, q *db.Queries, debate uuid.UUID, m calc.Model) error {
	if _, _, err := workedOut(m, nil); err != nil {
		return err
	}
	content, err := json.Marshal(m)
	if err != nil {
		return err
	}
	return q.SetCalculation(ctx, db.SetCalculationParams{DebateID: debate, Content: content, AuthorID: w.user, Model: pg.Text(w.model)})
}

func (w writer) adds(ctx context.Context, q *db.Queries, c *calculation, v api.NewCalculationVersion) error {
	name := strings.Join(strings.Fields(v.Name), " ")
	if name == "" || strings.TrimSpace(v.Answer) == "" {
		return errBadRequest("name_required", "a version has a name, and says what it answers")
	}
	if len(c.versions) >= maxVersions {
		return errConflict("too_many_versions", "this calculation has as many versions as it can")
	}
	if slices.ContainsFunc(c.versions, func(o calculationVersion) bool { return strings.EqualFold(o.Name, name) }) {
		return errConflict("name_taken", "another version has this name")
	}
	if _, _, err := workedOut(c.shared, v.Changes); err != nil {
		return err
	}
	left := []string{}
	if v.LeftOut != nil {
		left = *v.LeftOut
	}
	changes, err := json.Marshal(v.Changes)
	leftOut, e := json.Marshal(left)
	if err = errors.Join(err, e); err != nil {
		return err
	}
	return q.AddCalculationVersion(ctx, db.AddCalculationVersionParams{ID: uuid.New(), DebateID: c.row.Calculation.DebateID, Name: name, Answer: strings.TrimSpace(v.Answer),
		Reading: pg.TextPtr(v.Reading), LeftOut: leftOut, Changes: changes, AuthorID: w.user, Model: pg.Text(w.model)})
}

// concludes has a camp say again what it answers, and what the calculation shows for it.
func (w writer) concludes(ctx context.Context, q *db.Queries, v *calculationVersion, c api.CalculationConclusion) error {
	answer, reading := strings.TrimSpace(c.Answer), strings.TrimSpace(c.Reading)
	if answer == "" || reading == "" {
		return errBadRequest("text_required", "say what the answer is, and what the calculation shows for it")
	}
	return q.ConcludeCalculationVersion(ctx, db.ConcludeCalculationVersionParams{ID: v.ID, Answer: answer, Reading: pg.Text(reading)})
}

func (w writer) criticizes(ctx context.Context, q *db.Queries, c *calculation, k api.NewCalculationCritique) error {
	if len(c.critiques) >= maxCritiques {
		return errConflict("too_many_critiques", "this calculation has as many critiques as it can")
	}
	var changes []calc.Change
	if v := c.version(pg.UUIDPtr(k.VersionId)); v != nil {
		changes = v.changes
	} else if k.VersionId != nil {
		return errNotFound("version")
	}
	m, was, err := workedOut(c.shared, changes)
	if err != nil {
		return err
	}
	p := db.AddCalculationCritiqueParams{ID: uuid.New(), DebateID: c.row.Calculation.DebateID, VersionID: pg.UUIDPtr(k.VersionId), Kind: string(k.Kind), Text: strings.TrimSpace(k.Text),
		Url: pg.TextPtr(k.Url), Quote: pg.TextPtr(k.Quote), Speaker: pg.Text(w.speaks), AuthorID: w.user, Model: pg.Text(w.model), Changes: json.RawMessage("[]")}
	if p.Text == "" {
		return errBadRequest("text_required", "say what is wrong")
	}
	if k.Url != nil && *k.Url != "" {
		if u, err := url.Parse(*k.Url); err != nil || u.Scheme != "https" && u.Scheme != "http" || u.Host == "" {
			return errBadRequest("invalid_url", "give the address of a page, with https://")
		}
	}
	if k.Target != nil && *k.Target != "" {
		if !m.Has(*k.Target) {
			return errBadRequest("not_a_target", "a critique aims at a value, a line or a stock of what it criticises")
		}
		p.Target = pg.TextPtr(k.Target)
	} else if k.Kind != api.CritiqueOfOmission {
		return errBadRequest("target_required", "say which value, line or stock is wrong")
	}
	if k.Changes != nil && len(*k.Changes) > 0 {
		_, would, err := workedOut(m, *k.Changes)
		if err != nil {
			return err
		}
		if p.Changes, err = json.Marshal(*k.Changes); err != nil {
			return err
		}
		p.Was, p.Would = pgtype.Float8{Float64: was, Valid: true}, pgtype.Float8{Float64: would, Valid: true}
	}
	return q.AddCalculationCritique(ctx, p)
}

// replies answers a critique, and makes the changes that the answer comes with.
func (w writer) replies(ctx context.Context, q *db.Queries, c *calculation, k db.CalculationCritique, r api.CalculationReplyInput) error {
	if k.Verdict.Valid && !k.NotApplied {
		return errConflict("answered", "this critique was answered already")
	}
	text, changes := strings.TrimSpace(r.Text), []calc.Change{}
	if r.Changes != nil {
		changes = append(changes, *r.Changes...)
	}
	if r.Verdict == api.CritiqueRefused && len(changes) > 0 {
		return errBadRequest("refused_changes", "nothing is changed after a critique that is refused")
	}
	lost := r.NotApplied != nil && *r.NotApplied
	if lost && (w.model == "" || len(changes) > 0 || r.Verdict == api.CritiqueRefused) {
		return errBadRequest("invalid_not_applied", "only a model says that it could not write what it agreed to, and then it changes nothing")
	}
	if text == "" && r.Verdict != api.CritiqueAccepted {
		return errBadRequest("text_required", "say why, unless you accept it")
	}
	if len(changes) > 0 {
		if err := c.change(ctx, q, k.VersionID, changes); err != nil {
			return err
		}
	}
	raw, err := json.Marshal(changes)
	if err != nil {
		return err
	}
	return q.ReplyToCalculationCritique(ctx, db.ReplyToCalculationCritiqueParams{ID: k.ID, Verdict: pg.Text(string(r.Verdict)), Reply: pg.Text(text), ReplyChanges: raw, RepliedBy: pg.UUID(w.user), ReplyModel: pg.Text(w.model), NotApplied: lost})
}

// change makes some changes in a version, or for everybody in what all share: then every version has to hold.
func (c *calculation) change(ctx context.Context, q *db.Queries, version uuid.NullUUID, changes []calc.Change) error {
	if v := c.version(version); v != nil {
		return c.updates(ctx, q, v, api.CalculationUpdate{Changes: &changes})
	}
	m, _, err := workedOut(c.shared, changes)
	if err != nil {
		return err
	}
	for _, v := range c.versions {
		with, _, err := workedOut(m, v.changes)
		if err != nil {
			return errConflict("breaks_version", "the version “"+v.Name+"” could no longer be worked out: "+err.Error())
		}
		behind := slices.Clone(v.behind)
		for _, k := range changes {
			if m.Reads(k.ID) == c.shared.Reads(k.ID) || !calc.Rewrites(v.changes, k.ID) {
				continue
			}
			behind = slices.DeleteFunc(behind, func(b api.CalculationBehind) bool { return b.Id == k.ID }) // a reason was given for what stood there before
			if with.Reads(k.ID) != m.Reads(k.ID) {
				behind = append(behind, api.CalculationBehind{Id: k.ID})
			}
		}
		if err := v.keeps(ctx, q, v.changes, behind); err != nil {
			return err
		}
	}
	raw, err := json.Marshal(m)
	if err != nil {
		return err
	}
	return q.ChangeCalculation(ctx, db.ChangeCalculationParams{DebateID: c.row.Calculation.DebateID, Content: raw})
}

// updates changes a version, and keeps what it is still behind on: a correction counts as taken up once its author wrote something else there.
func (c *calculation) updates(ctx context.Context, q *db.Queries, v *calculationVersion, u api.CalculationUpdate) error {
	all := slices.Clone(v.changes)
	if u.Changes != nil {
		all = append(all, *u.Changes...)
	}
	if len(all) > calc.MaxChanges {
		return errConflict("too_many_changes", "this version changes as many things as it can")
	}
	was, _, err := workedOut(c.shared, v.changes)
	if err != nil {
		return err
	}
	now, _, err := workedOut(c.shared, all)
	if err != nil {
		return err
	}
	behind := slices.DeleteFunc(slices.Clone(v.behind), func(b api.CalculationBehind) bool { return now.Reads(b.Id) != was.Reads(b.Id) })
	if u.Keeps != nil {
		for _, k := range *u.Keeps {
			why := strings.TrimSpace(k.Why)
			at := slices.IndexFunc(behind, func(b api.CalculationBehind) bool { return b.Id == k.Id })
			if at < 0 || why == "" {
				return errBadRequest("invalid_keeps", "say why only for something that was corrected for everybody and that this version still has its own way")
			}
			behind[at].Why = &why
		}
	}
	return v.keeps(ctx, q, all, behind)
}

// keeps saves the changes of a version and what it is behind on.
func (v calculationVersion) keeps(ctx context.Context, q *db.Queries, changes []calc.Change, behind []api.CalculationBehind) error {
	raw, err := json.Marshal(changes)
	late, e := json.Marshal(behind)
	if err = errors.Join(err, e); err != nil {
		return err
	}
	return q.ChangeCalculationVersion(ctx, db.ChangeCalculationVersionParams{ID: v.ID, Changes: raw, Behind: late})
}

func (s *Server) SetCalculation(ctx context.Context, req api.SetCalculationRequestObject) (api.SetCalculationResponseObject, error) {
	out, err := s.onCalculation(ctx, req.DebateId, func(q *db.Queries, c *calculation, may calculationRights) error {
		if !may.writes {
			return errModelsOnly()
		}
		if !may.sets(c) {
			return errConflict("calculation_exists", "this debate has its calculation: criticise it, or add a version of it")
		}
		return writer{user: may.user}.sets(ctx, q, req.DebateId, *req.Body)
	})
	return api.SetCalculation200JSONResponse{CalculationJSONResponse: out}, err
}

func (s *Server) DeleteCalculation(ctx context.Context, req api.DeleteCalculationRequestObject) (api.DeleteCalculationResponseObject, error) {
	_, err := s.onCalculation(ctx, req.DebateId, func(q *db.Queries, c *calculation, may calculationRights) error {
		if c == nil {
			return errNoCalculation()
		}
		if !may.deletes(c) {
			return errForbidden("cannot_delete", "whoever runs the debate can take its calculation away")
		}
		return q.DeleteCalculation(ctx, req.DebateId)
	})
	return api.DeleteCalculation204Response{}, err
}

func (s *Server) AddCalculationVersion(ctx context.Context, req api.AddCalculationVersionRequestObject) (api.AddCalculationVersionResponseObject, error) {
	out, err := s.onCalculation(ctx, req.DebateId, func(q *db.Queries, c *calculation, may calculationRights) error {
		if !may.writes {
			return errModelsOnly()
		}
		if c == nil {
			return errNoCalculation()
		}
		return writer{user: may.user}.adds(ctx, q, c, *req.Body)
	})
	return api.AddCalculationVersion200JSONResponse{CalculationJSONResponse: out}, err
}

func (s *Server) DeleteCalculationVersion(ctx context.Context, req api.DeleteCalculationVersionRequestObject) (api.DeleteCalculationVersionResponseObject, error) {
	_, err := s.onCalculation(ctx, req.DebateId, func(q *db.Queries, c *calculation, may calculationRights) error {
		if c == nil {
			return errNoCalculation()
		}
		v := c.version(pg.UUID(req.VersionId))
		if v == nil {
			return errNotFound("version")
		}
		if !may.runs && v.AuthorID != may.user {
			return errForbidden("cannot_delete", "only who wrote this version, or runs the debate, can take it away")
		}
		return q.DeleteCalculationVersion(ctx, v.ID)
	})
	return api.DeleteCalculationVersion204Response{}, err
}

func (s *Server) CriticizeCalculation(ctx context.Context, req api.CriticizeCalculationRequestObject) (api.CriticizeCalculationResponseObject, error) {
	out, err := s.onCalculation(ctx, req.DebateId, func(q *db.Queries, c *calculation, may calculationRights) error {
		if c == nil {
			return errNoCalculation()
		}
		return writer{user: may.user}.criticizes(ctx, q, c, *req.Body)
	})
	return api.CriticizeCalculation200JSONResponse{CalculationJSONResponse: out}, err
}

// critique finds one of those of a calculation.
func (c *calculation) critique(id uuid.UUID) (k db.CalculationCritique, err error) {
	if c == nil {
		return k, errNoCalculation()
	}
	at := slices.IndexFunc(c.critiques, func(r db.ListCalculationCritiquesRow) bool { return r.CalculationCritique.ID == id })
	if at < 0 {
		return k, errNotFound("critique")
	}
	return c.critiques[at].CalculationCritique, nil
}

func (s *Server) DeleteCalculationCritique(ctx context.Context, req api.DeleteCalculationCritiqueRequestObject) (api.DeleteCalculationCritiqueResponseObject, error) {
	_, err := s.onCalculation(ctx, req.DebateId, func(q *db.Queries, c *calculation, may calculationRights) error {
		k, err := c.critique(req.CritiqueId)
		if err != nil {
			return err
		}
		if !may.runs && (k.AuthorID != may.user || k.Verdict.Valid) {
			return errForbidden("cannot_delete", "only who wrote this critique can take it away, until it is answered")
		}
		return q.DeleteCalculationCritique(ctx, k.ID)
	})
	return api.DeleteCalculationCritique204Response{}, err
}

func (s *Server) ReplyToCalculationCritique(ctx context.Context, req api.ReplyToCalculationCritiqueRequestObject) (api.ReplyToCalculationCritiqueResponseObject, error) {
	out, err := s.onCalculation(ctx, req.DebateId, func(q *db.Queries, c *calculation, may calculationRights) error {
		k, err := c.critique(req.CritiqueId)
		if err != nil {
			return err
		}
		author, model := c.row.Calculation.AuthorID, c.row.Calculation.Model
		if v := c.version(k.VersionID); v != nil {
			author, model = v.AuthorID, v.Model
		}
		if !may.replies(author, model) {
			return errForbidden("not_yours", "whoever wrote what is criticised answers")
		}
		return writer{user: may.user}.replies(ctx, q, c, k, *req.Body)
	})
	return api.ReplyToCalculationCritique200JSONResponse{CalculationJSONResponse: out}, err
}
