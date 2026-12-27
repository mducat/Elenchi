// Package doi finds what a publication is from its DOI, in the public registry of Crossref.
package doi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

var (
	ErrUnknown     = errors.New("doi: not in the registry")
	ErrUnavailable = errors.New("doi: the registry does not answer")
)

const (
	registry   = "https://api.crossref.org"
	timeout    = 8 * time.Second
	maxBytes   = 8 << 20 // the works that an article cites come with it
	maxKept    = 500
	keptFor    = 24 * time.Hour
	maxAuthors = 20
)

var (
	shape = regexp.MustCompile(`^10\.\d{4,9}(?:\.\d+)*/\S+$`)
	tag   = regexp.MustCompile(`</?[A-Za-z][^<>]*>`)
)

// Parse reads a DOI written alone, after "doi:" or as an address of doi.org, in lower case since
// case does not count. It is empty for anything else.
func Parse(s string) string {
	s = strings.TrimSpace(s)
	if u, err := url.Parse(s); err == nil && (u.Scheme == "http" || u.Scheme == "https") {
		switch strings.ToLower(u.Hostname()) {
		case "doi.org", "dx.doi.org", "www.doi.org":
			s = strings.TrimPrefix(u.Path, "/")
		default:
			return ""
		}
	} else if len(s) >= 4 && strings.EqualFold(s[:4], "doi:") {
		s = strings.TrimSpace(s[4:])
	}
	s = strings.ToLower(strings.TrimRight(s, ".,;"))
	if len(s) > 300 || !shape.MatchString(s) {
		return ""
	}
	return s
}

// In finds the DOI in the address of a publication, on doi.org or on the site of its publisher, as in
// https://www.example.org/doi/full/10.1257/pol.20200092. It is empty when there is none.
func In(address string) string {
	if id := Parse(address); id != "" {
		return id
	}
	u, err := url.Parse(address)
	if err != nil {
		return ""
	}
	_, after, ok := strings.Cut(u.Path, "/doi/")
	if !ok {
		return ""
	}
	if i := strings.Index(after, "10."); i >= 0 {
		return Parse(after[i:])
	}
	return ""
}

// Address is where a DOI leads.
func Address(doi string) string {
	return (&url.URL{Scheme: "https", Host: "doi.org", Path: "/" + doi}).String()
}

// Work is a publication, as its publisher registered it.
type Work struct {
	DOI       string
	Title     string
	In        string // the journal or the book, or else the publisher
	Kind      string // as Crossref names it: journal-article, dataset…
	Authors   []string
	Published string // 2021, 2021-03 or 2021-03-09
	Retracted bool
}

// Registry asks Crossref. It only ever talks to that host, whatever it is asked for.
type Registry struct {
	base   string
	client *http.Client
	turn   chan struct{} // Crossref takes one request at a time from an anonymous client

	mu   sync.Mutex
	kept map[string]kept
}

type kept struct {
	work Work
	at   time.Time
}

func New() *Registry { return at(registry) }

func at(base string) *Registry {
	return &Registry{base: base, turn: make(chan struct{}, 1), kept: map[string]kept{}, client: &http.Client{
		Timeout:       timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// Find gives the publication that has a DOI, as Parse reads it.
func (r *Registry) Find(ctx context.Context, doi string) (Work, error) {
	if w, ok := r.known(doi); ok {
		return w, nil
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	select {
	case r.turn <- struct{}{}:
		defer func() { <-r.turn }()
	case <-ctx.Done():
		return Work{}, ErrUnavailable
	}
	if w, ok := r.known(doi); ok { // found while waiting
		return w, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, r.base+"/v1/works/"+url.PathEscape(doi), nil)
	if err != nil {
		return Work{}, err
	}
	req.Header.Set("Accept", "application/json")
	res, err := r.client.Do(req)
	if err != nil {
		return Work{}, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return Work{}, ErrUnknown
	default:
		return Work{}, fmt.Errorf("%w: status %d", ErrUnavailable, res.StatusCode)
	}
	var body struct {
		Message record `json:"message"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, maxBytes)).Decode(&body); err != nil {
		return Work{}, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	w := body.Message.work(doi)
	if w.Title == "" {
		return Work{}, ErrUnknown
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.kept) >= maxKept {
		clear(r.kept)
	}
	r.kept[doi] = kept{w, time.Now()}
	return w, nil
}

func (r *Registry) known(doi string) (Work, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	k, ok := r.kept[doi]
	return k.work, ok && time.Since(k.at) < keptFor
}

type record struct {
	Title     []string `json:"title"`
	Container []string `json:"container-title"`
	Publisher string   `json:"publisher"`
	Type      string   `json:"type"`
	Author    []struct {
		Given  string `json:"given"`
		Family string `json:"family"`
		Name   string `json:"name"` // of an organization
	} `json:"author"`
	Issued struct {
		Parts [][]*int `json:"date-parts"` // [[null]] when unknown
	} `json:"issued"`
	// The notices about it, from its publisher or from Retraction Watch.
	UpdatedBy []notice `json:"updated-by"`
}

type notice struct {
	Type string `json:"type"`
}

func (n notice) retracts() bool {
	return n.Type == "retraction" || n.Type == "withdrawal" || n.Type == "removal"
}

func (r record) work(doi string) Work {
	w := Work{DOI: doi, Kind: r.Type, In: clean(r.Publisher, 300)}
	if len(r.Title) > 0 {
		w.Title = clean(r.Title[0], 500)
	}
	if len(r.Container) > 0 && clean(r.Container[0], 300) != "" {
		w.In = clean(r.Container[0], 300)
	}
	for _, a := range r.Author[:min(len(r.Author), maxAuthors)] {
		name := a.Name
		if a.Family != "" {
			name = a.Given + " " + a.Family
		}
		if name = clean(name, 200); name != "" {
			w.Authors = append(w.Authors, name)
		}
	}
	if len(r.Issued.Parts) > 0 {
		w.Published = date(r.Issued.Parts[0])
	}
	// Some publishers only say it in the title.
	w.Retracted = strings.HasPrefix(strings.ToUpper(w.Title), "RETRACTED") || slices.ContainsFunc(r.UpdatedBy, notice.retracts)
	return w
}

// date writes the parts that are known, and stops at one that cannot be.
func date(parts []*int) string {
	out := ""
	for i, p := range parts {
		switch {
		case p == nil || i > 2:
			return out
		case i == 0 && *p >= 1000 && *p <= 9999:
			out = fmt.Sprint(*p)
		case i == 1 && *p >= 1 && *p <= 12, i == 2 && *p >= 1 && *p <= 31:
			out += fmt.Sprintf("-%02d", *p)
		default:
			return out
		}
	}
	return out
}

// clean takes the markup out of a title: publishers send italics and formulas.
func clean(s string, limit int) string {
	s = strings.Join(strings.Fields(html.UnescapeString(tag.ReplaceAllString(s, ""))), " ")
	if r := []rune(s); len(r) > limit {
		return string(r[:limit-1]) + "…"
	}
	return s
}
