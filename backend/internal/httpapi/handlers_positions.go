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
)

// The position of somebody in a debate: what they accept there, read as a whole. Like their
// acceptances, it is theirs alone. Only what still says what they accepted counts.

func holds(c api.AcceptedClaim) bool { return c.Former == nil && !c.Withdrawn }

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
	out := api.Position{StartingPoints: []api.ClaimRef{}, Oppositions: []api.Opposition{}, Groups: []api.CoherentGroup{}, FormerSets: []api.ClaimSet{}}

	// ---- What they accept there.
	var claims []string
	root := map[string]uuid.UUID{}
	refs := map[string]api.ClaimRef{}
	add := func(c api.AcceptedClaim) {
		id := c.Id.String()
		if _, known := refs[id]; !known && holds(c) {
			claims = append(claims, id)
			root[id], refs[id] = c.CanonicalId, api.ClaimRef{Id: c.Id, Text: c.Text}
		}
	}
	var steps []argumentation.Step
	conclusion := map[string]string{}
	for _, a := range accepted {
		if a.Debate.Id != d.ID {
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
				steps = append(steps, step)
				conclusion[step.ID] = step.Conclusion
			}
		}
		for _, c := range a.Claims {
			add(c)
		}
	}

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
		if !kept(k.Status) {
			continue
		}
		from := k.SourceStatementID
		if from == "" { // an argument objects through what it concludes
			from = concludes[k.SourceInferenceID]
		}
		pending := k.Status == string(db.ReviewStatusPROPOSED)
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
		g.Named = &api.GroupName{Id: x.Id, Name: x.Name, Added: []api.ClaimRef{}, Missing: []api.ClaimRef{}}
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
	hidden := s.hiddenSet(ctx, "statement", ids)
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
			out = append(out, api.ClaimSet{Id: r.ID, DebateId: r.DebateID, Name: r.Name, Claims: []api.ClaimRef{}})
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
