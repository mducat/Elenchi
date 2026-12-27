package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	api "elenchi/internal/apigen"
	"elenchi/internal/db"
	"elenchi/internal/documents"
	"elenchi/internal/pg"
	"elenchi/internal/words"
)

// Agents that debate in a private debate read its documents through these routes, and only the ones that a person lets them
// read. What they are given goes to Claude, so it is as little as they need: the titles of a text, then the few excerpts
// that they ask for, and of a table the headings of its columns, then what is calculated here. All of it is kept, as
// references, for the group to see. A quote is checked against the document before the claim that has it is published.

const (
	maxExcerpts    = 6 // in a turn
	excerptRunes   = 1500
	foundAtOnce    = 2
	maxOtherPlaces = 10
	maxResults     = 12 // in a turn
	maxTitles      = 80
	maxHeadings    = 60 // of columns
	headRows       = 200
	keptRunes      = 8000 // of what earlier turns read, given with each turn
	keptResults    = 40
	beginningRunes = 300
)

var errReadEnough = errConflict("read_enough", "enough was read in this turn")

func (s *Server) LetAgentsRead(ctx context.Context, req api.LetAgentsReadRequestObject) (api.LetAgentsReadResponseObject, error) {
	d, err := s.document(ctx, req.DebateId, req.DocumentId)
	if err != nil {
		return nil, err
	}
	if !d.Removable {
		return nil, errForbidden("not_your_document", "only who added a document or a moderator of the group says who reads it")
	}
	if err := s.Store.Q.LetAgentsRead(ctx, db.LetAgentsReadParams{ID: d.Id, DebateID: req.DebateId, ForAgents: req.Body.Allowed}); err != nil {
		return nil, err
	}
	if d, err = s.document(ctx, req.DebateId, req.DocumentId); err != nil {
		return nil, err
	}
	return api.LetAgentsRead200JSONResponse(d), nil
}

func (s *Server) ListDocumentsSent(ctx context.Context, req api.ListDocumentsSentRequestObject) (api.ListDocumentsSentResponseObject, error) {
	if _, _, err := s.withDocuments(ctx, req.DebateId); err != nil {
		return nil, err
	}
	rows, err := s.Store.Q.ListSent(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	out := api.ListDocumentsSent200JSONResponse{}
	for _, r := range rows {
		v := api.DocumentSent{DebateId: r.DebateID, Debate: r.DebateTitle, ExchangeId: r.ExchangeID, Turn: int(r.Turn), Kind: api.DocumentSentKind(r.Kind), CreatedAt: ts(r.CreatedAt),
			DocumentId: pg.UUIDOrNil(r.DocumentID), Document: pg.StrPtr(r.Name), DocumentDebateId: pg.UUIDOrNil(r.DocumentDebateID), Position: pg.IntPtr(r.Position), LastPosition: pg.IntPtr(r.LastPosition),
			Page: pg.IntPtr(r.Page), Number: pg.IntPtr(r.Number), Heading: pg.StrPtr(r.Heading), LastPage: pg.IntPtr(r.LastPage), LastNumber: pg.IntPtr(r.LastNumber),
			Sheet: pg.IntPtr(r.Sheet), Cells: pg.StrPtr(r.Cells), Formula: pg.StrPtr(r.Formula), Result: pg.StrPtr(r.Result)}
		if all := sheetsOf(r.Sheets); r.Sheet.Valid && int(r.Sheet.Int32) <= len(all) {
			v.SheetName = &all[r.Sheet.Int32-1].Name
		}
		out = append(out, v)
	}
	return out, nil
}

// ---- routes of the agents ------------------------------------------------------------------

// A reader is an agent in its turn, in a private debate, with the documents that it may read.
type reader struct {
	q      *db.Queries
	debate db.Debate
	turn   *turn
	files  []db.ListDocumentsForAgentsRow
}

// asReader runs something for the agent whose turn it is. The debate is locked meanwhile, so that what an agent is given is
// counted, and so that nothing is given once a person took a document back.
func (s *Server) asReader(ctx context.Context, number int, f func(r reader) error) error {
	key, ok := currentLLM(ctx)
	if !ok {
		return errUnauthenticated()
	}
	x, err := s.Store.Q.ExchangeOfKey(ctx, key.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return errNotFound("exchange")
	}
	if err != nil {
		return err
	}
	if _, err := s.unconcluded(ctx, x.DebateID); err != nil {
		return err
	}
	return s.Store.InTx(ctx, func(q *db.Queries) error {
		d, err := q.LockDebate(ctx, x.DebateID)
		if err != nil {
			return err
		}
		t, err := turnOf(ctx, q, key, d)
		if err != nil {
			return err
		}
		if number > 0 && number != t.next.Number {
			return errTurnOver()
		}
		if t.next.Person {
			return errHeld()
		}
		files, err := q.ListDocumentsForAgents(ctx, d.ID)
		if err != nil {
			return err
		}
		return f(reader{q, d, t, files})
	})
}

func (r reader) file(id uuid.UUID) (db.ListDocumentsForAgentsRow, error) {
	at := slices.IndexFunc(r.files, func(f db.ListDocumentsForAgentsRow) bool { return f.ID == id })
	if at < 0 {
		return db.ListDocumentsForAgentsRow{}, errNotFound("document")
	}
	return r.files[at], nil
}

func (r reader) sent(ctx context.Context, kind api.DocumentSentKind, p db.AddSentParams) error {
	if p.ID == uuid.Nil {
		p.ID = uuid.New()
	}
	p.DebateID, p.ExchangeID, p.Turn, p.Kind, p.Excerpts = r.debate.ID, r.turn.exchange.ID, int32(r.turn.next.Number), string(kind), max(p.Excerpts, 1)
	return r.q.AddSent(ctx, p)
}

func (s *Server) ListDocumentsForAgents(ctx context.Context, _ api.ListDocumentsForAgentsRequestObject) (api.ListDocumentsForAgentsResponseObject, error) {
	out := api.ListDocumentsForAgents200JSONResponse{Documents: []api.AgentDocument{}, Quotes: []api.AgentQuoted{}, Read: []api.AgentExcerpt{}, Results: []api.AgentCalculated{}}
	err := s.asReader(ctx, 0, func(r reader) error {
		for _, f := range r.files {
			v, err := r.outline(ctx, f)
			if err != nil {
				return err
			}
			out.Documents = append(out.Documents, v)
			if err := r.sent(ctx, api.SentOutline, db.AddSentParams{DocumentID: pg.UUID(f.ID)}); err != nil { // once in an exchange
				return err
			}
		}
		var err error
		if out.Read, err = r.readBefore(ctx, r.turn.next.Number); err != nil {
			return err
		}
		if out.Results, err = r.resultsBefore(ctx); err != nil {
			return err
		}
		quoted, err := r.q.ListQuotedForAgents(ctx, r.debate.ID)
		if err != nil {
			return err
		}
		before, err := r.q.ListSentPassages(ctx, db.ListSentPassagesParams{ExchangeID: r.turn.exchange.ID})
		if err != nil {
			return err
		}
		for i := range out.Documents {
			v := &out.Documents[i]
			v.Opened = slices.ContainsFunc(before, func(b db.ListSentPassagesRow) bool { return b.DocumentID.UUID == v.Id }) ||
				slices.ContainsFunc(out.Results, func(c api.AgentCalculated) bool { return c.Document == v.Id })
		}
		for _, c := range quoted {
			out.Quotes = append(out.Quotes, api.AgentQuoted{Claim: c.ClaimID, Document: c.DocumentID, Position: pg.IntPtr(c.Position), Words: pg.StrPtr(c.Quote),
				Cells: pg.StrPtr(c.Cells), Formula: pg.StrPtr(c.Formula), Result: pg.StrPtr(c.Result)})
			if !c.Position.Valid || slices.ContainsFunc(before, func(b db.ListSentPassagesRow) bool {
				return b.DocumentID.UUID == c.DocumentID && b.Position.Int32 <= c.Position.Int32 && c.Position.Int32 <= b.LastPosition.Int32
			}) {
				continue
			}
			before = append(before, db.ListSentPassagesRow{DocumentID: pg.UUID(c.DocumentID), Position: c.Position, LastPosition: c.Position})
			// A person quoted it, maybe before the agents came. It takes nothing from what they can read.
			if err := r.sent(ctx, api.SentPassages, db.AddSentParams{DocumentID: pg.UUID(c.DocumentID), Position: c.Position, LastPosition: c.Position}); err != nil {
				return err
			}
		}
		return nil
	})
	return out, err
}

// readBefore gives the paragraphs that agents of this exchange opened, up to a turn, so that the next ones do not open them
// again. It stops when there is enough, the last ones first, and puts them back in the order of the documents.
func (r reader) readBefore(ctx context.Context, turn int) ([]api.AgentExcerpt, error) {
	rows, err := r.q.ListPassagesBefore(ctx, db.ListPassagesBeforeParams{ExchangeID: r.turn.exchange.ID, Turn: int32(turn)})
	if err != nil {
		return nil, err
	}
	have, size := map[uuid.UUID]map[int]api.AgentParagraph{}, 0
	for _, w := range rows {
		id := w.DocumentID.UUID
		if _, err := r.file(id); err != nil { // taken back since
			continue
		}
		found, err := r.q.ListPassages(ctx, db.ListPassagesParams{DocumentID: id, First: w.Position.Int32, MaxResults: w.LastPosition.Int32 - w.Position.Int32 + 1})
		if err != nil {
			return nil, err
		}
		found = slices.DeleteFunc(found, func(p db.DocumentPassage) bool { _, there := have[id][int(p.Position)]; return there })
		n := 0
		for _, p := range found {
			n += utf8.RuneCountInString(p.Text)
		}
		if size > 0 && size+n > keptRunes {
			break
		}
		size += n
		for _, p := range found {
			if have[id] == nil {
				have[id] = map[int]api.AgentParagraph{}
			}
			have[id][int(p.Position)] = api.AgentParagraph{Position: int(p.Position), Page: int(p.Page), Title: p.Title, Text: p.Text}
		}
	}
	out := []api.AgentExcerpt{}
	for _, f := range r.files {
		last := -1
		for _, at := range slices.Sorted(maps.Keys(have[f.ID])) {
			if last < 0 || at != last+1 {
				out = append(out, api.AgentExcerpt{Document: f.ID})
			}
			x := &out[len(out)-1]
			x.Paragraphs, last = append(x.Paragraphs, have[f.ID][at]), at
		}
	}
	return out, nil
}

// resultsBefore gives what was calculated for this exchange, each formula once.
func (r reader) resultsBefore(ctx context.Context) ([]api.AgentCalculated, error) {
	rows, err := r.q.ListResultsBefore(ctx, r.turn.exchange.ID)
	if err != nil {
		return nil, err
	}
	out := []api.AgentCalculated{}
	for _, w := range rows {
		v := api.AgentCalculated{Id: w.ID, Document: w.DocumentID.UUID, Sheet: int(w.Sheet.Int32), Formula: w.Formula.String, Result: w.Result.String}
		_, err := r.file(v.Document)
		if err == nil && len(out) < keptResults && !slices.ContainsFunc(out, func(o api.AgentCalculated) bool {
			return o.Document == v.Document && o.Sheet == v.Sheet && o.Formula == v.Formula
		}) {
			out = append(out, v)
		}
	}
	slices.Reverse(out)
	return out, nil
}

// outline is what an agent knows of a document before it reads anything: the titles of a text, the headings of a table.
func (r reader) outline(ctx context.Context, f db.ListDocumentsForAgentsRow) (api.AgentDocument, error) {
	v := api.AgentDocument{Id: f.ID, Name: f.Name, Pages: int(f.Pages), Passages: int(f.Passages), Titles: []api.AgentParagraph{}, Sheets: []api.AgentSheet{}}
	titles, err := r.q.ListTitles(ctx, db.ListTitlesParams{DocumentID: f.ID, MaxResults: maxTitles + 1})
	if err != nil {
		return v, err
	}
	for _, t := range titles[:min(len(titles), maxTitles)] {
		v.Titles = append(v.Titles, api.AgentParagraph{Position: int(t.Position), Page: int(t.Page), Title: true, Text: shorten(t.Text, 120)})
	}
	v.MoreTitles = len(titles) > maxTitles
	if f.Url.Valid {
		words, err := r.q.GetFirstWords(ctx, f.ID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return v, err
		}
		v.Page = &api.AgentPage{Url: f.Url.String, CopiedAt: ts(f.CreatedAt), Beginning: shorten(words, beginningRunes)}
	}
	for i, sheet := range sheetsOf(f.Sheets) {
		held, err := r.q.ListRows(ctx, db.ListRowsParams{DocumentID: f.ID, Sheet: int32(i + 1), First: 1, Last: headRows})
		if err != nil {
			return v, err
		}
		rows := make([][]documents.Cell, 0, len(held))
		for _, h := range held {
			rows = append(rows, cellsOf(h.Cells))
		}
		head := documents.HeaderRow(rows[:min(len(rows), 10)])
		w := api.AgentSheet{Name: sheet.Name, Rows: sheet.Rows, Columns: []api.AgentColumn{}}
		for c := 1; c <= min(sheet.Columns, maxHeadings); c++ {
			column := api.AgentColumn{Cells: documents.Range{Column: c, Row: min(head+1, sheet.Rows), LastColumn: c, LastRow: sheet.Rows}.String(), Numbers: documents.Numeric(rows[head:], c)}
			if head > 0 && c <= len(rows[head-1]) {
				column.Title = shorten(rows[head-1][c-1].Shown, 80)
			}
			w.Columns = append(w.Columns, column)
		}
		v.Sheets = append(v.Sheets, w)
	}
	return v, nil
}

func cellsOf(raw json.RawMessage) []documents.Cell {
	var cells []documents.Cell
	_ = json.Unmarshal(raw, &cells)
	return cells
}

func shorten(s string, most int) string {
	if r := []rune(s); len(r) > most {
		return string(r[:most-1]) + "…"
	}
	return s
}

func (s *Server) ReadForAgent(ctx context.Context, req api.ReadForAgentRequestObject) (api.ReadForAgentResponseObject, error) {
	b, wanted := req.Body, ""
	if b.Words != nil {
		wanted = strings.TrimSpace(*b.Words)
	}
	if (wanted != "") == (b.From != nil) || b.From != nil && b.Document == nil {
		return nil, errBadRequest("invalid_request", "name a paragraph of a document, or words to look for")
	}
	out := api.ReadForAgent200JSONResponse{Excerpts: []api.AgentExcerpt{}, Elsewhere: []api.AgentPlace{}}
	err := s.asReader(ctx, b.Turn, func(r reader) error {
		used, err := r.q.CountSent(ctx, db.CountSentParams{ExchangeID: r.turn.exchange.ID, Turn: int32(b.Turn)})
		if err != nil {
			return err
		}
		if out.Left = maxExcerpts - int(used.Passages); out.Left <= 0 {
			return errReadEnough
		}
		files := r.files
		if b.Document != nil {
			f, err := r.file(*b.Document)
			if err != nil {
				return err
			}
			files = []db.ListDocumentsForAgentsRow{f}
		}
		if wanted == "" {
			found, err := r.q.ListPassages(ctx, db.ListPassagesParams{DocumentID: files[0].ID, First: int32(min(*b.From, int(files[0].Passages)+1)), MaxResults: 40})
			if err != nil {
				return err
			}
			if len(found) == 0 {
				return errNotFound("paragraph")
			}
			x, cost := excerpt(found)
			if cost > out.Left {
				return errReadEnough
			}
			return r.give(ctx, &out, x, cost)
		}
		return r.search(ctx, &out, files, wanted)
	})
	return out, err
}

// excerpt takes paragraphs in a row, until there is enough or another part begins. It tells for how many it counts.
func excerpt(all []db.DocumentPassage) (api.AgentExcerpt, int) {
	x, size, body := api.AgentExcerpt{Document: all[0].DocumentID, Paragraphs: []api.AgentParagraph{}}, 0, false
	for _, p := range all {
		n := utf8.RuneCountInString(p.Text)
		if size > 0 && (size+n > excerptRunes || body && p.Title) {
			break
		}
		size, body = size+n, body || !p.Title
		x.Paragraphs = append(x.Paragraphs, api.AgentParagraph{Position: int(p.Position), Page: int(p.Page), Title: p.Title, Text: p.Text})
	}
	return x, max(1, (size+excerptRunes-1)/excerptRunes)
}

func (r reader) give(ctx context.Context, out *api.ReadForAgent200JSONResponse, x api.AgentExcerpt, cost int) error {
	first, last := x.Paragraphs[0].Position, x.Paragraphs[len(x.Paragraphs)-1].Position
	out.Excerpts, out.Left = append(out.Excerpts, x), out.Left-cost
	return r.sent(ctx, api.SentPassages, db.AddSentParams{DocumentID: pg.UUID(x.Document), Position: pg.Int4(first), LastPosition: pg.Int4(last), Excerpts: int32(cost)})
}

func (r reader) search(ctx context.Context, out *api.ReadForAgent200JSONResponse, files []db.ListDocumentsForAgentsRow, wanted string) error {
	var all []db.DocumentPassage
	var texts []string
	for _, f := range files {
		if f.Passages == 0 {
			continue
		}
		found, err := r.q.ListPassages(ctx, db.ListPassagesParams{DocumentID: f.ID, First: 1, MaxResults: f.Passages})
		if err != nil {
			return err
		}
		for _, p := range found {
			all, texts = append(all, p), append(texts, p.Heading+"\n"+p.Text)
		}
	}
	// What this turn already has is not given again.
	given, err := r.q.ListSentPassages(ctx, db.ListSentPassagesParams{ExchangeID: r.turn.exchange.ID, Turn: pg.Int4(r.turn.next.Number)})
	if err != nil {
		return err
	}
	before, err := r.readBefore(ctx, r.turn.next.Number-1) // the agent has it already: it is told where
	if err != nil {
		return err
	}
	for _, i := range documents.Rank(texts, wanted) {
		p := all[i]
		if slices.ContainsFunc(before, func(x api.AgentExcerpt) bool {
			return x.Document == p.DocumentID && x.Paragraphs[0].Position <= int(p.Position) && int(p.Position) <= x.Paragraphs[len(x.Paragraphs)-1].Position
		}) {
			if len(out.Elsewhere) < maxOtherPlaces {
				out.Elsewhere = append(out.Elsewhere, api.AgentPlace{Document: p.DocumentID, Position: int(p.Position), Page: int(p.Page)})
			}
			continue
		}
		if slices.ContainsFunc(given, func(g db.ListSentPassagesRow) bool {
			return g.DocumentID.UUID == p.DocumentID && g.Position.Int32 <= p.Position && p.Position <= g.LastPosition.Int32
		}) {
			continue
		}
		end := i
		for end < len(all) && all[end].DocumentID == p.DocumentID {
			end++
		}
		if x, cost := excerpt(all[i:end]); len(out.Excerpts) < foundAtOnce && cost <= out.Left {
			if err := r.give(ctx, out, x, cost); err != nil {
				return err
			}
			given = append(given, db.ListSentPassagesRow{DocumentID: pg.UUID(p.DocumentID), Position: pg.Int4(int(p.Position)), LastPosition: pg.Int4(x.Paragraphs[len(x.Paragraphs)-1].Position)})
		} else if len(out.Elsewhere) < maxOtherPlaces {
			out.Elsewhere = append(out.Elsewhere, api.AgentPlace{Document: p.DocumentID, Position: int(p.Position), Page: int(p.Page)})
		} else {
			break
		}
	}
	return nil
}

func (s *Server) CalculateForAgent(ctx context.Context, req api.CalculateForAgentRequestObject) (api.CalculateForAgentResponseObject, error) {
	b, out := req.Body, api.CalculateForAgent200JSONResponse{Results: []api.AgentResult{}}
	err := s.asReader(ctx, b.Turn, func(r reader) error {
		f, err := r.file(b.Document)
		if err != nil {
			return err
		}
		sheets := sheetsOf(f.Sheets)
		if b.Sheet > len(sheets) {
			return errNotFound("sheet")
		}
		used, err := r.q.CountSent(ctx, db.CountSentParams{ExchangeID: r.turn.exchange.ID, Turn: int32(b.Turn)})
		if err != nil {
			return err
		}
		if out.Left = maxResults - int(used.Results); len(b.Formulas) > out.Left {
			return errReadEnough
		}
		known, err := r.resultsBefore(ctx)
		if err != nil {
			return err
		}
		for _, text := range b.Formulas {
			v := api.AgentResult{Formula: text}
			got, err := r.calculate(ctx, f.ID, b.Sheet, sheets[b.Sheet-1], text)
			var wrong documents.FormulaError
			if errors.As(err, &wrong) {
				v.Error = &wrong.Why
			} else if err != nil {
				return err
			} else if got.Cells == (documents.Range{}) { // plain numbers: nothing of the document, so nothing to quote nor to count
				v.Formula, v.Result = got.Formula, &got.Result
			} else if at := slices.IndexFunc(known, func(k api.AgentCalculated) bool {
				return k.Document == f.ID && k.Sheet == b.Sheet && k.Formula == got.Formula
			}); at >= 0 {
				v.Id, v.Formula, v.Result, v.LeftOut = &known[at].Id, got.Formula, &got.Result, got.Left
			} else {
				id := uuid.New()
				v.Id, v.Formula, v.Result, v.LeftOut, out.Left = &id, got.Formula, &got.Result, got.Left, out.Left-1
				if err := r.sent(ctx, api.SentResult, db.AddSentParams{ID: id, DocumentID: pg.UUID(f.ID), Sheet: pg.Int4(b.Sheet), Cells: pg.Text(got.Cells.String()),
					Formula: pg.Text(got.Formula), Result: pg.Text(got.Result)}); err != nil {
					return err
				}
				known = append(known, api.AgentCalculated{Id: id, Document: f.ID, Sheet: b.Sheet, Formula: got.Formula, Result: got.Result})
			}
			out.Results = append(out.Results, v)
		}
		return nil
	})
	return out, err
}

func (r reader) calculate(ctx context.Context, document uuid.UUID, n int, sheet api.DocumentSheet, text string) (documents.Calculated, error) {
	f, err := documents.ReadFormula(text, sheet.Rows, sheet.Columns)
	if err != nil {
		return documents.Calculated{}, err
	}
	held, err := r.q.ListRows(ctx, db.ListRowsParams{DocumentID: document, Sheet: int32(n), First: int32(f.Cells.Row), Last: int32(f.Cells.LastRow)})
	if err != nil {
		return documents.Calculated{}, err
	}
	rows := make(map[int][]documents.Cell, len(held))
	for _, h := range held {
		rows[int(h.Row)] = cellsOf(h.Cells)
	}
	return f.Calculate(rows)
}

// checkQuotes reads what an agent says that its claim draws from documents: each has to be there, word for word, in one that
// it may read, or to be a result that was calculated for its exchange.
func checkQuotes(ctx context.Context, q *db.Queries, d db.Debate, t *turn, quotes []api.AgentQuote, by uuid.UUID) ([]db.CreateDocumentCitationParams, error) {
	files, err := q.ListDocumentsForAgents(ctx, d.ID)
	if err != nil {
		return nil, err
	}
	readable := func(id uuid.UUID) bool {
		return slices.ContainsFunc(files, func(f db.ListDocumentsForAgentsRow) bool { return f.ID == id })
	}
	missing := errUnprocessable("not_in_document", "no document that agents may read says that there")
	var out []db.CreateDocumentCitationParams
	for _, v := range quotes {
		c := db.CreateDocumentCitationParams{ID: uuid.New(), DebateID: d.ID, CreatedBy: by}
		switch {
		case v.Result != nil && v.Document == nil && v.Position == nil && v.Words == nil:
			x, err := q.GetSentResult(ctx, db.GetSentResultParams{ID: *v.Result, ExchangeID: t.exchange.ID})
			if errors.Is(err, pgx.ErrNoRows) || err == nil && !readable(x.DocumentID.UUID) {
				return nil, missing
			}
			if err != nil {
				return nil, err
			}
			c.DocumentID, c.Sheet, c.Cells, c.Formula, c.Result = x.DocumentID, x.Sheet, x.Cells, x.Formula, x.Result
		case v.Result == nil && v.Document != nil && v.Position != nil && v.Words != nil:
			if !readable(*v.Document) {
				return nil, missing
			}
			found, err := q.ListPassages(ctx, db.ListPassagesParams{DocumentID: *v.Document, First: int32(min(*v.Position, documents.MaxPassages+1)), MaxResults: 1})
			if err != nil {
				return nil, err
			}
			if len(found) == 0 || int(found[0].Position) != *v.Position {
				return nil, missing
			}
			// A model may write another apostrophe than the document: what is kept is what the document says.
			said := []rune(found[0].Text)
			from, to, ok := words.Find(found[0].Text, *v.Words)
			if !ok {
				return nil, missing
			}
			quote := string(said[from:to])
			c.DocumentID, c.Position, c.Quote = pg.UUID(*v.Document), pg.Int4(*v.Position), pg.Text(quote)
		default:
			return nil, errBadRequest("invalid_request", "quote the words of a paragraph, or a result")
		}
		out = append(out, c)
	}
	return out, nil
}
