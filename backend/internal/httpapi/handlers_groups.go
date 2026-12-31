package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/base32"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	api "elenchi/internal/apigen"
	"elenchi/internal/db"
	"elenchi/internal/pg"
)

// Groups (open question 8): classrooms, teams, associations. A group runs its debates —
// public or private — and moderates them itself: its owners and moderators handle the
// reports about content in those debates. Platform moderators keep the last word.

func newInviteCode() string {
	b := make([]byte, 10)
	_, _ = rand.Read(b)
	return strings.ToLower(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b)) // 16 chars
}

func (s *Server) membership(ctx context.Context, group, user uuid.UUID) (string, error) {
	role, err := s.Store.Q.GetGroupMembership(ctx, db.GetGroupMembershipParams{GroupID: group, UserID: user})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return string(role), err
}

// memberOf loads the group for a member; non-members get 404 (a group is not public).
func (s *Server) memberOf(ctx context.Context, groupID uuid.UUID) (db.AppUser, db.DebateGroup, string, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return u, db.DebateGroup{}, "", err
	}
	role, err := s.membership(ctx, groupID, u.ID)
	if err != nil {
		return u, db.DebateGroup{}, "", err
	}
	if role == "" && !isAdmin(u) {
		return u, db.DebateGroup{}, "", errNotFound("group")
	}
	g, err := s.Store.Q.GetGroup(ctx, groupID)
	if errors.Is(err, pgx.ErrNoRows) {
		return u, g, "", errNotFound("group")
	}
	return u, g, role, err
}

func (s *Server) groupView(ctx context.Context, g db.DebateGroup, role string, members, debates int) api.Group {
	out := api.Group{Id: g.ID, Name: g.Name, Description: g.Description, CreatedAt: ts(g.CreatedAt),
		MemberCount: members, DebateCount: debates}
	if role != "" {
		r := api.GroupMyRole(role)
		out.MyRole = &r
	}
	if role == "OWNER" || role == "MODERATOR" {
		out.InviteCode = &g.InviteCode
	}
	return out
}

func (s *Server) groupCounts(ctx context.Context, g db.DebateGroup) (int, int) {
	members, _ := s.Store.Q.ListGroupMembers(ctx, g.ID)
	debates, _ := s.Store.Q.ListGroupDebates(ctx, pg.UUID(g.ID))
	return len(members), len(debates)
}

func (s *Server) ListMyGroups(ctx context.Context, _ api.ListMyGroupsRequestObject) (api.ListMyGroupsResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := s.Store.Q.ListUserGroups(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	out := make([]api.Group, 0, len(rows))
	for _, r := range rows {
		g := db.DebateGroup{ID: r.ID, Name: r.Name, Description: r.Description, InviteCode: r.InviteCode, CreatedBy: r.CreatedBy, CreatedAt: r.CreatedAt}
		out = append(out, s.groupView(ctx, g, string(r.Role), int(r.MemberCount), int(r.DebateCount)))
	}
	return api.ListMyGroups200JSONResponse(out), nil
}

func (s *Server) CreateGroup(ctx context.Context, req api.CreateGroupRequestObject) (api.CreateGroupResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	name := strings.TrimSpace(req.Body.Name)
	if len([]rune(name)) < 2 {
		return nil, errBadRequest("invalid_name", "a group needs a name")
	}
	desc := ""
	if req.Body.Description != nil {
		desc = strings.TrimSpace(*req.Body.Description)
	}
	var g db.DebateGroup
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		var err error
		g, err = q.CreateGroup(ctx, db.CreateGroupParams{ID: uuid.New(), Name: name, Description: desc, InviteCode: newInviteCode(), CreatedBy: u.ID})
		if err != nil {
			return err
		}
		return q.AddGroupMember(ctx, db.AddGroupMemberParams{GroupID: g.ID, UserID: u.ID, Role: db.GroupRoleOWNER})
	})
	if err != nil {
		return nil, err
	}
	return api.CreateGroup201JSONResponse(s.groupView(ctx, g, "OWNER", 1, 0)), nil
}

func (s *Server) JoinGroup(ctx context.Context, req api.JoinGroupRequestObject) (api.JoinGroupResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	g, err := s.Store.Q.GetGroupByInvite(ctx, strings.ToLower(strings.TrimSpace(req.Body.Code)))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errNotFound("invite")
	}
	if err != nil {
		return nil, err
	}
	if err := s.Store.Q.AddGroupMember(ctx, db.AddGroupMemberParams{GroupID: g.ID, UserID: u.ID, Role: db.GroupRoleMEMBER}); err != nil {
		return nil, err
	}
	role, err := s.membership(ctx, g.ID, u.ID)
	if err != nil {
		return nil, err
	}
	m, d := s.groupCounts(ctx, g)
	return api.JoinGroup200JSONResponse(s.groupView(ctx, g, role, m, d)), nil
}

func (s *Server) GetGroup(ctx context.Context, req api.GetGroupRequestObject) (api.GetGroupResponseObject, error) {
	_, g, role, err := s.memberOf(ctx, req.GroupId)
	if err != nil {
		return nil, err
	}
	members, err := s.Store.Q.ListGroupMembers(ctx, g.ID)
	if err != nil {
		return nil, err
	}
	debates, err := s.Store.Q.ListGroupDebates(ctx, pg.UUID(g.ID))
	if err != nil {
		return nil, err
	}
	out := api.GroupDetail{Group: s.groupView(ctx, g, role, len(members), len(debates)),
		Members: make([]api.GroupMember, 0, len(members)), Debates: s.debateViews(ctx, debates)}
	for _, m := range members {
		out.Members = append(out.Members, api.GroupMember{UserId: m.ID, Handle: m.Handle, Role: api.GroupMemberRole(m.Role), JoinedAt: ts(m.JoinedAt)})
	}
	return api.GetGroup200JSONResponse(out), nil
}

func (s *Server) RotateGroupInvite(ctx context.Context, req api.RotateGroupInviteRequestObject) (api.RotateGroupInviteResponseObject, error) {
	_, g, role, err := s.memberOf(ctx, req.GroupId)
	if err != nil {
		return nil, err
	}
	if role != "OWNER" && role != "MODERATOR" {
		return nil, errForbidden("group_moderators_only", "only the group's owners and moderators manage invitations")
	}
	g, err = s.Store.Q.RotateGroupInvite(ctx, db.RotateGroupInviteParams{ID: g.ID, InviteCode: newInviteCode()})
	if err != nil {
		return nil, err
	}
	m, d := s.groupCounts(ctx, g)
	return api.RotateGroupInvite200JSONResponse(s.groupView(ctx, g, role, m, d)), nil
}

func (s *Server) SetGroupMemberRole(ctx context.Context, req api.SetGroupMemberRoleRequestObject) (api.SetGroupMemberRoleResponseObject, error) {
	_, g, role, err := s.memberOf(ctx, req.GroupId)
	if err != nil {
		return nil, err
	}
	if role != "OWNER" {
		return nil, errForbidden("group_owners_only", "only the group's owners change roles")
	}
	target, err := s.membership(ctx, g.ID, req.UserId)
	if err != nil {
		return nil, err
	}
	if target == "" {
		return nil, errNotFound("member")
	}
	newRole := db.GroupRole(req.Body.Role)
	if target == "OWNER" && newRole != db.GroupRoleOWNER {
		if n, err := s.Store.Q.CountGroupOwners(ctx, g.ID); err != nil {
			return nil, err
		} else if n <= 1 {
			return nil, errConflict("last_owner", "a group keeps at least one owner: make someone else owner first")
		}
	}
	if _, err := s.Store.Q.SetGroupMemberRole(ctx, db.SetGroupMemberRoleParams{GroupID: g.ID, UserID: req.UserId, Role: newRole}); err != nil {
		return nil, err
	}
	return api.SetGroupMemberRole204Response{}, nil
}

func (s *Server) RemoveGroupMember(ctx context.Context, req api.RemoveGroupMemberRequestObject) (api.RemoveGroupMemberResponseObject, error) {
	u, g, role, err := s.memberOf(ctx, req.GroupId)
	if err != nil {
		return nil, err
	}
	target, err := s.membership(ctx, g.ID, req.UserId)
	if err != nil {
		return nil, err
	}
	if target == "" {
		return nil, errNotFound("member")
	}
	self := req.UserId == u.ID
	switch {
	case self:
	case role == "OWNER":
	case role == "MODERATOR" && target == "MEMBER":
	default:
		return nil, errForbidden("group_moderators_only", "you cannot remove this member")
	}
	if target == "OWNER" {
		if n, err := s.Store.Q.CountGroupOwners(ctx, g.ID); err != nil {
			return nil, err
		} else if n <= 1 {
			return nil, errConflict("last_owner", "a group keeps at least one owner: make someone else owner first")
		}
	}
	if _, err := s.Store.Q.RemoveGroupMember(ctx, db.RemoveGroupMemberParams{GroupID: g.ID, UserID: req.UserId}); err != nil {
		return nil, err
	}
	return api.RemoveGroupMember204Response{}, nil
}

// debateView adds the group the debate belongs to, the viewer's role in it and what they may do.
func (s *Server) debateView(ctx context.Context, d db.Debate) api.Debate {
	return s.debateViews(ctx, []db.Debate{d})[0]
}

func (s *Server) debateViews(ctx context.Context, ds []db.Debate) []api.Debate {
	names := map[uuid.UUID]string{}
	roles := map[uuid.UUID]string{}
	viewer, signedIn := currentUser(ctx)
	out := make([]api.Debate, 0, len(ds))
	for _, d := range ds {
		v := toDebate(d)
		v.CanSetAside = signedIn && (isAdmin(viewer) || isModerator(viewer) && d.Visibility == "PUBLIC")
		v.CanSet = signedIn && (d.CreatedBy == viewer.ID || isReviewer(viewer))
		if d.GroupID.Valid {
			gid := d.GroupID.UUID
			if _, ok := names[gid]; !ok {
				if g, err := s.Store.Q.GetGroup(ctx, gid); err == nil {
					names[gid] = g.Name
				}
				if signedIn {
					roles[gid], _ = s.membership(ctx, gid, viewer.ID)
				}
			}
			v.GroupId = &gid
			if n := names[gid]; n != "" {
				v.GroupName = &n
			}
			if r := roles[gid]; r != "" {
				v.MyGroupRole = &r
				runs := debateAccess{groupRole: r}.groupModerator()
				v.CanSet, v.CanSetAside = v.CanSet || runs, v.CanSetAside || runs
			}
		}
		if d.ParentID.Valid {
			if p, err := s.readableDebate(ctx, d.ParentID.UUID); err == nil {
				v.Parent = &api.DebateRef{Id: p.ID, Title: p.Title}
			}
		}
		v.CanSet = v.CanSet && !d.ArchivedAt.Valid
		v.Settings = debateSettings(d)
		may := func(who api.WhoMay) bool { return v.CanSet || signedIn && who == api.ANYONE && !d.ArchivedAt.Valid }
		v.CanConclude, v.CanReopen, v.CanChooseThemes, v.CanReword = may(v.Settings.Conclude), may(v.Settings.Reopen), may(v.Settings.Themes), may(v.Settings.Reword)
		out = append(out, v)
	}
	return out
}
