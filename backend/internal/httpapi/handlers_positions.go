package httpapi

import (
	"context"
	"slices"
	"strings"

	"github.com/google/uuid"

	api "elenchi/internal/apigen"
	"elenchi/internal/argumentation"
	"elenchi/internal/db"
	"elenchi/internal/store"
	"elenchi/internal/words"
)

// The position of somebody in a debate: what they accept there, read as a whole. Like their
// acceptances, it is theirs alone, except for the groups they choose to show. Only what still says what they accepted counts.

func holds(c api.AcceptedClaim) bool { return c.Former == nil && !c.Withdrawn }

// held is what somebody accepts in a debate, by the ids of the claims as they are worded now.
type held struct {
	claims     []string
	refs       map[string]api.ClaimRef
	steps      []argumentation.Step
	conclusion map[string]string // of each of these arguments
}

func heldIn(accepted []api.AcceptedInDebate, debate uuid.UUID) held {
	in := held{refs: map[string]api.ClaimRef{}, conclusion: map[string]string{}}
	add := func(c api.AcceptedClaim) {
		id := c.Id.String()
		if _, known := in.refs[id]; !known && holds(c) {
			in.claims = append(in.claims, id)
			in.refs[id] = api.ClaimRef{Id: c.Id, Text: c.Text}
		}
	}
	for _, a := range accepted {
		if a.Debate.Id != debate {
			continue
		}
		for _, arg := range a.Arguments {
			add(arg.Conclusion)
			step := argumentation.Step{ID: arg.Id.String(), Conclusion: arg.Conclusion.Id.String()}
			whole := holds(arg.Conclusion) && kept(string(arg.ReviewStatus))
			for _, p := range arg.Premises {
				add(p)
				step.Premises = append(step.Premises, p.Id.String())
				whole = whole && holds(p)
			}
			if whole {
				in.steps = append(in.steps, step)
				in.conclusion[step.ID] = step.Conclusion
			}
		}
		for _, c := range a.Claims {
			add(c)
		}
	}
	return in
}

func (s *Server) GetPosition(ctx context.Context, req api.GetPositionRequestObject) (api.GetPositionResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	d, err := s.readableDebate(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	accepted, err := s.acceptedBy(ctx, u)
	if err != nil {
		return nil, err
	}
	shown, err := s.shownSets(ctx, d.ID)
	if err != nil {
		return nil, err
	}
	others := 0
	for _, x := range shown {
		if x.author != u.ID {
			others++
		}
	}
	out := api.Position{Others: others, StartingPoints: []api.ClaimRef{}, Oppositions: []api.Opposition{}, Groups: []api.CoherentGroup{}, FormerSets: []api.ClaimSet{}}

	in := heldIn(accepted, d.ID)
	claims, refs, steps, conclusion := in.claims, in.refs, in.steps, in.conclusion

	// ---- The objections of the debate between two of these, whichever words a claim has there.
	snap, err := store.LoadSnapshot(ctx, s.Store.Q, d.ID)
	if err != nil {
		return nil, err
	}
	reconciled, err := s.Store.Q.ListReconciled(ctx, db.ListReconciledParams{UserID: u.ID, DebateID: d.ID})
	if err != nil {
		return nil, err
	}
	find := argumentation.Finder(snap)
	same := map[string][]string{} // the accepted claims that say it
	for _, c := range claims {
		same[find(c)] = append(same[find(c)], c)
	}
	concludes := map[string]string{}
	for _, i := range snap.Inferences {
		concludes[i.ID] = i.ConclusionID
	}
	var clashes []argumentation.Clash // one for each of the oppositions
	oppose := func(c argumentation.Clash, conflict string, pending bool) {
		id := uuid.MustParse(conflict)
		held := slices.Contains(reconciled, id)
		for i, x := range clashes {
			if x == c || c.Step == "" && x == (argumentation.Clash{Claim: c.Against, Against: c.Claim}) {
				o := &out.Oppositions[i]
				o.ConflictIds = append(o.ConflictIds, id)
				o.Pending, o.Reconciled = o.Pending && pending, o.Reconciled && held
				return
			}
		}
		o := api.Opposition{ConflictIds: []uuid.UUID{id}, Claim: refs[c.Claim], Pending: pending, Reconciled: held}
		if c.Step == "" {
			o.Against = refs[c.Against]
		} else {
			arg := uuid.MustParse(c.Step)
			o.ArgumentId, o.Against = &arg, refs[conclusion[c.Step]]
		}
		clashes, out.Oppositions = append(clashes, c), append(out.Oppositions, o)
	}
	for _, k := range snap.Conflicts {
		if !kept(k.Status) || k.Answered || k.Limits() { // what limits a claim can be held with it
			continue
		}
		from := k.SourceStatementID
		if from == "" { // an argument objects through what it concludes
			from = concludes[k.SourceInferenceID]
		}
		pending := k.Status == string(db.ReviewStatusPROPOSED)
		if pending && userSettings(u).ReviewedOppositions {
			continue
		}
		for _, c := range same[find(from)] {
			if k.TargetInferenceID != "" {
				if conclusion[k.TargetInferenceID] != "" {
					oppose(argumentation.Clash{Claim: c, Step: k.TargetInferenceID}, k.ID, pending)
				}
				continue
			}
			for _, against := range same[find(k.TargetStatementID)] {
				if against != c {
					oppose(argumentation.Clash{Claim: c, Against: against}, k.ID, pending)
				}
			}
		}
	}
	var open []argumentation.Clash
	for i, c := range clashes {
		if !out.Oppositions[i].Reconciled {
			open = append(open, c)
		}
	}

	// ---- What goes together, under the names they gave.
	starts := argumentation.StartingPoints(claims, steps)
	for _, c := range starts {
		out.StartingPoints = append(out.StartingPoints, refs[c])
	}
	groups, complete := argumentation.CoherentGroups(starts, steps, open)
	out.Complete = complete
	for _, g := range groups {
		group := api.CoherentGroup{Claims: []uuid.UUID{}}
		for _, c := range g {
			group.Claims = append(group.Claims, refs[c].Id)
		}
		out.Groups = append(out.Groups, group)
	}
	sets, err := s.claimSets(ctx, u)
	if err != nil {
		return nil, err
	}
	sets = slices.DeleteFunc(sets, func(x api.ClaimSet) bool { return x.DebateId != d.ID })
	nameGroups(&out, sets, refs)
	return api.GetPosition200JSONResponse(out), nil
}

// nameGroups gives each named set to the group that has the most in common with it, the closest
// pairs first: a name follows its group when something is accepted or not any more.
func nameGroups(p *api.Position, sets []api.ClaimSet, refs map[string]api.ClaimRef) {
	taken := map[uuid.UUID]bool{}
	for {
		best, group, set := 0.0, -1, -1
		for i, g := range p.Groups {
			for j, x := range sets {
				if g.Named != nil || taken[x.Id] {
					continue
				}
				common := 0
				for _, c := range x.Claims {
					if slices.Contains(g.Claims, c.Id) {
						common++
					}
				}
				if share := float64(common) / float64(len(g.Claims)+len(x.Claims)-common); share > best {
					best, group, set = share, i, j
				}
			}
		}
		if group < 0 {
			break
		}
		g, x := &p.Groups[group], sets[set]
		taken[x.Id] = true
		g.Named = &api.GroupName{Id: x.Id, Name: x.Name, Shown: x.Shown, Added: []api.ClaimRef{}, Missing: []api.ClaimRef{}}
		for _, c := range g.Claims {
			if !slices.ContainsFunc(x.Claims, func(r api.ClaimRef) bool { return r.Id == c }) {
				g.Named.Added = append(g.Named.Added, refs[c.String()])
			}
		}
		for _, c := range x.Claims {
			if !slices.Contains(g.Claims, c.Id) {
				g.Named.Missing = append(g.Named.Missing, c)
			}
		}
	}
	for _, x := range sets {
		if !taken[x.Id] {
			p.FormerSets = append(p.FormerSets, x)
		}
	}
}

// claimSets lists what somebody named, in the debates they can still read.
func (s *Server) claimSets(ctx context.Context, u db.AppUser) ([]api.ClaimSet, error) {
	rows, err := s.Store.Q.ListClaimSets(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	var ids []uuid.UUID
	for _, r := range rows {
		ids = append(ids, r.ClaimID)
	}
	hidden := s.hiddenSet(ctx, s.Store.Q, "statement", ids)
	visible := map[uuid.UUID]bool{}
	out := []api.ClaimSet{}
	for _, r := range rows {
		if _, known := visible[r.DebateID]; !known {
			a, err := s.accessTo(ctx, r.DebateID)
			if err != nil {
				return nil, err
			}
			visible[r.DebateID] = a.visible
		}
		if !visible[r.DebateID] {
			continue
		}
		if n := len(out); n == 0 || out[n-1].Id != r.ID {
			out = append(out, api.ClaimSet{Id: r.ID, DebateId: r.DebateID, Name: r.Name, Shown: r.ShownAt.Valid, Claims: []api.ClaimRef{}})
		}
		if hidden[r.ClaimID] {
			r.Text = hiddenText(ctx)
		}
		x := &out[len(out)-1]
		x.Claims = append(x.Claims, api.ClaimRef{Id: r.ClaimID, Text: r.Text})
	}
	return out, nil
}

func (s *Server) Reconcile(ctx context.Context, req api.ReconcileRequestObject) (api.ReconcileResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	k, err := s.Store.Q.GetConflict(ctx, req.ConflictId)
	if err != nil {
		return nil, err
	}
	if _, err := s.readableDebate(ctx, k.DebateID); err != nil {
		return nil, errNotFound("objection")
	}
	return api.Reconcile204Response{}, s.Store.Q.Reconcile(ctx, db.ReconcileParams{UserID: u.ID, ConflictID: k.ID})
}

func (s *Server) Unreconcile(ctx context.Context, req api.UnreconcileRequestObject) (api.UnreconcileResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	return api.Unreconcile204Response{}, s.Store.Q.Unreconcile(ctx, db.UnreconcileParams{UserID: u.ID, ConflictID: req.ConflictId})
}

// maxClaimSets bounds what one person can store.
const maxClaimSets = 200

func setName(name string) (string, error) {
	if name = strings.TrimSpace(name); name == "" {
		return "", errUnprocessable("name_required", "give a name")
	}
	return name, nil
}

// fill puts claims of its debate in a set, in place of those it had. Must run in a tx.
func fill(ctx context.Context, q *db.Queries, set uuid.UUID, claims []uuid.UUID) error {
	if err := q.ClearClaimSet(ctx, set); err != nil {
		return err
	}
	n, err := q.FillClaimSet(ctx, db.FillClaimSetParams{SetID: set, Claims: claims})
	if err == nil && n == 0 {
		err = errUnprocessable("not_in_debate", "these claims do not belong to the debate")
	}
	return err
}

func (s *Server) NameClaims(ctx context.Context, req api.NameClaimsRequestObject) (api.NameClaimsResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	d, err := s.readableDebate(ctx, req.Body.DebateId)
	if err != nil {
		return nil, err
	}
	name, err := setName(req.Body.Name)
	if err != nil {
		return nil, err
	}
	had, err := s.claimSets(ctx, u)
	if err != nil {
		return nil, err
	}
	if len(had) >= maxClaimSets {
		return nil, errUnprocessable("too_many_sets", "you have named too many groups: remove some first")
	}
	id := uuid.New()
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		if err := q.CreateClaimSet(ctx, db.CreateClaimSetParams{ID: id, UserID: u.ID, DebateID: d.ID, Name: name}); err != nil {
			return err
		}
		if userSettings(u).ShowNamed {
			if err := q.ShowClaimSet(ctx, db.ShowClaimSetParams{ID: id, Shown: true}); err != nil {
				return err
			}
		}
		return fill(ctx, q, id, req.Body.Claims)
	})
	if err != nil {
		return nil, err
	}
	return api.NameClaims201JSONResponse{Id: id}, nil
}

func (s *Server) ChangeClaimSet(ctx context.Context, req api.ChangeClaimSetRequestObject) (api.ChangeClaimSetResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	return api.ChangeClaimSet204Response{}, s.Store.InTx(ctx, func(q *db.Queries) error {
		set, err := q.LockClaimSet(ctx, db.LockClaimSetParams{ID: req.SetId, UserID: u.ID})
		if err != nil {
			return err
		}
		if req.Body.Name != nil {
			name, err := setName(*req.Body.Name)
			if err != nil {
				return err
			}
			if err := q.RenameClaimSet(ctx, db.RenameClaimSetParams{ID: set.ID, Name: name}); err != nil {
				return err
			}
		}
		if req.Body.Shown != nil {
			if err := q.ShowClaimSet(ctx, db.ShowClaimSetParams{ID: set.ID, Shown: *req.Body.Shown}); err != nil {
				return err
			}
		}
		if req.Body.Claims != nil {
			return fill(ctx, q, set.ID, *req.Body.Claims)
		}
		return nil
	})
}

func (s *Server) DeleteClaimSet(ctx context.Context, req api.DeleteClaimSetRequestObject) (api.DeleteClaimSetResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	n, err := s.Store.Q.DeleteClaimSet(ctx, db.DeleteClaimSetParams{ID: req.SetId, UserID: u.ID})
	if err == nil && n == 0 {
		err = errNotFound("group")
	}
	return api.DeleteClaimSet204Response{}, err
}

// ---- What others show ----------------------------------------------------------------------

const maxShownSets = 100

type shownSet struct {
	id           uuid.UUID
	name, handle string
	author       uuid.UUID
	claims       []api.ClaimRef
}

// shownSets lists the groups that people show in a debate, with what each still accepts of theirs:
// showing a group never tells what somebody accepts besides, nor what they do not accept any more.
func (s *Server) shownSets(ctx context.Context, debate uuid.UUID) ([]shownSet, error) {
	rows, err := s.Store.Q.ListShownClaimSets(ctx, db.ListShownClaimSetsParams{DebateID: debate, MaxResults: maxShownSets})
	if err != nil {
		return nil, err
	}
	var ids []uuid.UUID
	for _, r := range rows {
		ids = append(ids, r.ClaimID)
	}
	hidden := s.hiddenSet(ctx, s.Store.Q, "statement", ids)
	var out []shownSet
	for _, r := range rows {
		if !words.Same(r.Text, r.AcceptedText) {
			continue
		}
		if n := len(out); n == 0 || out[n-1].id != r.ID {
			out = append(out, shownSet{id: r.ID, name: r.Name, handle: r.Handle, author: r.UserID})
		}
		if hidden[r.ClaimID] {
			r.Text = hiddenText(ctx)
		}
		x := &out[len(out)-1]
		x.claims = append(x.claims, api.ClaimRef{Id: r.ClaimID, Text: r.Text})
	}
	return out, nil
}

func (s *Server) ListShownSets(ctx context.Context, req api.ListShownSetsRequestObject) (api.ListShownSetsResponseObject, error) {
	d, err := s.readableDebate(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	sets, err := s.shownSets(ctx, d.ID)
	if err != nil {
		return nil, err
	}
	var in held
	u, known := currentUser(ctx)
	if known {
		accepted, err := s.acceptedBy(ctx, u)
		if err != nil {
			return nil, err
		}
		in = heldIn(accepted, d.ID)
	}
	snap, err := store.LoadSnapshot(ctx, s.Store.Q, d.ID)
	if err != nil {
		return nil, err
	}
	find := argumentation.Finder(snap)
	mine := map[string]string{} // what the caller accepts, whichever words it has in the debate
	for _, c := range in.claims {
		if x := find(c); x != "" {
			mine[x] = c
		}
	}
	concludes := map[string]string{}
	for _, i := range snap.Inferences {
		concludes[i.ID] = i.ConclusionID
	}
	against := map[string][]api.ClaimRef{} // what the caller accepts and somebody opposes to a claim
	oppose := func(claim, accepted string) {
		if r, ok := in.refs[accepted]; ok && claim != "" && !slices.Contains(against[claim], r) {
			against[claim] = append(against[claim], r)
		}
	}
	for _, k := range snap.Conflicts {
		if !kept(k.Status) || k.Answered || k.Limits() || known && userSettings(u).ReviewedOppositions && k.Status == string(db.ReviewStatusPROPOSED) {
			continue
		}
		from := k.SourceStatementID
		if from == "" {
			from = concludes[k.SourceInferenceID]
		}
		from = find(from)
		if k.TargetInferenceID != "" { // the reasoning of an argument that the caller accepts
			oppose(from, in.conclusion[k.TargetInferenceID])
			continue
		}
		to := find(k.TargetStatementID)
		oppose(from, mine[to])
		oppose(to, mine[from])
	}

	out := make([]api.ShownSet, 0, len(sets))
	common := map[uuid.UUID]int{}
	for _, x := range sets {
		v := api.ShownSet{Id: x.id, Name: x.name, AuthorHandle: x.handle, Own: known && x.author == u.ID, Claims: []api.ShownClaim{}}
		for _, c := range x.claims {
			at := find(c.Id.String())
			_, accepted := mine[at]
			claim := api.ShownClaim{Id: c.Id, Text: c.Text, Accepted: at != "" && accepted, Against: []api.ClaimRef{}}
			if claim.Accepted {
				common[x.id]++
			} else {
				claim.Against = append(claim.Against, against[at]...)
			}
			v.Claims = append(v.Claims, claim)
		}
		out = append(out, v)
	}
	slices.SortStableFunc(out, func(a, b api.ShownSet) int { return common[b.Id] - common[a.Id] })
	return api.ListShownSets200JSONResponse(out), nil
}
