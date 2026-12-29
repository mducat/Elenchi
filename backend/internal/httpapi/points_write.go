package httpapi

import (
	"context"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	api "elenchi/internal/apigen"
	"elenchi/internal/argumentation"
	"elenchi/internal/db"
	"elenchi/internal/extraction"
	"elenchi/internal/pg"
	"elenchi/internal/store"
)

// Writing on a point. Its author took a view, or answers a claim: what the message does is known, so that it enters the arguments
// at once, as one claim, proposed to the reviewers like any other. They can place it again afterwards.

func (p *pointsOf) point(id uuid.UUID) (api.Point, error) {
	all := p.all()
	n := slices.IndexFunc(all, func(v api.Point) bool { return v.Id == id })
	if n < 0 {
		return api.Point{}, errNotFound("point")
	}
	return all[n], nil
}

func (s *Server) ChoosePointView(ctx context.Context, req api.ChoosePointViewRequestObject) (api.ChoosePointViewResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	d, err := s.readableDebate(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	if req.Body.View == nil {
		return api.ChoosePointView204Response{}, s.Store.Q.DropPointChoice(ctx, db.DropPointChoiceParams{UserID: u.ID, PointID: req.PointId})
	}
	p, err := s.readPoints(ctx, s.Store.Q, d)
	if err != nil {
		return nil, err
	}
	v, err := p.point(req.PointId)
	if err != nil {
		return nil, err
	}
	if key := *req.Body.View; key != viewUnsure && !slices.ContainsFunc(v.Views, func(w api.PointView) bool { return w.Key == key }) {
		return nil, errNotFound("view")
	}
	return api.ChoosePointView204Response{}, s.Store.Q.SetPointChoice(ctx, db.SetPointChoiceParams{UserID: u.ID, DebateID: d.ID, PointID: v.Id, View: *req.Body.View})
}

func (s *Server) PostOnPoint(ctx context.Context, req api.PostOnPointRequestObject) (api.PostOnPointResponseObject, error) {
	text := strings.TrimSpace(req.Body.Text)
	if err := validText(text); err != nil {
		return nil, err
	}
	var c db.Contribution
	err := s.onPoint(ctx, req.DebateId, req.PointId, func(ctx context.Context, q *db.Queries, u db.AppUser, p *pointsOf, v api.Point) error {
		var err error
		if c, err = post(ctx, q, p.debate, u, text, req.Body.Place.Answers); err != nil {
			return err
		}
		return s.place(ctx, q, u, p, v, c, db.PlacePostParams{ContributionID: c.ID, DebateID: c.DebateID, PointID: v.Id}, req.Body.Place)
	})
	if err != nil {
		return nil, err
	}
	return api.PostOnPoint201JSONResponse{ContributionId: c.ID}, nil
}

func (s *Server) AddPointView(ctx context.Context, req api.AddPointViewRequestObject) (api.AddPointViewResponseObject, error) {
	text, why := strings.TrimSpace(req.Body.Text), ""
	if req.Body.Reason != nil {
		why = strings.TrimSpace(*req.Body.Reason)
	}
	if err := validText(text); err != nil {
		return nil, err
	}
	if utf8.RuneCountInString(text) < 3 || !utf8.ValidString(why) {
		return nil, errBadRequest("invalid_text", "say what you propose")
	}
	var c db.Contribution
	var key string
	err := s.onPoint(ctx, req.DebateId, req.PointId, func(ctx context.Context, q *db.Queries, u db.AppUser, p *pointsOf, v api.Point) error {
		if slices.ContainsFunc(v.Views, func(w api.PointView) bool { return w.Text != nil && strings.EqualFold(*w.Text, text) }) {
			return errConflict("already_view", "this view is there already")
		}
		whole := text
		if why != "" {
			whole += "\n\n" + why
		}
		var err error
		if c, err = post(ctx, q, p.debate, u, whole, nil); err != nil {
			return err
		}
		kind := ""
		if v.Kind == api.PointQUESTION {
			kind = answerKind(p.debate)
		}
		st, err := says(ctx, q, p.debate, u, c, text, kind, 0)
		if err != nil {
			return err
		}
		if v.Kind == api.PointQUESTION {
			if added, err := addAnswer(ctx, q, p.debate.ID, st.ID, u.ID); err != nil {
				return err
			} else if !added {
				return errConflict("already_view", "this view is there already")
			}
		}
		if err := acceptOwnClaim(ctx, q, u, st); err != nil {
			return err
		}
		if why != "" {
			reason, err := says(ctx, q, p.debate, u, c, why, "", utf8.RuneCountInString(text)+2)
			if err != nil {
				return err
			}
			if err := s.link(ctx, q, u, p.debate, c, reason, st.ID, api.FOR, false); err != nil {
				return err
			}
		}
		key = st.CanonicalID.UUID.String()
		if err := q.SetPointChoice(ctx, db.SetPointChoiceParams{UserID: u.ID, DebateID: p.debate.ID, PointID: v.Id, View: key}); err != nil {
			return err
		}
		return q.PlacePost(ctx, db.PlacePostParams{ContributionID: c.ID, DebateID: c.DebateID, PointID: v.Id, StatementID: st.CanonicalID, Adds: true})
	})
	if err != nil {
		return nil, err
	}
	return api.AddPointView201JSONResponse{ContributionId: c.ID, View: &key}, nil
}

func (s *Server) PlaceContribution(ctx context.Context, req api.PlaceContributionRequestObject) (api.PlaceContributionResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	return api.PlaceContribution204Response{}, s.changePost(ctx, req.ContributionId, func(ctx context.Context, q *db.Queries, c db.Contribution) error {
		was, err := q.GetPointPost(ctx, c.ID)
		if errors.Is(err, pgx.ErrNoRows) {
			return errConflict("not_on_a_point", "this post was not written on a point")
		}
		if err != nil {
			return err
		}
		switch {
		case c.WithdrawnAt.Valid:
			return errConflict("withdrawn", "put this post back first")
		case was.Adds:
			return errConflict("adds_a_view", "this post adds a view: it can only be withdrawn")
		}
		links, err := q.ListLinksOfPost(ctx, c.ID)
		if err != nil {
			return err
		}
		for _, l := range links {
			if kept(string(l.ReviewStatus)) {
				if err := (proposal{kind: l.Kind, id: l.ID}).leave(ctx, q, u.ID); err != nil {
					return err
				}
			}
		}
		d, err := q.GetDebate(ctx, c.DebateID)
		if err != nil {
			return err
		}
		p, err := s.readPoints(ctx, q, d)
		if err != nil {
			return err
		}
		v, err := p.point(was.PointID)
		if err != nil {
			// The claim disputed is none any more once its only objection is placed elsewhere: it is still what the message is about.
			if v = p.around(was.PointID); v.Id == uuid.Nil {
				return err
			}
		}
		return s.place(ctx, q, u, p, v, c, db.PlacePostParams{ContributionID: c.ID, DebateID: c.DebateID, PointID: v.Id, StatementID: was.StatementID}, *req.Body)
	})
}

// around gives a claim as a point, whether somebody objects to it or not.
func (p *pointsOf) around(claim uuid.UUID) api.Point {
	if now := claimNow(pg.UUID(claim), p.snap); p.readable(now) {
		return api.Point{Id: claim, Kind: api.PointCLAIM, Text: p.statements[now].Text, Views: []api.PointView{{Key: viewYes}, {Key: viewNo}}}
	}
	return api.Point{}
}

// onPoint lets somebody write on a point of a debate, in a transaction.
func (s *Server) onPoint(ctx context.Context, debate, point uuid.UUID, do func(context.Context, *db.Queries, db.AppUser, *pointsOf, api.Point) error) error {
	u, err := requireUser(ctx)
	if err != nil {
		return err
	}
	d, err := s.readableDebate(ctx, debate)
	if err != nil {
		return err
	}
	if debateSettings(d).Defining {
		return errDefineFirst()
	}
	return s.Store.InTx(ctx, func(q *db.Queries) error {
		p, err := s.readPoints(ctx, q, d)
		if err != nil {
			return err
		}
		v, err := p.point(point)
		if err != nil {
			return err
		}
		return do(ctx, q, u, p, v)
	})
}

// post publishes a message that nothing reads. An objection tells the author of the claim that it answers by itself.
func post(ctx context.Context, q *db.Queries, d db.Debate, u db.AppUser, text string, answers *uuid.UUID) (db.Contribution, error) {
	p := db.CreateContributionParams{ID: uuid.New(), DebateID: d.ID, AuthorID: u.ID, Text: text, Language: d.Language, Visibility: "PUBLIC"}
	if answers != nil {
		var err error
		if p.ReplyToID, p.ReplyToStatementID, _, err = replyTarget(ctx, q, d.ID, nil, answers); err != nil {
			return db.Contribution{}, err
		}
	}
	return publishPost(ctx, q, p, uuid.NullUUID{})
}

// says makes a claim of what a post says from some place, or finds the one of the debate that says it already.
func says(ctx context.Context, q *db.Queries, d db.Debate, u db.AppUser, c db.Contribution, text, kind string, at int) (db.Statement, error) {
	st, err := claimOf(ctx, q, d, u.ID, nil, &text, kind)
	if err != nil {
		return st, err
	}
	return st, linkOccurrence(ctx, q, d.ID, st.ID, occurrenceRef{c.ID, at, at + utf8.RuneCountInString(text)}, u.ID)
}

// link has the claim of a post speak for another one, or against it.
func (s *Server) link(ctx context.Context, q *db.Queries, u db.AppUser, d db.Debate, c db.Contribution, claim db.Statement, to uuid.UUID, side api.Side, limits bool) error {
	snap, err := store.LoadSnapshot(ctx, q, d.ID)
	if err != nil {
		return err
	}
	target := argumentation.Finder(snap)(to.String())
	if target == "" {
		return errClaimWithdrawn()
	}
	made, err := linkClaim(ctx, q, d, snap, claim, target, side, u.ID, pg.UUID(c.ID))
	if err != nil {
		return err
	}
	if made.InferenceId != nil {
		return acceptOwnArgument(ctx, q, u, *made.InferenceId)
	}
	if limits {
		if err := q.SayObjectionType(ctx, db.SayObjectionTypeParams{ID: uuid.New(), ConflictID: *made.ConflictId, SaidBy: string(api.SaidByAUTHOR),
			Type: string(api.ObjectionLIMIT), CreatedBy: pg.UUID(u.ID)}); err != nil {
			return err
		}
	}
	return acceptOwnClaim(ctx, q, u, claim)
}

// place puts a post where its author says, whose former links are gone.
func (s *Server) place(ctx context.Context, q *db.Queries, u db.AppUser, p *pointsOf, v api.Point, c db.Contribution, row db.PlacePostParams, at api.PointPlace) error {
	if at.View != nil && at.Answers != nil || at.Limits != nil && *at.Limits && at.Answers == nil {
		return errBadRequest("invalid_place", "a message gives a reason for a view, or answers a claim that it may only limit, or is a remark")
	}
	if at.View == nil && at.Answers == nil { // it argues for nothing any more
		if row.StatementID.Valid {
			claims, err := q.ListClaimsForPost(ctx, db.ListClaimsForPostParams{Post: c.ID, Ids: []uuid.UUID{row.StatementID.UUID}})
			if err != nil {
				return err
			}
			for _, x := range claims {
				if x.Own && !x.Held && x.Statement.Status != db.EditorialStatusRETRACTED {
					if err := withdrawClaim(ctx, q, x.Statement, u.ID, "withdrawn"); err != nil {
						return err
					}
				}
			}
		}
		return q.PlacePost(ctx, row)
	}

	var st db.Statement
	var err error
	if row.StatementID.Valid {
		if st, err = q.GetDebateStatement(ctx, db.GetDebateStatementParams{StatementID: row.StatementID.UUID, DebateID: c.DebateID}); err != nil {
			return err
		}
		if st.Status == db.EditorialStatusRETRACTED {
			st, err = putClaimBack(ctx, q, st, u.ID, "put back")
		}
	} else {
		if utf8.RuneCountInString(c.Text) > maxClaim {
			return errBadRequest("too_long", "a message placed among the arguments has 1000 characters at most")
		}
		st, err = says(ctx, q, p.debate, u, c, c.Text, "", 0)
	}
	if err != nil {
		return err
	}
	row.StatementID = st.CanonicalID

	var to uuid.UUID
	side, limits := api.FOR, false
	if at.Answers != nil {
		answered, err := claimIn(ctx, q, c.DebateID, *at.Answers)
		if err != nil {
			return err
		}
		to, side, limits = answered.ID, api.AGAINST, at.Limits != nil && *at.Limits
		row.Answers, row.Limits = answered.CanonicalID, limits
	} else {
		if to, side, err = s.behind(ctx, q, p, v, *at.View); err != nil {
			return err
		}
		row.View = pg.Text(*at.View)
	}
	if err := s.link(ctx, q, u, p.debate, c, st, to, side, limits); err != nil {
		return err
	}
	return q.PlacePost(ctx, row)
}

// behind gives the claim that a reason for a view bears on, and how.
func (s *Server) behind(ctx context.Context, q *db.Queries, p *pointsOf, v api.Point, key string) (uuid.UUID, api.Side, error) {
	if !slices.ContainsFunc(v.Views, func(w api.PointView) bool { return w.Key == key }) {
		return uuid.Nil, "", errNotFound("view")
	}
	sides := map[bool]api.Side{true: api.FOR, false: api.AGAINST}
	if v.Kind == api.PointCLAIM && (key == viewYes || key == viewNo) {
		return uuid.MustParse(claimNow(pg.UUID(v.Id), p.snap)), sides[key == viewYes], nil
	}
	if v.Kind == api.PointISSUE {
		if n := slices.IndexFunc(p.sides, func(c db.LlmCamp) bool { return campKey(c) == key }); n >= 0 {
			i := p.issues[slices.IndexFunc(p.issues, func(i api.LLMIssue) bool { return i.Id == v.Id })]
			camp := p.sides[n]
			stance := p.latest(i, camp.Name, nil)
			if text := proposed(*stance); text != "" {
				st, err := s.sayFor(ctx, q, p, text, camp, api.RoleCamp)
				return st, api.FOR, err
			}
			st, err := s.sayFor(ctx, q, p, i.Text, camp, api.RoleModerator)
			return st, sides[stance.Holds], err
		}
	}
	first, err := uuid.Parse(key)
	if err != nil {
		return uuid.Nil, "", errNotFound("view")
	}
	st, err := claimIn(ctx, q, p.debate.ID, first)
	return st.ID, api.FOR, err
}

// sayFor makes a claim of the words of an issue, or of what a camp proposes on it, the first time that somebody argues about them.
// It is under the name of the agent that wrote them. What a camp proposes says more precisely what it defends.
func (s *Server) sayFor(ctx context.Context, q *db.Queries, p *pointsOf, text string, camp db.LlmCamp, role api.LLMRole) (uuid.UUID, error) {
	if id := p.worded(text); id != "" {
		return uuid.Parse(id)
	}
	key, err := q.GetLLMKey(ctx, p.exchange.KeyID)
	if err != nil {
		return uuid.Nil, err
	}
	row := db.CreateLLMProposalParams{ID: uuid.New(), DebateID: p.debate.ID, KeyID: key.ID, Gap: gapAssumption, TargetID: camp.StatementID, Text: text, Role: pg.Text(string(role))}
	if role == api.RoleCamp {
		row.Camp = pg.Text(camp.Name)
	}
	if _, err := q.CreateLLMProposal(ctx, row); err != nil {
		return uuid.Nil, err
	}
	st, err := createStatement(ctx, q, newStatement{DebateID: p.debate.ID, Text: text, Kind: extraction.Classify(text), Language: p.debate.Language, Actor: key.UserID})
	if err != nil {
		return uuid.Nil, err
	}
	if role == api.RoleCamp {
		if _, err := q.CreateStatementRelation(ctx, db.CreateStatementRelationParams{ID: uuid.New(), Kind: db.StatementRelKindREFINES, FromID: st.ID, ToID: camp.StatementID.UUID,
			ReviewStatus: db.ReviewStatusVALIDATED, Evidence: []byte("{}"), CreatedBy: pg.UUID(key.UserID)}); err != nil {
			return uuid.Nil, err
		}
	}
	return st.ID, q.AcceptLLMProposal(ctx, db.AcceptLLMProposalParams{ID: row.ID, AcceptedBy: pg.UUID(key.UserID), StatementID: st.CanonicalID})
}
