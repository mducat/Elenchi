package documents

import (
	"context"
	"errors"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/klippa-app/go-pdfium"
	pdferrors "github.com/klippa-app/go-pdfium/errors"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/webassembly"
	"github.com/tetratelabs/wazero"
)

// PDF files are read by PDFium, the reader of Chrome, inside WebAssembly: whatever a file does to it, it
// reaches neither the files nor the network of this machine, and gets a bounded memory. It is started for the
// first one, reads one at a time, and is left behind for a new one when a file keeps it busy for too long.
var (
	pdfLock sync.Mutex
	pdfPool pdfium.Pool
)

const (
	pdfTime   = 45 * time.Second
	pdfMemory = 8192 // blocks of 64 KiB, so 512 MiB
)

func readPDF(ctx context.Context, data []byte) (Document, error) {
	pdfLock.Lock()
	defer pdfLock.Unlock()
	if pdfPool == nil {
		pool, err := webassembly.Init(webassembly.Config{MinIdle: 0, MaxIdle: 1, MaxTotal: 1, RuntimeConfig: wazero.NewRuntimeConfig().WithMemoryLimitPages(pdfMemory)})
		if err != nil {
			return Document{}, err
		}
		pdfPool = pool
	}
	type result struct {
		Document
		error
	}
	read, pool := make(chan result, 1), pdfPool
	go func() {
		d, err := pagesOf(ctx, pool, data)
		read <- result{d, err}
	}()
	select {
	case r := <-read:
		return r.Document, r.error
	case <-time.After(pdfTime + 15*time.Second): // stuck in a page
		pdfPool = nil
		go pool.Close()
		return Document{}, ErrBroken
	}
}

func pagesOf(ctx context.Context, pool pdfium.Pool, data []byte) (d Document, err error) {
	defer func() { // the reader ran out of memory, or met something that it cannot take
		if recover() != nil {
			d, err = Document{}, ErrBroken
		}
	}()
	reader, err := pool.GetInstance(30 * time.Second)
	if err != nil {
		return Document{}, err
	}
	defer reader.Close()
	end := time.Now().Add(pdfTime)

	file, err := reader.OpenDocument(&requests.OpenDocument{File: &data})
	if errors.Is(err, pdferrors.ErrPassword) || errors.Is(err, pdferrors.ErrSecurity) {
		return Document{}, ErrLocked
	} else if err != nil {
		return Document{}, ErrBroken
	}
	defer reader.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: file.Document})
	n, err := reader.FPDF_GetPageCount(&requests.FPDF_GetPageCount{Document: file.Document})
	if err != nil {
		return Document{}, ErrBroken
	}
	if n.PageCount > MaxPages {
		return Document{}, ErrTooBig
	}
	d = Document{Kind: PDF, Pages: n.PageCount}
	pages := make([][]line, n.PageCount)
	for i := range pages {
		if ctx.Err() != nil || time.Now().After(end) {
			return Document{}, ErrTooBig
		}
		page := requests.Page{ByIndex: &requests.PageByIndex{Document: file.Document, Index: i}}
		text, err := reader.GetPageTextStructured(&requests.GetPageTextStructured{Page: page, Mode: requests.GetPageTextStructuredModeRects, CollectFontInformation: true})
		if err != nil {
			return Document{}, ErrBroken
		}
		var runs []run
		for _, r := range text.Rects {
			x := run{left: r.PointPosition.Left, right: r.PointPosition.Right, top: r.PointPosition.Top, bottom: r.PointPosition.Bottom, text: r.Text}
			if r.FontInformation != nil {
				x.size = r.FontInformation.Size
			}
			runs = append(runs, x)
		}
		pages[i] = linesOf(runs)
	}
	repeated := margins(pages)
	usual := usualSize(pages)
	for i, lines := range pages {
		d.Passages = append(d.Passages, paragraphs(i+1, lines, repeated, usual)...)
	}
	return d, nil
}

// run is a piece of text on a page, whose points go up.
type run struct {
	left, right, top, bottom, size float64
	text                           string
}

type line struct{ run }

// linesOf puts the runs of a page in lines, in the order in which the file gives them.
func linesOf(runs []run) []line {
	var out []line
	for _, r := range runs {
		if strings.TrimSpace(r.text) == "" {
			continue
		}
		if n := len(out); n > 0 {
			l := &out[n-1]
			mid, high := (r.top+r.bottom)/2, math.Max(l.top-l.bottom, r.top-r.bottom)
			if mid < l.top && mid > l.bottom && r.left > l.left && r.left-l.right < 4*high {
				if r.left-l.right > 0.15*high && !strings.HasSuffix(l.text, " ") && !strings.HasPrefix(r.text, " ") {
					l.text += " "
				}
				l.text, l.right, l.top, l.bottom, l.size = l.text+r.text, r.right, math.Max(l.top, r.top), math.Min(l.bottom, r.bottom), math.Max(l.size, r.size)
				continue
			}
		}
		out = append(out, line{run: r})
	}
	return out
}

// bare leaves out the figures of a line, so that "Page 3 / 12" is the same on each page.
func bare(s string) string {
	return strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return -1
		}
		return r
	}, s)), " ")
}

// margins finds what is said again at the top or at the bottom of most pages.
func margins(pages [][]line) map[string]bool {
	seen := map[string]int{}
	for _, lines := range pages {
		here := map[string]bool{}
		for _, i := range edges(lines) {
			here[bare(lines[i].text)] = true
		}
		for s := range here {
			seen[s]++
		}
	}
	out := map[string]bool{}
	for s, n := range seen {
		out[s] = len(pages) >= 3 && n*2 > len(pages)
	}
	return out
}

// edges are the two highest and the two lowest lines of a page.
func edges(lines []line) []int {
	at := make([]int, len(lines))
	for i := range at {
		at[i] = i
	}
	sort.SliceStable(at, func(a, b int) bool { return lines[at[a]].top > lines[at[b]].top })
	if len(at) > 4 {
		at = append(at[:2:2], at[len(at)-2:]...)
	}
	return at
}

func usualSize(pages [][]line) float64 {
	count := map[float64]int{}
	for _, lines := range pages {
		for _, l := range lines {
			count[math.Round(l.size*2)/2] += len(l.text)
		}
	}
	best, most := 0.0, 0
	for size, n := range count {
		if n > most || n == most && size < best {
			best, most = size, n
		}
	}
	return best
}

// paragraphs joins the lines of a page: a paragraph ends where the space below a line is larger than
// usual, where the size of the letters changes, at a title, or where a line stops short after a full stop.
func paragraphs(page int, lines []line, repeated map[string]bool, usual float64) []Passage {
	edge := map[int]bool{}
	for _, i := range edges(lines) {
		edge[i] = repeated[bare(lines[i].text)]
	}
	var kept []line
	right, gaps := 0.0, []float64{}
	for i, l := range lines {
		if edge[i] {
			continue
		}
		if n := len(kept); n > 0 && kept[n-1].bottom > l.bottom {
			gaps = append(gaps, kept[n-1].bottom-l.bottom)
		}
		kept, right = append(kept, l), math.Max(right, l.right)
	}
	step := 0.0 // between the lines of a paragraph
	for _, g := range gaps {
		if g >= 0.9*usual && (step == 0 || g < step) {
			step = g
		}
	}
	var out []Passage
	for i, l := range kept {
		text := strings.TrimSpace(l.text)
		title := titled(text) || usual > 0 && l.size > usual*1.15 && len(text) <= 160
		if i > 0 && len(out) > 0 {
			p, last := kept[i-1], &out[len(out)-1]
			gap := p.bottom - l.bottom
			apart := gap < 0 || gap > step*1.25 || math.Abs(p.size-l.size) > 0.1*math.Max(p.size, l.size) || titled(text) ||
				last.Title && !(title && l.size > usual*1.15) || p.right < right-0.25*(right-p.left) && strings.ContainsAny(last.Text[len(last.Text)-1:], ".!?:;")
			if !apart {
				if strings.HasSuffix(last.Text, "\ufffe") || strings.HasSuffix(last.Text, "\u00ad") {
					last.Text = strings.TrimRight(last.Text, "\ufffe\u00ad") + text
				} else {
					last.Text += " " + text
				}
				continue
			}
		}
		out = append(out, Passage{Page: page, Text: text, Title: title})
	}
	return out
}
