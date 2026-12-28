package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	apigen "elenchi/internal/apigen"
	"elenchi/internal/argumentation"
	"elenchi/internal/db"
	"elenchi/internal/domain"
	"elenchi/internal/i18n"
	"elenchi/internal/pg"
	"elenchi/internal/store"
)

// --- What would change a conclusion (§7.5) --------------------------------------------

func (s *Server) GetWhatIf(ctx context.Context, req apigen.GetWhatIfRequestObject) (apigen.GetWhatIfResponseObject, error) {
	d, err := s.readableDebate(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	p := req.Params
	sem := argumentation.SemGrounded
	if p.Semantics != nil {
		sem = argumentation.Semantics(*p.Semantics)
	}
	profile := argumentation.Profile{}
	if p.ValueProfileId != nil {
		vp, err := s.Store.Q.GetValueProfile(ctx, *p.ValueProfileId)
		if err != nil {
			return nil, err
		}
		owner := viewerID(ctx)
		if !vp.IsPublic && (!vp.OwnerID.Valid || !owner.Valid || vp.OwnerID.UUID != owner.UUID) {
			return nil, errNotFound("value profile")
		}
		profile.ID = vp.ID.String()
		if err := json.Unmarshal(vp.Priorities, &profile.Priorities); err != nil {
			return nil, err
		}
	}
	snap, err := store.LoadSnapshot(ctx, s.Store.Q, d.ID)
	if err != nil {
		return nil, err
	}
	target := p.Statement.String()
	found := false
	for _, st := range snap.Statements {
		found = found || st.ID == target
	}
	if !found {
		return nil, errNotFound("statement in this debate")
	}
	opt := argumentation.DefaultWhatIf()
	if p.MaxChanges != nil {
		opt.MaxChanges = *p.MaxChanges
	}
	// A request never runs long: the search stops where it is and says so.
	ctx2, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	budget := argumentation.DefaultBudget()
	budget.ExtensionSteps = 20_000
	r := argumentation.WhatIf(ctx2, snap, target, sem, profile, budget, opt)

	prompts := map[string]string{}
	if cqs, err := s.Store.Q.ListDebateCriticalQuestions(ctx, d.ID); err == nil {
		lang := i18n.FromContext(ctx)
		for _, q := range cqs {
			prompts[q.ID.String()] = cqPrompt(lang, q)
		}
	}
	parse := func(id string) *uuid.UUID {
		u, err := uuid.Parse(id)
		if err != nil {
			return nil
		}
		return &u
	}
	out := apigen.WhatIf{StatementId: p.Statement, CurrentStatus: r.CurrentStatus, MaxChanges: r.MaxChanges,
		Candidates: r.Candidates, Checked: r.Checked, Complete: r.Complete, Sets: []apigen.WhatIfSet{}}
	for _, set := range r.Sets {
		ws := apigen.WhatIfSet{NewStatus: set.NewStatus, AlsoChanges: []uuid.UUID{}, Changes: []apigen.WhatIfChange{}}
		for _, id := range set.AlsoChanges {
			if u := parse(id); u != nil {
				ws.AlsoChanges = append(ws.AlsoChanges, *u)
			}
		}
		for _, c := range set.Changes {
			wc := apigen.WhatIfChange{Type: apigen.WhatIfChangeType(c.Type), SubjectStatementId: parse(c.Subject), ObjectStatementId: parse(c.Object)}
			if c.TargetID != "" {
				t := c.TargetID
				wc.TargetId = &t
			}
			if pr, ok := prompts[c.TargetID]; ok && c.Type == argumentation.ConcedeQuestion {
				wc.Prompt = &pr
			}
			if len(c.Values) > 0 {
				vs := []uuid.UUID{}
				for _, v := range c.Values {
					if u := parse(v); u != nil {
						vs = append(vs, *u)
					}
				}
				wc.Values = &vs
			}
			ws.Changes = append(ws.Changes, wc)
		}
		out.Sets = append(out.Sets, ws)
	}
	return apigen.GetWhatIf200JSONResponse(out), nil
}

// GetStanding: each claim's grounded status and the main claims, for live feedback.
func (s *Server) GetStanding(ctx context.Context, req apigen.GetStandingRequestObject) (apigen.GetStandingResponseObject, error) {
	d, err := s.readableDebate(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	snap, err := store.LoadSnapshot(ctx, s.Store.Q, d.ID)
	if err != nil {
		return nil, err
	}
	out := apigen.Standing{Statuses: argumentation.GroundedStatuses(snap), MainClaims: []uuid.UUID{}}
	for _, id := range argumentation.MainClaims(snap) {
		if u, err := uuid.Parse(id); err == nil {
			out.MainClaims = append(out.MainClaims, u)
		}
	}
	if answers := len(argumentation.AnswerIDs(snap)) > 0; answers {
		out.Answers = &answers
	}
	return apigen.GetStanding200JSONResponse(out), nil
}

// --- Information-value feed (§12.5) ---------------------------------------------------

// feedWindow is how far back the discovery feed looks.
const feedWindow = 30 * 24 * time.Hour

var discoveryRank = map[apigen.DiscoveryKind]int{
	apigen.DiscoveryKindINDEPENDENTSOURCE: 0, apigen.DiscoveryKindQUESTIONANSWERED: 1, apigen.DiscoveryKindCENTRALOBJECTION: 2, apigen.DiscoveryKindCLARIFICATION: 3,
}

func (s *Server) GetDiscoveryFeed(ctx context.Context, req apigen.GetDiscoveryFeedRequestObject) (apigen.GetDiscoveryFeedResponseObject, error) {
	limit := 40
	if req.Params.Limit != nil {
		limit = *req.Params.Limit
	}
	want := func(k apigen.DiscoveryKind) bool { return req.Params.Kind == nil || *req.Params.Kind == k }
	viewer := viewerID(ctx)
	since := pgtype.Timestamptz{Time: time.Now().Add(-feedWindow), Valid: true}
	n, in := int32(limit), pg.TextPtr(req.Params.Language)
	lang := i18n.FromContext(ctx)
	str := func(x string) *string {
		if x == "" {
			return nil
		}
		return &x
	}
	items := []apigen.DiscoveryItem{}

	if want(apigen.DiscoveryKindINDEPENDENTSOURCE) {
		rows, err := s.Store.Q.FeedSources(ctx, db.FeedSourcesParams{Viewer: viewer, Since: since, MaxResults: n, Language: in})
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			reason := "NEW_LINE_OF_EVIDENCE"
			if r.FirstSource {
				reason = "FIRST_SOURCE"
			}
			it := apigen.DiscoveryItem{Id: "src:" + r.StatementID.String() + ":" + r.CreatedAt.Time.Format(time.RFC3339Nano),
				Kind: apigen.DiscoveryKindINDEPENDENTSOURCE, Debate: apigen.DebateRef{Id: r.DebateID, Title: r.DebateTitle},
				StatementId: r.StatementID, Text: r.Text, Detail: str(r.SourceTitle), Role: str(r.Role), At: r.CreatedAt.Time,
				ActorHandle: str(r.ActorHandle), Reasons: []string{reason}}
			if r.HierarchyLevel.Valid {
				l := int(r.HierarchyLevel.Int16)
				it.Level = &l
			}
			items = append(items, it)
		}
	}
	if want(apigen.DiscoveryKindQUESTIONANSWERED) {
		rows, err := s.Store.Q.FeedAnswers(ctx, db.FeedAnswersParams{Viewer: viewer, Since: since, MaxResults: n, Language: in})
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			reasons := []string{}
			if r.MainClaim {
				reasons = append(reasons, "MAIN_CLAIM")
			}
			detail := ""
			if r.AnswerText.Valid && r.AnswerStatementID.Valid {
				detail = s.maskStatement(ctx, r.AnswerStatementID.UUID, r.AnswerText.String)
			}
			items = append(items, apigen.DiscoveryItem{Id: "cq:" + r.ID.String(), Kind: apigen.DiscoveryKindQUESTIONANSWERED,
				Debate: apigen.DebateRef{Id: r.DebateID, Title: r.DebateTitle}, StatementId: r.ConclusionID, Text: r.Text,
				Question: str(domain.CQPrompt(r.CatalogID.String, lang, r.Prompt)), Detail: str(detail), At: r.UpdatedAt.Time, ActorHandle: str(r.ActorHandle), Reasons: reasons})
		}
	}
	if want(apigen.DiscoveryKindCENTRALOBJECTION) {
		rows, err := s.Store.Q.FeedObjections(ctx, db.FeedObjectionsParams{Viewer: viewer, Since: since, MaxResults: n, Language: in})
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			reasons := []string{}
			if r.OnLink {
				reasons = append(reasons, "ON_A_LINK")
			}
			if r.PremiseOf > 0 {
				reasons = append(reasons, "PREMISE_OF_OTHERS")
			}
			items = append(items, apigen.DiscoveryItem{Id: "obj:" + r.ID.String(), Kind: apigen.DiscoveryKindCENTRALOBJECTION,
				Debate: apigen.DebateRef{Id: r.DebateID, Title: r.DebateTitle}, StatementId: r.TargetID, Text: r.Text,
				Detail: str(r.SourceText), Role: str(r.Kind), At: r.At.Time, ActorHandle: str(r.ActorHandle), Reasons: reasons})
		}
	}
	if want(apigen.DiscoveryKindCLARIFICATION) {
		rows, err := s.Store.Q.FeedClarifications(ctx, db.FeedClarificationsParams{Viewer: viewer, Since: since, MaxResults: n, Language: in})
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			reason := "DEFINITION"
			if r.Revised {
				reason = "REVISED"
			}
			items = append(items, apigen.DiscoveryItem{Id: "st:" + r.ID.String(), Kind: apigen.DiscoveryKindCLARIFICATION,
				Debate: apigen.DebateRef{Id: r.DebateID, Title: r.DebateTitle}, StatementId: r.ID, Text: r.Text,
				Detail: str(r.Reason), At: r.CreatedAt.Time, ActorHandle: str(r.ActorHandle), Reasons: []string{reason}})
		}
	}

	sort.SliceStable(items, func(i, j int) bool { return items[i].At.After(items[j].At) })
	if req.Params.Order == nil || *req.Params.Order == apigen.GetDiscoveryFeedParamsOrderValue {
		// Kinds take turns (sources, answers, objections, clarifications), newest first
		// within each, so that no single kind of activity crowds out the others and no
		// combined score decides the order.
		buckets := make([][]apigen.DiscoveryItem, len(discoveryRank))
		for _, it := range items {
			r := discoveryRank[it.Kind]
			buckets[r] = append(buckets[r], it)
		}
		items = items[:0:0]
		for more := true; more; {
			more = false
			for r := range buckets {
				if len(buckets[r]) > 0 {
					items = append(items, buckets[r][0])
					buckets[r] = buckets[r][1:]
					more = true
				}
			}
		}
	}
	if len(items) > limit {
		items = items[:limit]
	}
	return apigen.GetDiscoveryFeed200JSONResponse(items), nil
}

// --- Profiles and per-domain reputation (§4.1, §10.4) ---------------------------------

func (s *Server) GetUserProfile(ctx context.Context, req apigen.GetUserProfileRequestObject) (apigen.GetUserProfileResponseObject, error) {
	u, err := s.Store.Q.GetUserByHandle(ctx, strings.ToLower(req.Handle))
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && u.DeletedAt.Valid) {
		return nil, errNotFound("participant")
	}
	if err != nil {
		return nil, err
	}
	viewer := viewerID(ctx)
	counts, err := s.Store.Q.ProfileCounts(ctx, db.ProfileCountsParams{Author: u.ID, Viewer: viewer})
	if err != nil {
		return nil, err
	}
	rep, err := s.Store.Q.ProfileReputation(ctx, db.ProfileReputationParams{Viewer: viewer, Author: uuid.NullUUID{UUID: u.ID, Valid: true}})
	if err != nil {
		return nil, err
	}
	recent, err := s.Store.Q.ProfileContributions(ctx, db.ProfileContributionsParams{Author: u.ID, Viewer: viewer, MaxResults: 10})
	if err != nil {
		return nil, err
	}
	out := apigen.UserProfile{Handle: u.Handle, JoinedAt: u.CreatedAt.Time, Contributions: int(counts.Contributions),
		Debates: int(counts.Debates), Reputation: []apigen.ReputationMeasure{}, Recent: []apigen.ProfileActivity{}}
	for _, r := range rep {
		out.Reputation = append(out.Reputation, apigen.ReputationMeasure{Task: apigen.ReputationMeasureTask(r.Task),
			Domain: apigen.ReputationMeasureDomain(r.Domain), Proposed: int(r.Proposed), Accepted: int(r.Accepted),
			Rejected: int(r.Rejected), Pending: int(r.Pending)})
	}
	for _, c := range recent {
		out.Recent = append(out.Recent, apigen.ProfileActivity{Id: c.ID, Text: c.Text, CreatedAt: c.CreatedAt.Time,
			Debate: apigen.DebateRef{Id: c.DebateID, Title: c.DebateTitle}})
	}
	return apigen.GetUserProfile200JSONResponse(out), nil
}

// --- Anomaly signals (§10.5) ----------------------------------------------------------

func (s *Server) platformModerator(ctx context.Context) (db.AppUser, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return u, err
	}
	if !isModerator(u) {
		return u, errForbidden("moderators_only", "anomaly signals are for platform moderators")
	}
	return u, nil
}

func (s *Server) ListIntegritySignals(ctx context.Context, req apigen.ListIntegritySignalsRequestObject) (apigen.ListIntegritySignalsResponseObject, error) {
	if _, err := s.platformModerator(ctx); err != nil {
		return nil, err
	}
	days := 14
	if req.Params.Days != nil {
		days = *req.Params.Days
	}
	since := pgtype.Timestamptz{Time: time.Now().AddDate(0, 0, -days), Valid: true}
	q := s.Store.Q
	out := []apigen.IntegritySignal{}
	sig := func(key string, kind apigen.IntegritySignalKind, accounts []string, n int32, first, last pgtype.Timestamptz, items []apigen.IntegritySignalItem) {
		if accounts == nil {
			accounts = []string{}
		}
		out = append(out, apigen.IntegritySignal{Key: key, Kind: kind, Accounts: accounts, Count: int(n), FirstAt: first.Time, LastAt: last.Time, Items: items})
	}
	ptr := func(x string) *string { return &x }
	dptr := func(id uuid.UUID) *uuid.UUID { return &id }

	rt, err := q.SignalRepeatedText(ctx, since)
	if err != nil {
		return nil, err
	}
	for _, r := range rt {
		items := []apigen.IntegritySignalItem{}
		for i, id := range r.Ids {
			it := apigen.IntegritySignalItem{Type: r.Types[i], Id: id, DebateId: dptr(r.DebateIds[i])}
			if i == 0 {
				it.Text = ptr(r.Sample)
			}
			items = append(items, it)
		}
		sig(r.Key, apigen.REPEATEDTEXT, r.Accounts, r.NItems, r.FirstAt, r.LastAt, items)
	}
	ia, err := q.SignalIdenticalAttacks(ctx, since)
	if err != nil {
		return nil, err
	}
	for _, r := range ia {
		items := []apigen.IntegritySignalItem{{Type: "statement", Id: r.TargetID, Text: ptr(r.TargetText), DebateId: dptr(r.DebateID)}}
		for _, id := range r.Ids {
			items = append(items, apigen.IntegritySignalItem{Type: "conflict", Id: id, DebateId: dptr(r.DebateID)})
		}
		sig(r.Key, apigen.IDENTICALATTACKS, r.Accounts, r.NItems, r.FirstAt, r.LastAt, items)
	}
	ac, err := q.SignalAccountsCreatedTogether(ctx, since)
	if err != nil {
		return nil, err
	}
	for _, r := range ac {
		items := []apigen.IntegritySignalItem{}
		for _, id := range r.Ids {
			items = append(items, apigen.IntegritySignalItem{Type: "user", Id: id, DebateId: dptr(r.DebateID)})
		}
		sig(r.Key, apigen.ACCOUNTSCREATEDTOGETHER, r.Accounts, r.NItems, r.FirstAt, r.LastAt, items)
	}
	os, err := q.SignalOneSourceManyCitations(ctx, since)
	if err != nil {
		return nil, err
	}
	for _, r := range os {
		items := []apigen.IntegritySignalItem{{Type: "statement", Id: r.StatementID, Text: ptr(r.StatementText)}}
		for _, id := range r.Ids {
			items = append(items, apigen.IntegritySignalItem{Type: "source", Id: id, Text: ptr(r.Doc)})
		}
		sig(r.Key, apigen.ONESOURCEMANYCITATIONS, r.Accounts, r.NItems, r.FirstAt, r.LastAt, items)
	}
	rv, err := q.SignalReciprocalValidation(ctx, since)
	if err != nil {
		return nil, err
	}
	for _, r := range rv {
		items := []apigen.IntegritySignalItem{}
		for _, id := range r.Ids {
			items = append(items, apigen.IntegritySignalItem{Type: "proposal", Id: id})
		}
		sig(r.Key, apigen.RECIPROCALVALIDATION, r.Accounts, r.NItems, r.FirstAt, r.LastAt, items)
	}
	// Most accounts involved first, then most recent.
	sort.SliceStable(out, func(i, j int) bool {
		if len(out[i].Accounts) != len(out[j].Accounts) {
			return len(out[i].Accounts) > len(out[j].Accounts)
		}
		return out[i].LastAt.After(out[j].LastAt)
	})
	return apigen.ListIntegritySignals200JSONResponse(out), nil
}

func (s *Server) DismissIntegritySignal(ctx context.Context, req apigen.DismissIntegritySignalRequestObject) (apigen.DismissIntegritySignalResponseObject, error) {
	u, err := s.platformModerator(ctx)
	if err != nil {
		return nil, err
	}
	kind, _, ok := strings.Cut(req.Key, ":")
	if !ok || kind == "" {
		return nil, errBadRequest("bad_key", "unknown signal")
	}
	reason := strings.TrimSpace(req.Body.Reason)
	if len(reason) < 3 {
		return nil, errBadRequest("reason_required", "say why this pattern is benign")
	}
	if err := s.Store.Q.DismissSignal(ctx, db.DismissSignalParams{Key: req.Key, Kind: kind, DismissedBy: u.ID, Reason: reason}); err != nil {
		return nil, err
	}
	return apigen.DismissIntegritySignal204Response{}, nil
}
