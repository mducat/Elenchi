package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"path"
	"strings"

	api "elenchi/internal/apigen"
	"elenchi/internal/documents"
	"elenchi/internal/webpage"
)

// Pages copies a page of the web.
type Pages interface {
	Copy(ctx context.Context, address string) (webpage.Page, error)
}

// AddPage copies a page into a private debate, for a member of its group who gives the address. From there it is a document
// like the others: hidden from agents until somebody allows it, and deleted with all that comes from it.
func (s *Server) AddPage(ctx context.Context, req api.AddPageRequestObject) (api.AddPageResponseObject, error) {
	u, _, err := s.withDocuments(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	if s.Pages == nil {
		return nil, &apiError{http.StatusServiceUnavailable, "pages_off", "this server copies no page"}
	}
	if err := s.roomForDocument(ctx, req.DebateId); err != nil {
		return nil, err
	}
	p, err := s.Pages.Copy(ctx, req.Body.Url)
	if err != nil {
		for e, code := range map[error]string{webpage.ErrAddress: "page_address", webpage.ErrUnreachable: "page_unreachable", webpage.ErrKind: "page_kind", webpage.ErrTooBig: "document_too_big"} {
			if errors.Is(err, e) {
				return nil, errUnprocessable(code, e.Error())
			}
		}
		return nil, err
	}
	var d documents.Document
	name := ""
	if p.PDF {
		name = strings.TrimSuffix(pageName(p.URL), ".pdf") + ".pdf"
		d, err = documents.Read(ctx, name, p.Data)
	} else if d, name, err = documents.ReadPage(ctx, p.ContentType, p.Data); name == "" {
		name = pageName(p.URL)
	}
	if errors.Is(err, documents.ErrNoText) && !p.PDF {
		return nil, errUnprocessable("page_no_text", "the page has no text of its own, like one that its scripts write")
	}
	if err != nil {
		return nil, documentError(err)
	}
	view, err := s.keepDocument(ctx, req.DebateId, u, name, p.Data, d, &p.URL)
	if err != nil {
		return nil, err
	}
	return api.AddPage201JSONResponse(view), nil
}

// pageName names what has no title: the end of its address, or its site.
func pageName(address string) string {
	u, err := url.Parse(address)
	if err != nil {
		return "page"
	}
	if name := fileName(path.Base(u.Path)); name != "" && name != "." && name != "/" {
		return shorten(name, 150)
	}
	return shorten(u.Hostname(), 150)
}
