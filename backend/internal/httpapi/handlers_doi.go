package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	api "elenchi/internal/apigen"
	"elenchi/internal/doi"
)

// Publications tells what a publication is from its DOI.
type Publications interface {
	Find(ctx context.Context, doi string) (doi.Work, error)
}

// FindSource fills in a source from a DOI, for a person who then says what it is worth.
func (s *Server) FindSource(ctx context.Context, req api.FindSourceRequestObject) (api.FindSourceResponseObject, error) {
	if _, err := requireUser(ctx); err != nil {
		return nil, err
	}
	id := doi.Parse(req.Body.Uri)
	if id == "" {
		return nil, errUnprocessable("not_a_doi", "a DOI looks like 10.1000/182")
	}
	unavailable := &apiError{http.StatusServiceUnavailable, "doi_unavailable", "the registry of publications does not answer"}
	if s.DOI == nil {
		return nil, unavailable
	}
	w, err := s.DOI.Find(ctx, id)
	switch {
	case errors.Is(err, doi.ErrUnknown):
		return nil, &apiError{http.StatusNotFound, "doi_unknown", "Crossref does not have this DOI"}
	case errors.Is(err, doi.ErrUnavailable):
		s.Log.Warn("doi lookup", "err", err)
		return nil, unavailable
	case err != nil:
		return nil, err
	}
	address, now := doi.Address(id), time.Now().UTC()
	citation := map[string]any{"doi": id}
	if len(w.Authors) > 0 {
		citation["authors"] = w.Authors
	}
	out := api.SourceCreate{SourceType: sourceTypeOf(w.Kind), Title: w.Title, Uri: &address, RetrievedAt: &now, Citation: &citation}
	if w.In != "" {
		out.Publisher = &w.In
	}
	if w.Published != "" {
		citation["issued"] = w.Published
		// What is not known of the date is its beginning: citation says how precise it is.
		day, err := time.Parse(time.DateOnly, w.Published+"-01-01"[len(w.Published)-4:])
		if err == nil {
			out.PublishedAt = &day
		}
	}
	return api.FindSource200JSONResponse{Source: out, Retracted: w.Retracted}, nil
}

func sourceTypeOf(kind string) api.SourceCreateSourceType {
	switch {
	case kind == "dataset" || kind == "database":
		return api.PRIMARYDATA
	case strings.HasPrefix(kind, "report") || kind == "standard":
		return api.INSTITUTIONALDOCUMENT
	}
	return api.SCIENTIFICPUBLICATION
}

// isRetracted asks about a source being attached. A registry that does not answer prevents nothing.
func (s *Server) isRetracted(ctx context.Context, id string) bool {
	if s.DOI == nil {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	w, err := s.DOI.Find(ctx, id)
	return err == nil && w.Retracted
}
