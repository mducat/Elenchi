package httpapi

import (
	"cmp"
	"context"
	"slices"

	api "elenchi/internal/apigen"
	"elenchi/internal/db"
	"elenchi/internal/events"
	"elenchi/internal/pg"
)

// The themes of a debate only serve to find it. They come from one list, the same for everybody: words
// that people make up would need somebody to merge those that mean the same, and to translate them.

func toThemes(codes []string) []api.Theme {
	out := make([]api.Theme, 0, len(codes))
	for _, c := range codes {
		out = append(out, api.Theme(c))
	}
	return out
}

func themeCodes(themes *[]api.Theme) []string {
	out := []string{}
	if themes != nil {
		for _, t := range *themes {
			out = append(out, string(t))
		}
	}
	return out
}

func (s *Server) ListThemes(ctx context.Context, req api.ListThemesRequestObject) (api.ListThemesResponseObject, error) {
	rows, err := s.Store.Q.CountVisibleThemes(ctx, db.CountVisibleThemesParams{Viewer: viewerID(ctx), Language: pg.TextPtr(req.Params.Language)})
	if err != nil {
		return nil, err
	}
	out := api.ListThemes200JSONResponse{}
	for _, r := range rows {
		out = append(out, api.ThemeCount{Theme: api.Theme(r.Theme), Debates: int(r.Debates)})
	}
	slices.SortFunc(out, func(a, b api.ThemeCount) int {
		return cmp.Or(cmp.Compare(b.Debates, a.Debates), cmp.Compare(a.Theme, b.Theme))
	})
	return out, nil
}

func (s *Server) ListLanguages(ctx context.Context, _ api.ListLanguagesRequestObject) (api.ListLanguagesResponseObject, error) {
	rows, err := s.Store.Q.CountVisibleLanguages(ctx, viewerID(ctx))
	if err != nil {
		return nil, err
	}
	out := api.ListLanguages200JSONResponse{}
	for _, r := range rows {
		out = append(out, api.LanguageCount{Language: r.Language, Debates: int(r.Debates)})
	}
	return out, nil
}

func (s *Server) SetDebateThemes(ctx context.Context, req api.SetDebateThemesRequestObject) (api.SetDebateThemesResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	d, err := s.readableDebate(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	if !s.debateView(ctx, d).CanChooseThemes {
		return nil, errForbidden("cannot_choose_themes", "the rules of this debate do not let you choose its themes")
	}
	themes := themeCodes(&req.Body.Themes)
	filed := map[string]any{"themes": themes}
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		if l := req.Body.Language; l != nil && string(*l) != d.Language {
			if err := q.SetDebateLanguage(ctx, db.SetDebateLanguageParams{ID: d.ID, Language: string(*l)}); err != nil {
				return err
			}
			filed["language"] = *l
		}
		if d, err = q.SetDebateThemes(ctx, db.SetDebateThemesParams{ID: d.ID, Themes: themes}); err != nil {
			return err
		}
		return events.Append(ctx, q, service, events.Event{Type: events.DebateThemesChosen, AggregateType: "debate",
			AggregateID: d.ID, Actor: pg.UUID(u.ID), Payload: filed})
	})
	if err != nil {
		return nil, err
	}
	return api.SetDebateThemes200JSONResponse(s.debateView(ctx, d)), nil
}
