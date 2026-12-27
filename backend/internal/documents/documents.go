// Package documents reads the files that a group adds to its private debate: the passages of a text,
// with where each is, and the cells of a table. It works by rules, on this machine: nothing is sent
// anywhere. A file is data that anybody may have made: its size, its kind and the time spent on it are
// bounded, and nothing in it is ever run.
package documents

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/unicode"
)

const (
	MaxBytes    = 20 << 20
	MaxPages    = 500
	MaxPassages = 20000
	MaxSheets   = 30
	MaxRows     = 50000 // of all the sheets
	MaxColumns  = 200
	maxCell     = 2000 // runes
	maxPassage  = 5000 // runes: a longer one is cut in several
	maxUnzipped = 120 << 20
)

var (
	ErrKind   = errors.New("this kind of file is not read")
	ErrTooBig = errors.New("the file is too long")
	ErrNoText = errors.New("the file has no text, like a scan")
	ErrLocked = errors.New("the file is protected by a password")
	ErrBroken = errors.New("the file cannot be read")
)

type Kind string

const (
	PDF  Kind = "PDF"
	DOCX Kind = "DOCX"
	XLSX Kind = "XLSX"
	CSV  Kind = "CSV"
	Text Kind = "TEXT"
	Site Kind = "SITE" // a page of the web, copied: ReadPage
)

// Passage is a paragraph. Page is 0 where the file has none, like a Word file. Number counts the
// paragraphs of the page, or those of the file without pages.
type Passage struct {
	Page    int
	Number  int
	Heading string // the title that it is under
	Title   bool   // it is a title itself
	Text    string
}

// Cell is what a table shows and, when that is not the same, the value behind it.
type Cell struct {
	Shown string `json:"s"`
	Value string `json:"v,omitempty"`
}

type Sheet struct {
	Name    string
	Columns int
	Rows    [][]Cell // the first one is row 1
}

type Document struct {
	Kind     Kind
	Pages    int
	Passages []Passage
	Sheets   []Sheet
}

var reading = make(chan struct{}, 2) // files read at once, since one can take much memory

// Read finds the kind of a file from its name, checks it against what the file holds, and reads it.
func Read(ctx context.Context, name string, data []byte) (Document, error) {
	if len(data) > MaxBytes {
		return Document{}, ErrTooBig
	}
	select {
	case reading <- struct{}{}:
		defer func() { <-reading }()
	case <-ctx.Done():
		return Document{}, ctx.Err()
	}
	var d Document
	var err error
	zip, pdf := bytes.HasPrefix(data, []byte("PK\x03\x04")), bytes.Contains(data[:min(1024, len(data))], []byte("%PDF-"))
	switch ext := strings.ToLower(path.Ext(name)); {
	case ext == ".pdf" && pdf:
		d, err = readPDF(ctx, data)
	case ext == ".docx" && zip:
		d, err = readDOCX(data)
	case ext == ".xlsx" && zip:
		d, err = readXLSX(ctx, data)
	case (ext == ".docx" || ext == ".xlsx") && bytes.HasPrefix(data, []byte("\xd0\xcf\x11\xe0")): // how Office encrypts them
		return d, ErrLocked
	case ext == ".pdf" || ext == ".docx" || ext == ".xlsx":
		return d, ErrBroken
	case ext == ".csv" || ext == ".tsv":
		d, err = readCSV(data)
	case ext == ".txt" || ext == ".md":
		d, err = readText(data)
	default:
		return d, ErrKind
	}
	if err != nil {
		return Document{}, err
	}
	d.Passages = tidy(d.Passages)
	if len(d.Passages) > MaxPassages {
		return Document{}, ErrTooBig
	}
	if len(d.Passages) == 0 && len(d.Sheets) == 0 {
		return Document{}, ErrNoText
	}
	return d, nil
}

// decode gives the text of a file without a declared encoding: UTF-8, UTF-16 with its mark, or the one
// of Windows in Western Europe, which Excel still writes.
func decode(data []byte) (string, error) {
	if bytes.HasPrefix(data, []byte("\xff\xfe")) || bytes.HasPrefix(data, []byte("\xfe\xff")) {
		out, err := unicode.UTF16(unicode.LittleEndian, unicode.UseBOM).NewDecoder().Bytes(data)
		if err != nil {
			return "", ErrBroken
		}
		return string(out), nil
	}
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	if bytes.IndexByte(data, 0) >= 0 {
		return "", ErrBroken
	}
	if utf8.Valid(data) {
		return string(data), nil
	}
	out, err := charmap.Windows1252.NewDecoder().Bytes(data)
	if err != nil {
		return "", ErrBroken
	}
	return string(out), nil
}

var blankLine = regexp.MustCompile(`\n[ \t]*\n`)

func readText(data []byte) (Document, error) {
	text, err := decode(data)
	if err != nil {
		return Document{}, err
	}
	d := Document{Kind: Text}
	for _, p := range blankLine.Split(strings.ReplaceAll(text, "\r\n", "\n"), -1) {
		t := strings.TrimLeft(strings.TrimSpace(p), "#")
		d.Passages = append(d.Passages, Passage{Text: t, Title: t != strings.TrimSpace(p) || titled(t)})
	}
	return d, nil
}

// article is how the titles of statutes and rules begin.
var article = regexp.MustCompile(`(?i)^(article|art\.|chapitre|chapter|titre|section|annexe|appendix|préambule|preamble)(\s+(\d|[ivxlc]+\b|premier\b|unique\b|[a-z]\b)|\s*$)`)

func titled(text string) bool {
	return utf8.RuneCountInString(text) <= 120 && !strings.Contains(text, "\n") && article.MatchString(text) && !strings.HasSuffix(text, ";")
}

// tidy joins the words of each passage by one space, leaves out the empty ones, numbers the others and
// tells which title they are under.
func tidy(in []Passage) []Passage {
	out, heading, page, n := []Passage{}, "", -1, 0
	for _, p := range in {
		text := strings.Join(strings.Fields(clean(p.Text)), " ")
		if text == "" {
			continue
		}
		if p.Page != page {
			page, n = p.Page, 0
		}
		if p.Title {
			heading = cut(text, 200)
		}
		for text != "" {
			part := text
			if utf8.RuneCountInString(text) > maxPassage {
				part = string([]rune(text)[:maxPassage])
				if at := strings.LastIndexByte(part, ' '); at > 0 {
					part = part[:at]
				}
			}
			n++
			out = append(out, Passage{Page: p.Page, Number: n, Heading: heading, Title: p.Title, Text: part})
			text = strings.TrimSpace(text[len(part):])
		}
	}
	return out
}

// clean leaves out what a database or a page cannot hold, and hyphens that only cut a word at a line's end.
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\u00ad' || r == '\ufffe' || r == '\uffff' || r < ' ' && r != '\n' && r != '\t' && r != '\r' {
			return -1
		}
		return r
	}, strings.ToValidUTF8(s, ""))
}

func cut(s string, most int) string {
	if r := []rune(s); len(r) > most {
		return string(r[:most-1]) + "…"
	}
	return s
}

// ---- cells -----------------------------------------------------------------------------------

// Range is a block of cells. Rows and columns count from 1.
type Range struct{ Column, Row, LastColumn, LastRow int }

var cells = regexp.MustCompile(`^([A-Z]{1,3})([1-9]\d{0,6})(?::([A-Z]{1,3})([1-9]\d{0,6}))?$`)

// ParseRange reads "B2" or "B2:C7", from any corner to the opposite one.
func ParseRange(s string) (Range, bool) {
	m := cells.FindStringSubmatch(strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(s), "$", "")))
	if m == nil {
		return Range{}, false
	}
	row, _ := strconv.Atoi(m[2])
	r := Range{column(m[1]), row, column(m[1]), row}
	if m[3] != "" {
		c := column(m[3])
		n, _ := strconv.Atoi(m[4])
		r = Range{min(r.Column, c), min(row, n), max(r.Column, c), max(row, n)}
	}
	return r, true
}

func (r Range) String() string {
	first := fmt.Sprintf("%s%d", ColumnName(r.Column), r.Row)
	if r.Column == r.LastColumn && r.Row == r.LastRow {
		return first
	}
	return fmt.Sprintf("%s:%s%d", first, ColumnName(r.LastColumn), r.LastRow)
}

func column(letters string) int {
	n := 0
	for _, l := range letters {
		n = n*26 + int(l-'A') + 1
	}
	return n
}

// ColumnName gives A for 1, and AA for 27.
func ColumnName(n int) string {
	s := ""
	for ; n > 0; n = (n - 1) / 26 {
		s = string(rune('A'+(n-1)%26)) + s
	}
	return s
}
