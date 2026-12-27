package httpapi

import (
	"context"
	"strings"
	"unicode"

	"github.com/google/uuid"

	"elenchi/analysis"
	api "elenchi/internal/apigen"
	"elenchi/internal/db"
	"elenchi/internal/events"
	"elenchi/internal/pg"
)

// A page opens because somebody decides it. Whoever is signed in can, since it only gathers what they can read, and
// only takes a name that the debates use: a name in no debate they can read is refused, whether an idea has it or not.

// nameOf cleans a name and finds the claims that use it.
func (r *discussed) nameOf(text string, debates int) (string, analysis.Name, error) {
	name := strings.Join(strings.Fields(text), " ")
	words := r.a.Name(name)
	if len(words) == 0 || !strings.ContainsFunc(name, unicode.IsLetter) || strings.ContainsFunc(name, unicode.IsControl) {
		return "", nil, errBadRequest("invalid_name", "a word or an expression is required")
	}
	if len(debatesOf(r.using(words))) < debates {
		return "", nil, errUnprocessable("not_discussed", "no page without debates that use this name")
	}
	return name, words, nil
}

// changeIdeas runs a change to the ideas alone, with what its author can see of them.
func (s *Server) changeIdeas(ctx context.Context, do func(q *db.Queries, r *discussed, u db.AppUser) error) error {
	u, err := requireUser(ctx)
	if err != nil {
		return err
	}
	return s.Store.InTx(ctx, func(q *db.Queries) error {
		if err := q.LockIdeas(ctx); err != nil {
			return err
		}
		r, err := s.discussed(ctx, q)
		if err != nil {
			return err
		}
		return do(q, r, u)
	})
}

func ideaEvent(ctx context.Context, q *db.Queries, kind string, id uuid.UUID, u db.AppUser) error {
	return events.Append(ctx, q, service, events.Event{Type: kind, AggregateType: "idea", AggregateID: id, Actor: pg.UUID(u.ID)})
}

func (s *Server) OpenIdea(ctx context.Context, req api.OpenIdeaRequestObject) (api.OpenIdeaResponseObject, error) {
	id := uuid.New()
	err := s.changeIdeas(ctx, func(q *db.Queries, r *discussed, u db.AppUser) error {
		name, words, err := r.nameOf(req.Body.Name, recurs)
		if err != nil {
			return err
		}
		if _, taken := r.named(words); taken {
			return errConflict("already_exists", "an idea has this name")
		}
		if len(r.ideas) >= maxIdeas {
			return errConflict("enough_ideas", "there are enough ideas: close one first")
		}
		if err := q.OpenIdea(ctx, db.OpenIdeaParams{ID: id, CreatedBy: u.ID}); err != nil {
			return err
		}
		if err := q.NameIdea(ctx, db.NameIdeaParams{ID: uuid.New(), IdeaID: id, Name: name, CreatedBy: u.ID}); err != nil {
			return err
		}
		return ideaEvent(ctx, q, events.IdeaOpened, id, u)
	})
	if err != nil {
		return nil, err
	}
	return api.OpenIdea201JSONResponse{Id: id}, nil
}

func (s *Server) CloseIdea(ctx context.Context, req api.CloseIdeaRequestObject) (api.CloseIdeaResponseObject, error) {
	err := s.changeIdeas(ctx, func(q *db.Queries, r *discussed, u db.AppUser) error {
		i := r.idea(req.IdeaId)
		if i == nil {
			return errNotFound("idea")
		}
		if i.CreatedBy != u.ID && !isReviewer(u) {
			return errForbidden("not_author", "only who opened this page or a reviewer can close it")
		}
		if err := q.CloseIdea(ctx, i.ID); err != nil {
			return err
		}
		return ideaEvent(ctx, q, events.IdeaClosed, i.ID, u)
	})
	return api.CloseIdea204Response{}, err
}

func (s *Server) DefineIdea(ctx context.Context, req api.DefineIdeaRequestObject) (api.DefineIdeaResponseObject, error) {
	err := s.changeIdeas(ctx, func(q *db.Queries, r *discussed, u db.AppUser) error {
		i := r.idea(req.IdeaId)
		if i == nil {
			return errNotFound("idea")
		}
		if !i.titled || i.DefinedBy.Valid && i.DefinedBy.UUID != u.ID && !isReviewer(u) {
			return errForbidden("not_author", "only who wrote this definition or a reviewer can change it")
		}
		text, by := strings.Join(strings.Fields(req.Body.Definition), " "), pg.UUID(u.ID)
		if text == "" {
			by = uuid.NullUUID{} // anybody can write one again
		}
		if err := q.DefineIdea(ctx, db.DefineIdeaParams{ID: i.ID, Definition: text, DefinedBy: by}); err != nil {
			return err
		}
		return ideaEvent(ctx, q, events.IdeaDefined, i.ID, u)
	})
	return api.DefineIdea204Response{}, err
}

func (s *Server) NameIdea(ctx context.Context, req api.NameIdeaRequestObject) (api.NameIdeaResponseObject, error) {
	id := uuid.New()
	err := s.changeIdeas(ctx, func(q *db.Queries, r *discussed, u db.AppUser) error {
		i := r.idea(req.IdeaId)
		if i == nil {
			return errNotFound("idea")
		}
		name, words, err := r.nameOf(req.Body.Name, 1)
		if err != nil {
			return err
		}
		if _, taken := r.named(words); taken {
			return errConflict("already_exists", "an idea has this name")
		}
		if len(i.names) >= maxIdeaNames {
			return errConflict("enough_names", "this idea has enough names")
		}
		if err := q.NameIdea(ctx, db.NameIdeaParams{ID: id, IdeaID: i.ID, Name: name, CreatedBy: u.ID}); err != nil {
			return err
		}
		return ideaEvent(ctx, q, events.IdeaNamed, i.ID, u)
	})
	if err != nil {
		return nil, err
	}
	return api.NameIdea201JSONResponse{Id: id}, nil
}

func (s *Server) RemoveIdeaName(ctx context.Context, req api.RemoveIdeaNameRequestObject) (api.RemoveIdeaNameResponseObject, error) {
	err := s.changeIdeas(ctx, func(q *db.Queries, r *discussed, u db.AppUser) error {
		i := r.idea(req.IdeaId)
		if i == nil {
			return errNotFound("idea")
		}
		for _, n := range i.names[1:] {
			if n.ID != req.NameId {
				continue
			}
			if n.CreatedBy != u.ID && !isReviewer(u) {
				return errForbidden("not_author", "only who added this name or a reviewer can take it back")
			}
			if err := q.RemoveIdeaName(ctx, n.ID); err != nil {
				return err
			}
			return ideaEvent(ctx, q, events.IdeaNameRemoved, i.ID, u)
		}
		return errNotFound("name")
	})
	return api.RemoveIdeaName204Response{}, err
}

func (s *Server) DismissExpression(ctx context.Context, req api.DismissExpressionRequestObject) (api.DismissExpressionResponseObject, error) {
	id := uuid.New()
	err := s.changeIdeas(ctx, func(q *db.Queries, r *discussed, u db.AppUser) error {
		name, _, err := r.nameOf(req.Body.Name, recurs)
		if err != nil {
			return err
		}
		if err := q.DismissExpression(ctx, db.DismissExpressionParams{ID: id, Name: name, CreatedBy: u.ID}); err != nil {
			return err
		}
		return ideaEvent(ctx, q, events.ExpressionDismissed, id, u)
	})
	if err != nil {
		return nil, err
	}
	return api.DismissExpression201JSONResponse{Id: id}, nil
}

func (s *Server) ProposeExpressionAgain(ctx context.Context, req api.ProposeExpressionAgainRequestObject) (api.ProposeExpressionAgainResponseObject, error) {
	err := s.changeIdeas(ctx, func(q *db.Queries, _ *discussed, u db.AppUser) error {
		d, err := q.GetDismissedExpression(ctx, req.ExpressionId)
		if err != nil {
			return err
		}
		if d.CreatedBy != u.ID && !isReviewer(u) {
			return errForbidden("not_author", "only who dismissed this expression or a reviewer can bring it back")
		}
		if err := q.ProposeExpressionAgain(ctx, d.ID); err != nil {
			return err
		}
		return ideaEvent(ctx, q, events.ExpressionProposedAgain, d.ID, u)
	})
	return api.ProposeExpressionAgain204Response{}, err
}
