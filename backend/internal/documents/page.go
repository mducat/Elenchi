package documents

import (
	"bytes"
	"context"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
	"golang.org/x/net/html/charset"
)

const maxTags = 400 // of tags in one another

// ReadPage reads the text of a page of the web, with its title. What surrounds the text is left out, and so is what the
// page does not show: nobody would see what it says.
func ReadPage(ctx context.Context, contentType string, data []byte) (Document, string, error) {
	select {
	case reading <- struct{}{}:
		defer func() { <-reading }()
	case <-ctx.Done():
		return Document{}, "", ctx.Err()
	}
	d, title := Document{Kind: Site}, ""
	if strings.HasPrefix(strings.ToLower(contentType), "text/plain") {
		t, err := readText(data)
		if err != nil {
			return Document{}, "", err
		}
		d.Passages = t.Passages
	} else {
		in, err := charset.NewReader(bytes.NewReader(data), contentType)
		if err != nil {
			return Document{}, "", ErrBroken
		}
		root, err := html.Parse(in)
		if err != nil {
			return Document{}, "", ErrBroken
		}
		title = strings.Join(strings.Fields(clean(textOf(first(root, atom.Title, 0)))), " ")
		r := pageReader{}
		r.read(mainOf(root), 0)
		r.end(false)
		d.Passages = r.out
	}
	if d.Passages = tidy(d.Passages); len(d.Passages) > MaxPassages {
		return Document{}, "", ErrTooBig
	}
	if len(d.Passages) == 0 {
		return Document{}, "", ErrNoText
	}
	return d, cut(title, 200), nil
}

// mainOf gives the part of a page that is its subject, when it says which one that is.
func mainOf(root *html.Node) *html.Node {
	if m := first(root, atom.Main, 0); m != nil && len(strings.Fields(textOf(m))) > 0 {
		return m
	}
	if b := first(root, atom.Body, 0); b != nil {
		return b
	}
	return root
}

func first(n *html.Node, tag atom.Atom, depth int) *html.Node {
	if n == nil || depth > maxTags {
		return nil
	}
	if n.Type == html.ElementNode && n.DataAtom == tag && n.Namespace == "" {
		return n
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if found := first(c, tag, depth+1); found != nil {
			return found
		}
	}
	return nil
}

func textOf(n *html.Node) string {
	r := pageReader{}
	r.read(n, 0)
	r.end(false)
	var all []string
	for _, p := range r.out {
		all = append(all, p.Text)
	}
	return strings.Join(all, " ")
}

type pageReader struct {
	out  []Passage
	text strings.Builder
}

// end closes the paragraph in progress.
func (r *pageReader) end(title bool) {
	if t := strings.TrimSpace(r.text.String()); t != "" {
		r.out = append(r.out, Passage{Text: t, Title: title || titled(t)})
	}
	r.text.Reset()
}

func (r *pageReader) read(n *html.Node, depth int) {
	if n == nil || depth > maxTags {
		return
	}
	if n.Type == html.TextNode {
		r.text.WriteString(n.Data)
		return
	}
	if n.Type == html.ElementNode && unread(n) {
		return
	}
	title, block := false, n.Type == html.DocumentNode
	if n.Type == html.ElementNode {
		switch n.DataAtom {
		case atom.Br:
			r.text.WriteByte(' ')
			return
		case atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6:
			title, block = true, true
		case atom.Td, atom.Th: // the cells of a row stay together
			if r.text.Len() > 0 {
				r.text.WriteString(" | ")
			}
		case atom.A, atom.Abbr, atom.B, atom.Bdi, atom.Bdo, atom.Button, atom.Cite, atom.Code, atom.Data, atom.Del, atom.Dfn, atom.Em, atom.Font, atom.I, atom.Ins, atom.Kbd, atom.Label, atom.Mark,
			atom.Q, atom.S, atom.Samp, atom.Small, atom.Span, atom.Strong, atom.Sub, atom.Sup, atom.Time, atom.Title, atom.Tt, atom.U, atom.Var, atom.Wbr:
		default:
			block = !within(n, atom.Td, atom.Th)
			if !block && r.text.Len() > 0 {
				r.text.WriteByte(' ')
			}
		}
	}
	if title && within(n, atom.Td, atom.Th) {
		title, block = false, false
	}
	if block {
		r.end(false)
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		r.read(c, depth+1)
	}
	if block {
		r.end(title)
	}
}

func within(n *html.Node, tags ...atom.Atom) bool {
	for p, i := n.Parent, 0; p != nil && i < 8; p, i = p.Parent, i+1 {
		for _, t := range tags {
			if p.DataAtom == t {
				return true
			}
		}
	}
	return false
}

// unread tells what is not text for a reader: scripts, menus, forms, and what is hidden.
func unread(n *html.Node) bool {
	switch n.DataAtom {
	case atom.Script, atom.Style, atom.Noscript, atom.Template, atom.Nav, atom.Footer, atom.Aside, atom.Form, atom.Select, atom.Textarea, atom.Iframe, atom.Object,
		atom.Svg, atom.Math, atom.Canvas, atom.Audio, atom.Video, atom.Dialog, atom.Menu:
		return true
	case atom.Button: // but one that opens an answer below its question, or explains a word
		return !within(n, atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6, atom.Dt, atom.P, atom.Pre)
	case atom.Header: // of the site, not of an article
		return !within(n, atom.Article, atom.Main, atom.Section)
	}
	for _, a := range n.Attr {
		switch v := strings.ToLower(strings.Join(strings.Fields(a.Val), "")); a.Key {
		case "hidden":
			return true
		case "aria-hidden":
			if v == "true" {
				return true
			}
		case "role":
			if v == "navigation" || v == "banner" || v == "contentinfo" || v == "search" || v == "dialog" {
				return true
			}
		case "style":
			if strings.Contains(v, "display:none") || strings.Contains(v, "visibility:hidden") || strings.Contains(v, "font-size:0") {
				return true
			}
		}
	}
	return false
}
