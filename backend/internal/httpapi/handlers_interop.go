package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	api "elenchi/internal/apigen"
	"elenchi/internal/db"
	"elenchi/internal/domain"
	"elenchi/internal/events"
	"elenchi/internal/i18n"
	"elenchi/internal/pg"
	"elenchi/internal/snapshot"
	"elenchi/internal/store"
)

// Interoperability (F-12, §9.6): the argument graph leaves Elenchi in standard formats,
// and published fact-checks come in as sources.
//
//   - AIF — the Argument Interchange Format, in the AIFdb JSON layout used by argument
//     mining tools (OVA, AIFdb, ArguBlogging): I-nodes for claims, RA-nodes for inferences,
//     CA-nodes for conflicts, and edges between them.
//   - JSON-LD — the same graph as linked data: schema.org Claims typed with the AIF
//     ontology, plus critical questions and sources, which AIF has no place for.
//
// Rejected arguments and objections are left out; everything else carries its review
// status, which is an editorial state, never a verdict on truth (P6).

func urn(id string) string { return "urn:uuid:" + id }

func (s *Server) ExportDebate(ctx context.Context, req api.ExportDebateRequestObject) (api.ExportDebateResponseObject, error) {
	d, err := s.readableDebate(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	snap, err := store.LoadSnapshot(ctx, s.Store.Q, d.ID)
	if err != nil {
		return nil, err
	}
	s.maskSnapshot(ctx, s.Store.Q, snap)
	lang := i18n.FromContext(ctx)
	format := "aif"
	if req.Params.Format != nil {
		format = string(*req.Params.Format)
	}
	if format == "jsonld" {
		doc, err := s.exportJSONLD(ctx, d, snap, lang)
		if err != nil {
			return nil, err
		}
		return api.ExportDebate200JSONResponse(doc), nil
	}
	return api.ExportDebate200JSONResponse(exportAIF(d, snap, lang)), nil
}

func schemeName(id, lang string) string {
	if sc, ok := domain.Catalog[id]; ok {
		return domain.LocalizedScheme(sc, lang).Name
	}
	return id
}

func kept(status string) bool { return status != "REJECTED" && status != "RETRACTED" }

// exportAIF builds an AIFdb-style document. Node ids are the Elenchi UUIDs, so an export
// can be matched back to the platform.
func exportAIF(d db.Debate, snap *snapshot.Snapshot, lang string) map[string]any {
	now := time.Now().UTC().Format("2006-01-02 15:04:05")
	nodes := []map[string]any{}
	edges := []map[string]any{}
	edge := func(from, to string) {
		edges = append(edges, map[string]any{"edgeID": from + ">" + to, "fromID": from, "toID": to, "formEdgeID": nil})
	}
	present := map[string]bool{}
	for _, st := range snap.Statements {
		present[st.ID] = true
		nodes = append(nodes, map[string]any{"nodeID": st.ID, "text": st.Text, "type": "I", "timestamp": now,
			"elenchi": map[string]any{"kind": st.Kind, "status": st.Status, "version": st.Version}})
	}
	for _, inf := range snap.Inferences {
		if !kept(inf.Status) {
			continue
		}
		present[inf.ID] = true
		nodes = append(nodes, map[string]any{"nodeID": inf.ID, "text": schemeName(inf.Scheme, lang), "type": "RA", "timestamp": now,
			"scheme": inf.Scheme, "elenchi": map[string]any{"status": inf.Status, "scheme_version": inf.SchemeVersion}})
		for _, p := range inf.Premises {
			edge(p, inf.ID)
			if own := inf.PremiseSchemes[p]; own != "" {
				edges[len(edges)-1]["elenchi"] = map[string]any{"scheme": own}
			}
		}
		edge(inf.ID, inf.ConclusionID)
	}
	for _, c := range snap.Conflicts {
		if !kept(c.Status) {
			continue
		}
		from, to := c.SourceStatementID, c.TargetStatementID
		if c.SourceInferenceID != "" {
			from = c.SourceInferenceID
		}
		if c.TargetInferenceID != "" {
			to = c.TargetInferenceID
		}
		if !present[from] || !present[to] {
			continue // one end was rejected: the conflict has nothing to stand on
		}
		text := map[string]string{"REBUT": "Default Rebuttal", "UNDERCUT": "Default Undercutter", "UNDERMINE": "Default Undermining"}[c.Kind]
		nodes = append(nodes, map[string]any{"nodeID": c.ID, "text": text, "type": "CA", "timestamp": now,
			"elenchi": map[string]any{"kind": c.Kind, "status": c.Status}})
		edge(from, c.ID)
		edge(c.ID, to)
	}
	return map[string]any{
		"AIF":          map[string]any{"version": "AIFdb JSON", "generator": "Elenchi"},
		"nodes":        nodes,
		"edges":        edges,
		"locutions":    []any{},
		"participants": []any{},
		"elenchi": map[string]any{"debate_id": d.ID, "title": d.Title, "question": d.Question, "language": d.Language,
			"exported_at": time.Now().UTC(), "scheme_catalog_version": snap.SchemeCatalog,
			"note": "Statuses are editorial or review states, not verdicts on truth."},
	}
}

func (s *Server) exportJSONLD(ctx context.Context, d db.Debate, snap *snapshot.Snapshot, lang string) (map[string]any, error) {
	graph := []map[string]any{{
		"@id": urn(d.ID.String()), "@type": "schema:Question", "schema:name": d.Title, "schema:text": d.Question,
		"schema:inLanguage": d.Language, "schema:dateCreated": d.CreatedAt.Time.UTC(),
	}}
	ids := make([]uuid.UUID, 0, len(snap.Statements))
	for _, st := range snap.Statements {
		if id, err := uuid.Parse(st.ID); err == nil {
			ids = append(ids, id)
		}
	}
	sources, err := s.Store.Q.ListSourcesForStatements(ctx, db.ListSourcesForStatementsParams{StatementIds: ids, Debate: pg.UUID(d.ID)})
	if err != nil {
		return nil, err
	}
	cites := map[string][]map[string]any{}
	for _, l := range sources {
		w := map[string]any{"@id": urn(l.Source.ID.String()), "@type": "schema:CreativeWork", "schema:name": l.Source.Title,
			"elenchi:sourceType": l.Source.SourceType, "elenchi:role": l.Role}
		if l.Source.Publisher.Valid {
			w["schema:publisher"] = map[string]any{"@type": "schema:Organization", "schema:name": l.Source.Publisher.String}
		}
		if l.Source.Uri.Valid {
			w["schema:url"] = l.Source.Uri.String
		}
		if l.Source.PublishedAt.Valid {
			w["schema:datePublished"] = l.Source.PublishedAt.Time.UTC()
		}
		cites[l.StatementID.String()] = append(cites[l.StatementID.String()], w)
	}
	present := map[string]bool{}
	for _, st := range snap.Statements {
		present[st.ID] = true
		n := map[string]any{"@id": urn(st.ID), "@type": []string{"schema:Claim", "aif:I-node"}, "schema:text": st.Text,
			"aif:claimText": st.Text, "elenchi:kind": st.Kind, "elenchi:editorialStatus": st.Status, "schema:isPartOf": urn(d.ID.String())}
		if c := cites[st.ID]; len(c) > 0 {
			n["schema:citation"] = c
		}
		graph = append(graph, n)
	}
	for _, inf := range snap.Inferences {
		if !kept(inf.Status) {
			continue
		}
		present[inf.ID] = true
		prem := make([]map[string]string, 0, len(inf.Premises))
		own := []map[string]any{} // on the argument: a statement may be of another type elsewhere
		for _, p := range inf.Premises {
			prem = append(prem, map[string]string{"@id": urn(p)})
			if scheme := inf.PremiseSchemes[p]; scheme != "" {
				own = append(own, map[string]any{"aif:Premise": map[string]string{"@id": urn(p)}, "aif:fulfils": "elenchi:scheme/" + scheme})
			}
		}
		n := map[string]any{"@id": urn(inf.ID), "@type": "aif:RA-node", "aif:Premise": prem,
			"aif:Conclusion": map[string]string{"@id": urn(inf.ConclusionID)}, "aif:fulfils": "elenchi:scheme/" + inf.Scheme,
			"schema:name": schemeName(inf.Scheme, lang), "elenchi:reviewStatus": inf.Status}
		if len(own) > 0 {
			n["elenchi:premiseSchemes"] = own
		}
		graph = append(graph, n)
	}
	for _, c := range snap.Conflicts {
		if !kept(c.Status) {
			continue
		}
		from, to := c.SourceStatementID, c.TargetStatementID
		if c.SourceInferenceID != "" {
			from = c.SourceInferenceID
		}
		if c.TargetInferenceID != "" {
			to = c.TargetInferenceID
		}
		if !present[from] || !present[to] {
			continue
		}
		graph = append(graph, map[string]any{"@id": urn(c.ID), "@type": "aif:CA-node", "aif:Conflicting": map[string]string{"@id": urn(from)},
			"aif:Conflicted": map[string]string{"@id": urn(to)}, "elenchi:conflictKind": c.Kind, "elenchi:reviewStatus": c.Status})
	}
	qs, err := s.Store.Q.ListDebateCriticalQuestions(ctx, d.ID)
	if err != nil {
		return nil, err
	}
	for _, q := range qs {
		if !q.InferenceID.Valid || !present[q.InferenceID.UUID.String()] {
			continue
		}
		n := map[string]any{"@id": urn(q.ID.String()), "@type": "elenchi:CriticalQuestion", "schema:text": cqPrompt(lang, q),
			"elenchi:questions": map[string]string{"@id": urn(q.InferenceID.UUID.String())}, "elenchi:status": string(q.Status)}
		if q.AnswerStatementID.Valid {
			n["elenchi:answeredBy"] = map[string]string{"@id": urn(q.AnswerStatementID.UUID.String())}
		}
		graph = append(graph, n)
	}
	return map[string]any{
		"@context": map[string]any{
			"schema":  "https://schema.org/",
			"aif":     "http://www.arg.dundee.ac.uk/aif#",
			"elenchi": "https://elenchi.org/ns#",
		},
		"@graph": graph,
	}, nil
}

// ---- ClaimReview import --------------------------------------------------------------------

type claimReview struct {
	ClaimReviewed string `json:"claimReviewed"`
	URL           string `json:"url"`
	Name          string `json:"name"`
	Headline      string `json:"headline"`
	DatePublished string `json:"datePublished"`
	InLanguage    any    `json:"inLanguage"`
	Author        any    `json:"author"`
	Publisher     any    `json:"publisher"`
	ReviewRating  struct {
		RatingValue   any    `json:"ratingValue"`
		BestRating    any    `json:"bestRating"`
		WorstRating   any    `json:"worstRating"`
		AlternateName string `json:"alternateName"`
		Name          string `json:"name"`
	} `json:"reviewRating"`
	ItemReviewed json.RawMessage `json:"itemReviewed"`
}

// findClaimReview accepts a ClaimReview object, an array, or a JSON-LD @graph holding one.
func findClaimReview(v any) map[string]any {
	switch x := v.(type) {
	case map[string]any:
		if t, ok := x["@type"]; ok {
			switch tt := t.(type) {
			case string:
				if strings.EqualFold(strings.TrimPrefix(tt, "schema:"), "ClaimReview") {
					return x
				}
			case []any:
				for _, e := range tt {
					if s, ok := e.(string); ok && strings.EqualFold(strings.TrimPrefix(s, "schema:"), "ClaimReview") {
						return x
					}
				}
			}
		}
		if g, ok := x["@graph"]; ok {
			return findClaimReview(g)
		}
		if _, ok := x["claimReviewed"]; ok {
			return x
		}
	case []any:
		for _, e := range x {
			if m := findClaimReview(e); m != nil {
				return m
			}
		}
	}
	return nil
}

// nameOf reads schema.org "author"/"publisher": a string, an object with a name, or a list.
func nameOf(v any) string {
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x)
	case map[string]any:
		if n, ok := x["name"].(string); ok {
			return strings.TrimSpace(n)
		}
	case []any:
		if len(x) > 0 {
			return nameOf(x[0])
		}
	}
	return ""
}

func number(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return f, err == nil
	}
	return 0, false
}

// ratingRole maps a published verdict to how the review bears on the claim. The textual
// rating wins (fact-checkers' scales differ); the numeric scale is the fallback.
func ratingRole(label string, value, best, worst any) string {
	l := " " + strings.ToLower(label) + " "
	for _, w := range []string{"mixed", "mixture", "half", "partly", "partially", "partial", "unproven", "unsupported", "missing context",
		"needs context", "en partie", "partiellement", "mitigé", "à nuancer", "imprécis", "manque de contexte", "sans preuve", "invérifiable"} {
		if strings.Contains(l, w) {
			return "CONTEXT"
		}
	}
	for _, w := range []string{"false", "incorrect", "inaccurate", "wrong", "fake", "pants on fire", "misleading", "not true", "untrue",
		"debunked", "faux", "fausse", "inexact", "trompeur", "infondé", "intox", "erroné"} {
		if strings.Contains(l, w) {
			return "CONTESTS"
		}
	}
	for _, w := range []string{"true", "correct", "accurate", "confirmed", "vrai", "exact", "fondé", "confirmé"} {
		if strings.Contains(l, w) {
			return "SUPPORTS"
		}
	}
	v, ok1 := number(value)
	b, ok2 := number(best)
	w, ok3 := number(worst)
	if !ok2 {
		b, ok2 = 5, true
	}
	if !ok3 {
		w, ok3 = 1, true
	}
	if ok1 && b != w {
		r := (v - w) / (b - w)
		switch {
		case r >= 0.75:
			return "SUPPORTS"
		case r <= 0.25:
			return "CONTESTS"
		}
	}
	return "CONTEXT"
}

func normalizeClaim(s string) string {
	return strings.Join(strings.Fields(strings.ToLower(strings.Trim(s, " \t\n\"“”«»'"))), " ")
}

func (s *Server) ImportClaimReview(ctx context.Context, req api.ImportClaimReviewRequestObject) (api.ImportClaimReviewResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	d, err := s.readableDebate(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	raw := findClaimReview(map[string]any(*req.Body))
	if raw == nil {
		return nil, errUnprocessable("not_a_claimreview", "no schema.org ClaimReview found in the document")
	}
	b, _ := json.Marshal(raw)
	var cr claimReview
	if err := json.Unmarshal(b, &cr); err != nil {
		return nil, errUnprocessable("not_a_claimreview", "malformed ClaimReview: "+firstLine(err.Error()))
	}
	claim := strings.TrimSpace(cr.ClaimReviewed)
	if len([]rune(claim)) < 3 {
		return nil, errUnprocessable("missing_claim", "the ClaimReview has no claimReviewed text")
	}
	if len([]rune(claim)) > 2000 {
		claim = string([]rune(claim)[:2000])
	}
	var uri *string
	if cr.URL != "" {
		pu, err := url.Parse(cr.URL)
		if err != nil || (pu.Scheme != "https" && pu.Scheme != "http") || pu.Host == "" {
			return nil, errBadRequest("invalid_uri", "the review url must be http(s)")
		}
		uri = &cr.URL // stored as data, never fetched (SSRF, §12.7)
	}
	label := strings.TrimSpace(cr.ReviewRating.AlternateName)
	if label == "" {
		label = strings.TrimSpace(cr.ReviewRating.Name)
	}
	role := ratingRole(label, cr.ReviewRating.RatingValue, cr.ReviewRating.BestRating, cr.ReviewRating.WorstRating)
	if label == "" {
		if v, ok := number(cr.ReviewRating.RatingValue); ok {
			label = strconv.FormatFloat(v, 'f', -1, 64)
			if best, ok := number(cr.ReviewRating.BestRating); ok {
				label += "/" + strconv.FormatFloat(best, 'f', -1, 64)
			}
		} else {
			label = "?"
		}
	}
	publisher := nameOf(cr.Author)
	if publisher == "" {
		publisher = nameOf(cr.Publisher)
	}
	title := strings.TrimSpace(cr.Headline)
	if title == "" {
		title = strings.TrimSpace(cr.Name)
	}
	if title == "" {
		title = fmt.Sprintf(i18n.Words{i18n.EN: "Fact-check: “%s”", i18n.FR: "Vérification : « %s »", i18n.ES: "Verificación: «%s»",
			i18n.DE: "Faktencheck: „%s“", i18n.IT: "Verifica: «%s»", i18n.PT: "Checagem: “%s”"}.For(ctx), label)
	}
	if len([]rune(title)) > 500 {
		title = string([]rune(title)[:500])
	}
	var published *time.Time
	for _, layout := range []string{time.RFC3339, "2006-01-02"} {
		if t, err := time.Parse(layout, cr.DatePublished); err == nil {
			published = &t
			break
		}
	}
	lang := d.Language
	if l, ok := cr.InLanguage.(string); ok && len(l) >= 2 {
		lang = strings.ToLower(l[:2])
	}
	citation, _ := json.Marshal(map[string]any{"format": "schema.org/ClaimReview", "claimReviewed": claim, "rating": label,
		"ratingValue": cr.ReviewRating.RatingValue, "bestRating": cr.ReviewRating.BestRating, "worstRating": cr.ReviewRating.WorstRating,
		"itemReviewed": json.RawMessage(nonEmpty(cr.ItemReviewed))})

	var out api.ClaimReviewImportResult
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		// Reuse the claim when the debate already states it word for word.
		var stmtID uuid.UUID
		rows, err := q.ListDebateStatements(ctx, db.ListDebateStatementsParams{DebateID: d.ID, Limit: 10000})
		if err != nil {
			return err
		}
		want := normalizeClaim(claim)
		for _, r := range rows {
			if normalizeClaim(r.Text) == want && r.Status != db.EditorialStatusRETRACTED {
				stmtID = r.ID
				break
			}
		}
		created := stmtID == uuid.Nil
		if created {
			st, err := createStatement(ctx, q, newStatement{DebateID: d.ID, Text: claim, Kind: "FACT", Language: lang,
				Actor: u.ID, Trace: map[string]any{"imported_from": "ClaimReview"}})
			if err != nil {
				return err
			}
			stmtID = st.ID
		}
		level := int16(2)
		src, err := q.CreateSource(ctx, db.CreateSourceParams{ID: uuid.New(), SourceType: "FACT_CHECK", CorrectionStatus: "UNKNOWN",
			HierarchyLevel: pg.Int2(ptrInt(int(level))), Title: title, Publisher: pg.TextPtr(strPtrOrNil(publisher)), Uri: pg.TextPtr(uri),
			PublishedAt: pg.Time(published), Citation: citation, CreatedBy: pg.UUID(u.ID)})
		if err != nil {
			return err
		}
		locator, _ := json.Marshal(map[string]any{"rating": label})
		if err := q.AttachSource(ctx, db.AttachSourceParams{StatementID: stmtID, SourceID: src.ID, Role: role, Locator: locator,
			CreatedBy: pg.UUID(u.ID)}); err != nil {
			return err
		}
		out = api.ClaimReviewImportResult{StatementId: stmtID, SourceId: src.ID, Role: role, Rating: label, Created: created}
		return events.Append(ctx, q, service, events.Event{Type: events.SourceAttached, AggregateType: "statement",
			AggregateID: stmtID, Actor: pg.UUID(u.ID), Payload: map[string]any{"source_id": src.ID, "role": role, "imported": "ClaimReview"}})
	})
	if err != nil {
		return nil, err
	}
	return api.ImportClaimReview201JSONResponse(out), nil
}

func nonEmpty(b json.RawMessage) json.RawMessage {
	if len(b) == 0 {
		return json.RawMessage("null")
	}
	return b
}

func ptrInt(i int) *int { return &i }

func strPtrOrNil(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
