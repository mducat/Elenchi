package httpapi

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"unicode"

	"github.com/google/uuid"

	api "elenchi/internal/apigen"
	"elenchi/internal/db"
	"elenchi/internal/pg"
	"elenchi/internal/vocabulary"
)

// ListVocabulary returns the words the analysis knows in a debate: the common dictionary
// and what participants added.
func (s *Server) ListVocabulary(ctx context.Context, req api.ListVocabularyRequestObject) (api.ListVocabularyResponseObject, error) {
	if _, err := s.readableDebate(ctx, req.DebateId); err != nil {
		return nil, err
	}
	terms, err := vocabulary.List(ctx, s.Store.Q, req.DebateId)
	if err != nil {
		return nil, err
	}
	return api.ListVocabulary200JSONResponse(vocabularyView(terms)), nil
}

// vocabularyView merges a debate's additions into the shared terms they extend.
func vocabularyView(terms []vocabulary.Term) []api.VocabularyTerm {
	out := []api.VocabularyTerm{}
	at := map[string]int{}
	for _, t := range terms {
		i, seen := at[t.Key]
		if !seen {
			i = len(out)
			at[t.Key] = i
			v := api.VocabularyTerm{Key: t.Key, Kind: api.VocabularyTermKind(t.Kind), Labels: []api.VocabularyLabel{}, Broader: []string{}, PartOf: []string{}}
			if t.Definition != "" {
				v.Definition = &t.Definition
			}
			out = append(out, v)
		}
		for _, l := range t.Labels {
			out[i].Labels = append(out[i].Labels, api.VocabularyLabel{Id: l.ID, Text: l.Label, Shared: t.Shared(), AddedBy: pg.StrPtr(l.Author)})
		}
		out[i].Broader = append(out[i].Broader, t.Broader...)
		out[i].PartOf = append(out[i].PartOf, t.PartOf...)
	}
	return out
}

// GetVocabularyGraph returns the dictionary as a graph, for display.
func (s *Server) GetVocabularyGraph(ctx context.Context, req api.GetVocabularyGraphRequestObject) (api.GetVocabularyGraphResponseObject, error) {
	var debate uuid.UUID // none: only the common dictionary
	if req.Params.DebateId != nil {
		debate = *req.Params.DebateId
		if _, err := s.readableDebate(ctx, debate); err != nil {
			return nil, err
		}
	}
	terms, err := vocabulary.List(ctx, s.Store.Q, debate)
	if err != nil {
		return nil, err
	}
	links, err := vocabulary.Links(ctx, s.Store.Q, debate, terms)
	if err != nil {
		return nil, err
	}
	places := map[string]bool{}
	for _, t := range terms {
		var a vocabulary.Attributes
		if err := json.Unmarshal(t.Attributes, &a); err != nil {
			return nil, err
		}
		places[t.Key] = places[t.Key] || a.Place
	}
	out := api.VocabularyGraph{Nodes: []api.VocabularyNode{}, Edges: []api.VocabularyEdge{}}
	for _, v := range vocabularyView(terms) {
		out.Nodes = append(out.Nodes, api.VocabularyNode{Key: v.Key, Kind: string(v.Kind), Labels: v.Labels, Definition: v.Definition, Place: places[v.Key]})
	}
	for _, l := range links {
		out.Edges = append(out.Edges, api.VocabularyEdge{Source: l.Source, Target: l.Target, Type: l.Kind, Directed: l.Directed})
	}
	return api.GetVocabularyGraph200JSONResponse(out), nil
}

// GetVocabularyOrigin follows a definition down to the basic notions.
func (s *Server) GetVocabularyOrigin(_ context.Context, req api.GetVocabularyOriginRequestObject) (api.GetVocabularyOriginResponseObject, error) {
	entries, err := vocabulary.Origin(req.Params.Key)
	if err != nil {
		return nil, err
	}
	if entries == nil {
		return nil, errNotFound("notion")
	}
	out := api.GetVocabularyOrigin200JSONResponse{}
	for _, e := range entries {
		v := api.VocabularyDefinition{Key: e.ID, Name: e.Name, Kind: e.Kind, Definition: e.Definition, Basic: e.Basic,
			Distance: e.Distance, Steps: e.Steps, Words: []api.VocabularyDefinitionWord{}}
		for _, w := range e.Words {
			if w.Target != "" {
				v.Words = append(v.Words, api.VocabularyDefinitionWord{Start: w.Start, End: w.End, Target: w.Target})
			}
		}
		out = append(out, v)
	}
	return out, nil
}

// AddVocabulary teaches a word to one debate, as a synonym of a known term or as a new
// concept placed under it.
func (s *Server) AddVocabulary(ctx context.Context, req api.AddVocabularyRequestObject) (api.AddVocabularyResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	if _, err := s.readableDebate(ctx, req.DebateId); err != nil {
		return nil, err
	}
	label := strings.Join(strings.Fields(req.Body.Label), " ")
	if !strings.ContainsFunc(label, unicode.IsLetter) || strings.ContainsFunc(label, unicode.IsControl) {
		return nil, errBadRequest("invalid_label", "a word or an expression is required")
	}
	target := ""
	if req.Body.Target != nil {
		target = *req.Body.Target
	}
	var view api.VocabularyTerm
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		terms, err := vocabulary.List(ctx, q, req.DebateId)
		if err != nil {
			return err
		}
		var found *vocabulary.Term // the target; its row in this debate if it has one
		for i := range terms {
			t := &terms[i]
			has := slices.ContainsFunc(t.Labels, func(l db.ListVocabularyLabelsRow) bool { return strings.EqualFold(l.Label, label) })
			if t.Key == target {
				found = t
				if has && req.Body.Relation == api.SAMEAS {
					return errConflict("already_exists", "“"+label+"” already has this meaning")
				}
			}
			if has && !t.Shared() {
				return errConflict("already_exists", "this debate already defines “"+label+"”")
			}
		}
		relation := req.Body.Relation
		if relation != api.NEW && found == nil {
			return errUnprocessable("unknown_term", "the term to link to does not exist")
		}
		var term db.VocabularyTerm
		if relation == api.SAMEAS {
			term = found.VocabularyTerm
			if found.Shared() {
				term, err = q.UpsertVocabularyTerm(ctx, db.UpsertVocabularyTermParams{DebateID: pg.UUID(req.DebateId),
					Key: found.Key, Kind: found.Kind, Attributes: json.RawMessage(`{}`)})
			}
		} else {
			if found != nil && relation != api.NEW && found.Kind != vocabulary.KindConcept {
				return errUnprocessable("not_a_concept", "an action can only receive synonyms")
			}
			attrs, _ := json.Marshal(vocabulary.Attributes{Place: req.Body.Place != nil && *req.Body.Place})
			// Random key: two debates, or a later common dictionary, may use the same word.
			term, err = q.UpsertVocabularyTerm(ctx, db.UpsertVocabularyTermParams{DebateID: pg.UUID(req.DebateId),
				Key: "d-" + uuid.NewString(), Kind: vocabulary.KindConcept, Attributes: attrs})
			if err == nil && relation != api.NEW {
				err = q.AddVocabularyLink(ctx, db.AddVocabularyLinkParams{TermID: term.ID, Kind: string(relation), TargetKey: target})
			}
		}
		if err != nil {
			return err
		}
		if _, err := q.AddVocabularyLabel(ctx, db.AddVocabularyLabelParams{TermID: term.ID, Label: label, CreatedBy: pg.UUID(u.ID)}); err != nil {
			return err
		}
		if terms, err = vocabulary.List(ctx, q, req.DebateId); err != nil {
			return err
		}
		if _, err := vocabulary.Graph(terms); err != nil { // never store what the analysis cannot load
			return errUnprocessable("invalid_vocabulary", err.Error())
		}
		for _, v := range vocabularyView(terms) {
			if v.Key == term.Key {
				view = v
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return api.AddVocabulary201JSONResponse(view), nil
}

func (s *Server) DeleteVocabulary(ctx context.Context, req api.DeleteVocabularyRequestObject) (api.DeleteVocabularyResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	if _, err := s.readableDebate(ctx, req.DebateId); err != nil {
		return nil, err
	}
	a, err := s.accessTo(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	l, err := s.Store.Q.GetDebateVocabularyLabel(ctx, db.GetDebateVocabularyLabelParams{ID: req.LabelId, DebateID: req.DebateId})
	if err != nil {
		return nil, err
	}
	if l.CreatedBy != pg.UUID(u.ID) && !isReviewer(u) && !a.groupModerator() {
		return nil, errForbidden("not_author", "only the person who added this word or a reviewer can remove it")
	}
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		if err := q.DeleteVocabularyLabel(ctx, l.ID); err != nil {
			return err
		}
		return q.DeleteVocabularyTermWithoutLabel(ctx, l.TermID)
	})
	if err != nil {
		return nil, err
	}
	return api.DeleteVocabulary204Response{}, nil
}
