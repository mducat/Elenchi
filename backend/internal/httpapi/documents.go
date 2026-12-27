package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"path"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	api "elenchi/internal/apigen"
	"elenchi/internal/db"
	"elenchi/internal/documents"
	"elenchi/internal/pg"
)

// A group links documents to its private debates, and its claims quote them. Only its members read them: not even
// administrators. Agents read the ones that a person lets them read (documents_agents.go). What a file says never leaves
// these routes: neither the feed, nor the log, nor the events hold its name or its words. Deleting one takes away all that came from it (0055_documents.sql).

const (
	maxDocuments   = 20 // per debate
	passagesAtOnce = 200
	rowsAtOnce     = 100
	maxFound       = 100
	maxQuotedCells = 200
	uploadTime     = 5 * time.Minute
)

func addsDocument(r *http.Request) bool {
	m := debateRoute.FindStringSubmatch(r.URL.Path)
	return m != nil && m[2] == "documents" && r.Method == http.MethodPost
}

// documentUpload refuses a file before it is received, and gives a slow connection the time to send it.
func (s *Server) documentUpload(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if addsDocument(r) {
			id, err := uuid.Parse(debateRoute.FindStringSubmatch(r.URL.Path)[1])
			if err == nil {
				_, _, err = s.withDocuments(r.Context(), id)
			}
			if err == nil && r.ContentLength > documents.MaxBytes {
				err = documentError(documents.ErrTooBig)
			}
			if err != nil {
				mapError(s.Log, w, r, err)
				return
			}
			_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(uploadTime))
		}
		next.ServeHTTP(w, r)
	})
}

// withDocuments gives access to the documents of a debate: a private one, to a member of its group.
func (s *Server) withDocuments(ctx context.Context, debate uuid.UUID) (db.AppUser, debateAccess, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return u, debateAccess{}, err
	}
	a, err := s.accessTo(ctx, debate)
	if err != nil {
		return u, a, err
	}
	if a.groupRole == "" {
		return u, a, errNotFound("debate")
	}
	d, err := s.Store.Q.GetDebate(ctx, debate)
	if err == nil && d.Visibility != "PRIVATE" {
		err = errNotFound("documents")
	}
	return u, a, err
}

func documentError(err error) error {
	for e, code := range map[error]string{documents.ErrKind: "document_kind", documents.ErrTooBig: "document_too_big", documents.ErrNoText: "document_no_text",
		documents.ErrLocked: "document_locked", documents.ErrBroken: "document_broken"} {
		if errors.Is(err, e) {
			return errUnprocessable(code, e.Error())
		}
	}
	return err
}

func (s *Server) documentViews(ctx context.Context, debate uuid.UUID, only uuid.NullUUID) ([]api.Document, error) {
	u, a, err := s.withDocuments(ctx, debate)
	if err != nil {
		return nil, err
	}
	rows, err := s.Store.Q.ListDocuments(ctx, db.ListDocumentsParams{DebateID: debate, ID: only})
	if err != nil {
		return nil, err
	}
	out := make([]api.Document, 0, len(rows))
	for _, r := range rows {
		out = append(out, api.Document{Id: r.ID, Name: r.Name, Kind: api.DocumentKind(r.Kind), Size: int(r.Size), Pages: int(r.Pages), Passages: int(r.Passages),
			Sheets: sheetsOf(r.Sheets), AddedBy: r.Handle, CreatedAt: ts(r.CreatedAt), Citations: int(r.Citations), ForAgents: r.ForAgents, Url: pg.StrPtr(r.Url), Removable: r.AddedBy == u.ID || a.groupModerator()})
	}
	return out, nil
}

func sheetsOf(raw json.RawMessage) []api.DocumentSheet {
	out := []api.DocumentSheet{}
	_ = json.Unmarshal(raw, &out)
	return out
}

func (s *Server) document(ctx context.Context, debate, id uuid.UUID) (api.Document, error) {
	found, err := s.documentViews(ctx, debate, pg.UUID(id))
	if err != nil {
		return api.Document{}, err
	}
	if len(found) == 0 {
		return api.Document{}, errNotFound("document")
	}
	return found[0], nil
}

func (s *Server) ListDocuments(ctx context.Context, req api.ListDocumentsRequestObject) (api.ListDocumentsResponseObject, error) {
	out, err := s.documentViews(ctx, req.DebateId, uuid.NullUUID{})
	if err != nil {
		return nil, err
	}
	return api.ListDocuments200JSONResponse(out), nil
}

// fileName keeps the name of a file, without the folders where it was nor what does not show.
func fileName(s string) string {
	s = path.Base(strings.ReplaceAll(s, `\`, "/"))
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return -1
		}
		return r
	}, s))
}

func (s *Server) AddDocument(ctx context.Context, req api.AddDocumentRequestObject) (api.AddDocumentResponseObject, error) {
	u, _, err := s.withDocuments(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	name := fileName(req.Params.Name)
	if strings.TrimSuffix(name, path.Ext(name)) == "" {
		return nil, errUnprocessable("document_name", "the file needs a name")
	}
	if err := s.roomForDocument(ctx, req.DebateId); err != nil {
		return nil, err
	}
	data, err := io.ReadAll(req.Body)
	if err != nil {
		return nil, documentError(documents.ErrTooBig)
	}
	d, err := documents.Read(ctx, name, data)
	if err != nil {
		return nil, documentError(err)
	}
	view, err := s.keepDocument(ctx, req.DebateId, u, name, data, d, nil)
	if err != nil {
		return nil, err
	}
	return api.AddDocument201JSONResponse(view), nil
}

func (s *Server) roomForDocument(ctx context.Context, debate uuid.UUID) error {
	n, err := s.Store.Q.CountDocuments(ctx, debate)
	if err == nil && n >= maxDocuments {
		err = errConflict("too_many_documents", "this debate has as many documents as it can")
	}
	return err
}

// keepDocument keeps a file, or a page from an address, with what was read in it.
func (s *Server) keepDocument(ctx context.Context, debate uuid.UUID, u db.AppUser, name string, data []byte, d documents.Document, from *string) (api.Document, error) {
	sheets := make([]api.DocumentSheet, 0, len(d.Sheets))
	for _, x := range d.Sheets {
		sheets = append(sheets, api.DocumentSheet{Name: x.Name, Columns: x.Columns, Rows: len(x.Rows)})
	}
	about, err := json.Marshal(sheets)
	if err != nil {
		return api.Document{}, err
	}
	id := uuid.New()
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		err := q.CreateDocument(ctx, db.CreateDocumentParams{ID: id, DebateID: debate, Name: name, Kind: string(d.Kind), Data: data, Size: int32(len(data)),
			Pages: int32(d.Pages), Passages: int32(len(d.Passages)), Sheets: about, AddedBy: u.ID, Url: pg.TextPtr(from)})
		if err != nil {
			return err
		}
		p := db.AddPassagesParams{DocumentID: id}
		for i, x := range d.Passages {
			p.Positions, p.Pages, p.Numbers = append(p.Positions, int32(i+1)), append(p.Pages, int32(x.Page)), append(p.Numbers, int32(x.Number))
			p.Headings, p.Titles, p.Texts = append(p.Headings, x.Heading), append(p.Titles, x.Title), append(p.Texts, x.Text)
		}
		if err := q.AddPassages(ctx, p); err != nil {
			return err
		}
		for i, x := range d.Sheets {
			r := db.AddRowsParams{DocumentID: id}
			for j, row := range x.Rows {
				cells, err := json.Marshal(row)
				if err != nil {
					return err
				}
				r.Sheets, r.Rows, r.Cells = append(r.Sheets, int32(i+1)), append(r.Rows, int32(j+1)), append(r.Cells, string(cells))
			}
			if err := q.AddRows(ctx, r); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return api.Document{}, err
	}
	return s.document(ctx, debate, id)
}

func (s *Server) ReadDocument(ctx context.Context, req api.ReadDocumentRequestObject) (api.ReadDocumentResponseObject, error) {
	d, err := s.document(ctx, req.DebateId, req.DocumentId)
	if err != nil {
		return nil, err
	}
	out := api.DocumentPart{Document: d, Passages: []api.DocumentPassage{}, Rows: []api.DocumentRow{}}
	from, sheet, find := 1, 1, ""
	if req.Params.From != nil {
		from = *req.Params.From
	}
	if req.Params.Sheet != nil {
		sheet = *req.Params.Sheet
	}
	if req.Params.Find != nil {
		find = strings.TrimSpace(*req.Params.Find)
	}

	if len(d.Sheets) == 0 {
		var rows []db.DocumentPassage
		if find != "" {
			rows, err = s.Store.Q.FindPassages(ctx, db.FindPassagesParams{DocumentID: d.Id, Words: find, MaxResults: maxFound})
		} else {
			rows, err = s.Store.Q.ListPassages(ctx, db.ListPassagesParams{DocumentID: d.Id, First: int32(min(from, d.Passages+1)), MaxResults: passagesAtOnce})
		}
		if err != nil {
			return nil, err
		}
		for _, p := range rows {
			out.Passages = append(out.Passages, api.DocumentPassage{Position: int(p.Position), Page: int(p.Page), Number: int(p.Number), Title: p.Title, Text: p.Text})
		}
		if last := from + passagesAtOnce; find == "" && last <= d.Passages {
			out.Next = &last
		}
	} else {
		if sheet > len(d.Sheets) {
			return nil, errNotFound("sheet")
		}
		var rows []db.DocumentRow
		if find != "" {
			rows, err = s.Store.Q.FindRows(ctx, db.FindRowsParams{DocumentID: d.Id, Sheet: int32(sheet), Words: find, MaxResults: maxFound})
		} else {
			from = min(from, d.Sheets[sheet-1].Rows+1)
			rows, err = s.Store.Q.ListRows(ctx, db.ListRowsParams{DocumentID: d.Id, Sheet: int32(sheet), First: int32(from), Last: int32(from + rowsAtOnce - 1)})
		}
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			out.Rows = append(out.Rows, api.DocumentRow{Number: int(r.Row), Cells: shownIn(r.Cells)})
		}
		if last := from + rowsAtOnce; find == "" && last <= d.Sheets[sheet-1].Rows {
			out.Next = &last
		}
	}
	out.Citations, err = s.documentCitations(ctx, db.ListDocumentCitationsParams{Document: pg.UUID(d.Id)})
	if err != nil {
		return nil, err
	}
	return api.ReadDocument200JSONResponse(out), nil
}

// shownIn gives the cells of a row as the file shows them.
func shownIn(raw json.RawMessage) []string {
	var cells []documents.Cell
	_ = json.Unmarshal(raw, &cells)
	out := make([]string, 0, len(cells))
	for _, c := range cells {
		out = append(out, c.Shown)
	}
	return out
}

func (s *Server) DownloadDocument(ctx context.Context, req api.DownloadDocumentRequestObject) (api.DownloadDocumentResponseObject, error) {
	if _, _, err := s.withDocuments(ctx, req.DebateId); err != nil {
		return nil, err
	}
	f, err := s.Store.Q.GetDocumentFile(ctx, db.GetDocumentFileParams{ID: req.DocumentId, DebateID: req.DebateId})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errNotFound("document")
	}
	if err != nil {
		return nil, err
	}
	if f.Kind == string(documents.Site) { // what a browser would run stays a file
		f.Name = fileName(strings.ReplaceAll(f.Name, "/", " ")) + ".html"
	}
	return api.DownloadDocument200ApplicationoctetStreamResponse{Body: bytes.NewReader(f.Data), ContentLength: int64(len(f.Data)),
		Headers: api.DownloadDocument200ResponseHeaders{ContentDisposition: mime.FormatMediaType("attachment", map[string]string{"filename": f.Name})}}, nil
}

func (s *Server) DeleteDocument(ctx context.Context, req api.DeleteDocumentRequestObject) (api.DeleteDocumentResponseObject, error) {
	d, err := s.document(ctx, req.DebateId, req.DocumentId)
	if err != nil {
		return nil, err
	}
	if !d.Removable {
		return nil, errForbidden("not_your_document", "only who added a document or a moderator of the group deletes it")
	}
	if _, err := s.Store.Q.DeleteDocument(ctx, db.DeleteDocumentParams{ID: d.Id, DebateID: req.DebateId}); err != nil {
		return nil, err
	}
	return api.DeleteDocument204Response{}, nil
}

func (s *Server) CiteDocument(ctx context.Context, req api.CiteDocumentRequestObject) (api.CiteDocumentResponseObject, error) {
	u, _, err := s.withDocuments(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	d, err := s.document(ctx, req.DebateId, req.DocumentId)
	if err != nil {
		return nil, err
	}
	claim, err := s.Store.Q.GetDebateStatement(ctx, db.GetDebateStatementParams{StatementID: req.Body.StatementId, DebateID: req.DebateId})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errUnprocessable("not_in_debate", "this claim is not in the debate")
	}
	if err != nil {
		return nil, err
	}
	if claim.Status == db.EditorialStatusRETRACTED {
		return nil, errConflict("claim_withdrawn", "this claim was withdrawn")
	}
	c := db.CreateDocumentCitationParams{ID: uuid.New(), DebateID: req.DebateId, StatementID: claim.CanonicalID.UUID, DocumentID: pg.UUID(d.Id), CreatedBy: u.ID}
	missing := errUnprocessable("not_in_document", "the document does not say that there")
	switch b := req.Body; {
	case b.Position != nil && b.Quote != nil && b.Sheet == nil && b.Cells == nil:
		found, err := s.Store.Q.ListPassages(ctx, db.ListPassagesParams{DocumentID: d.Id, First: int32(min(*b.Position, d.Passages+1)), MaxResults: 1})
		if err != nil {
			return nil, err
		}
		quote := ""
		if len(found) > 0 {
			quote = saidIn(found[0].Text, *b.Quote)
		}
		if quote == "" {
			return nil, missing
		}
		c.Position, c.Quote = pg.Int4(*b.Position), pg.Text(quote)
	case b.Sheet != nil && b.Cells != nil && b.Position == nil && b.Quote == nil:
		r, ok := documents.ParseRange(*b.Cells)
		if !ok || *b.Sheet > len(d.Sheets) || r.LastRow > d.Sheets[*b.Sheet-1].Rows || r.LastColumn > d.Sheets[*b.Sheet-1].Columns {
			return nil, missing
		}
		if (r.LastRow-r.Row+1)*(r.LastColumn-r.Column+1) > maxQuotedCells {
			return nil, errUnprocessable("too_many_cells", "quote 200 cells at most")
		}
		c.Sheet, c.Cells = pg.Int4(*b.Sheet), pg.Text(r.String())
	default:
		return nil, errBadRequest("invalid_request", "quote words of a passage, or cells of a sheet")
	}
	if err := s.Store.Q.CreateDocumentCitation(ctx, c); err != nil {
		return nil, err
	}
	return api.CiteDocument204Response{}, nil
}

// saidIn gives a quote with its spaces in order, or "" when a text does not say it.
func saidIn(text, quote string) string {
	quote = strings.Join(strings.Fields(quote), " ")
	if !strings.Contains(strings.Join(strings.Fields(text), " "), quote) {
		return ""
	}
	return quote
}

// documentCitations gives what claims quote, as the caller may read it: they have to belong to the group.
func (s *Server) documentCitations(ctx context.Context, which db.ListDocumentCitationsParams) ([]api.DocumentCitation, error) {
	out := []api.DocumentCitation{}
	u, signedIn := currentUser(ctx)
	if !signedIn {
		return out, nil
	}
	which.Viewer = u.ID
	rows, err := s.Store.Q.ListDocumentCitations(ctx, which)
	if err != nil {
		return nil, err
	}
	claims := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		claims = append(claims, r.CurrentID)
	}
	hidden := s.hiddenSet(ctx, s.Store.Q, "statement", claims)
	moderates := map[uuid.UUID]bool{}
	for _, r := range rows {
		if _, ok := moderates[r.DebateID]; !ok {
			a, err := s.accessTo(ctx, r.DebateID)
			if err != nil {
				return nil, err
			}
			moderates[r.DebateID] = a.groupModerator()
		}
		c := api.DocumentCitation{Id: r.ID, DebateId: r.DebateID, Debate: r.DebateTitle, StatementId: r.CurrentID, Claim: r.Claim, DocumentId: pg.UUIDOrNil(r.DocumentID), Document: pg.StrPtr(r.Name),
			DocumentDebateId: pg.UUIDOrNil(r.DocumentDebateID), Quote: pg.StrPtr(r.Quote), Cells: pg.StrPtr(r.Cells), Formula: pg.StrPtr(r.Formula), Result: pg.StrPtr(r.Result), CitedBy: r.Handle, CreatedAt: ts(r.CreatedAt), Removable: r.CreatedBy == u.ID || moderates[r.DebateID]}
		if hidden[r.CurrentID] {
			c.Claim = hiddenText(ctx)
		}
		if r.Position.Valid {
			position, page, number := int(r.Position.Int32), int(r.Page.Int32), int(r.Number.Int32)
			c.Position, c.Page, c.Number = &position, &page, &number
			if r.Heading.String != "" {
				c.Heading = &r.Heading.String
			}
		}
		if r.Sheet.Valid {
			n := int(r.Sheet.Int32)
			c.Sheet = &n
			if all := sheetsOf(r.Sheets); n <= len(all) {
				c.SheetName = &all[n-1].Name
			}
			block, _ := documents.ParseRange(r.Cells.String)
			if (block.LastRow-block.Row+1)*(block.LastColumn-block.Column+1) > maxQuotedCells { // what was calculated can read more
				out = append(out, c)
				continue
			}
			held, err := s.Store.Q.ListRows(ctx, db.ListRowsParams{DocumentID: r.DocumentID.UUID, Sheet: r.Sheet.Int32, First: int32(block.Row), Last: int32(block.LastRow)})
			if err != nil {
				return nil, err
			}
			values := make([][]string, 0, len(held))
			for _, row := range held {
				cells, shown := shownIn(row.Cells), make([]string, block.LastColumn-block.Column+1)
				for i := range shown {
					if at := block.Column - 1 + i; at < len(cells) {
						shown[i] = cells[at]
					}
				}
				values = append(values, shown)
			}
			c.Values = &values
		}
		out = append(out, c)
	}
	return out, nil
}

func (s *Server) ListDocumentCitations(ctx context.Context, req api.ListDocumentCitationsRequestObject) (api.ListDocumentCitationsResponseObject, error) {
	st, err := s.Store.Q.GetStatement(ctx, req.StatementId)
	if err != nil {
		return nil, err
	}
	out, err := s.documentCitations(ctx, db.ListDocumentCitationsParams{Claim: st.CanonicalID})
	if err != nil {
		return nil, err
	}
	return api.ListDocumentCitations200JSONResponse(out), nil
}

func (s *Server) RemoveDocumentCitation(ctx context.Context, req api.RemoveDocumentCitationRequestObject) (api.RemoveDocumentCitationResponseObject, error) {
	u, a, err := s.withDocuments(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	c, err := s.Store.Q.GetDocumentCitation(ctx, db.GetDocumentCitationParams{ID: req.CitationId, DebateID: req.DebateId})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errNotFound("citation")
	}
	if err != nil {
		return nil, err
	}
	if c.CreatedBy != u.ID && !a.groupModerator() {
		return nil, errForbidden("not_your_document", "only who quoted the document or a moderator of the group removes it")
	}
	if err := s.Store.Q.DeleteDocumentCitation(ctx, c.ID); err != nil {
		return nil, err
	}
	return api.RemoveDocumentCitation204Response{}, nil
}
