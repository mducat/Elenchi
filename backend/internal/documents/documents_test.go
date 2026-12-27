package documents

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
)

func read(t *testing.T, file string) Document {
	t.Helper()
	b, err := os.ReadFile("testdata/" + file)
	if err != nil {
		t.Fatal(err)
	}
	d, err := Read(context.Background(), file, b)
	if err != nil {
		t.Fatalf("%s: %v", file, err)
	}
	return d
}

func find(t *testing.T, d Document, text string) Passage {
	t.Helper()
	for _, p := range d.Passages {
		if strings.Contains(p.Text, text) {
			return p
		}
	}
	t.Fatalf("%q is not in %+v", text, d.Passages)
	return Passage{}
}

func TestPDF(t *testing.T) {
	d := read(t, "statutes.pdf")
	p := find(t, d, "scrutin secret")
	if d.Kind != PDF || d.Pages != 3 || p.Page != 2 || p.Number != 3 || p.Heading != "Article 14. Composition du conseil" {
		t.Errorf("%d pages, %+v", d.Pages, p)
	}
	if !strings.HasPrefix(p.Text, "Les administrateurs sont élus") || !strings.HasSuffix(p.Text, "de l’année en cours.") {
		t.Errorf("a paragraph of several lines is one passage: %q", p.Text)
	}
	for _, p := range d.Passages {
		if strings.Contains(p.Text, "sur 3") {
			t.Errorf("the foot of a page is no passage: %+v", p)
		}
	}
	if len(d.Passages) != 9 {
		t.Errorf("%d passages: %+v", len(d.Passages), d.Passages)
	}
}

func TestDOCX(t *testing.T) {
	d := read(t, "rules.docx")
	if p := find(t, d, "chaque mois"); p.Text != "Le bureau se réunit chaque mois." || p.Page != 0 || p.Number != 4 || p.Heading != "Le bureau" {
		t.Errorf("%+v", p)
	}
	find(t, d, "Un quart") // in a table
}

func TestXLSX(t *testing.T) {
	d := read(t, "meetings.xlsx")
	if len(d.Sheets) != 1 || d.Sheets[0].Name != "Assemblées" {
		t.Fatalf("a hidden sheet is left out: %+v", d.Sheets)
	}
	s := d.Sheets[0]
	if s.Columns != 4 || len(s.Rows) != 6 || s.Rows[5][1].Shown != "1" {
		t.Fatalf("empty rows keep their place: %+v", s)
	}
	if a, b := s.Rows[2][0], s.Rows[2][3]; a.Shown != "2024-06-01" || b.Shown != "20.0%" || !strings.HasPrefix(b.Value, "0.1995") {
		t.Errorf("a cell has what it shows and its value: %+v %+v", a, b)
	}
}

func TestCSV(t *testing.T) {
	for name, in := range map[string]string{"semicolons": "nom;part\nÉlodie;1,5\n", "Windows": "nom;part\n\xc9lodie;1,5\n", "commas": "nom,part\nÉlodie,\"1,5\"\n", "tabs": "nom\tpart\nÉlodie\t1,5\n"} {
		d, err := Read(context.Background(), "a.CSV", []byte(in))
		if err != nil || len(d.Sheets) != 1 || len(d.Sheets[0].Rows) != 2 || d.Sheets[0].Rows[1][0].Shown != "Élodie" || d.Sheets[0].Rows[1][1].Shown != "1,5" {
			t.Errorf("%s: %+v, %v", name, d.Sheets, err)
		}
	}
}

func TestText(t *testing.T) {
	d, err := Read(context.Background(), "notes.md", []byte("# Le conseil\n\nIl compte\ndouze membres.\n\n\nArticle 2\n\nRien."))
	if err != nil || len(d.Passages) != 4 || d.Passages[1].Text != "Il compte douze membres." || d.Passages[1].Heading != "Le conseil" || d.Passages[3].Heading != "Article 2" {
		t.Errorf("%+v, %v", d.Passages, err)
	}
	long := strings.Repeat("mot ", 3000)
	if d, _ := Read(context.Background(), "a.txt", []byte(long)); len(d.Passages) != 3 || d.Passages[2].Number != 3 {
		t.Errorf("a long passage is cut: %d", len(d.Passages))
	}
}

func TestRefused(t *testing.T) {
	scan, _ := os.ReadFile("testdata/scan.pdf")
	locked, _ := os.ReadFile("testdata/locked.pdf")
	for _, c := range []struct {
		name string
		data []byte
		want error
	}{
		{"scan.pdf", scan, ErrNoText}, {"locked.pdf", locked, ErrLocked}, {"a.pdf", []byte("hello"), ErrBroken}, {"a.pdf", []byte("%PDF-1.7 nothing"), ErrBroken},
		{"a.docx", []byte("PK\x03\x04 no"), ErrBroken}, {"a.xlsx", []byte("PK\x03\x04 no"), ErrBroken}, {"a.xlsx", []byte("\xd0\xcf\x11\xe0"), ErrLocked},
		{"a.exe", []byte("MZ"), ErrKind}, {"a.xlsm", []byte("PK\x03\x04"), ErrKind}, {"a.txt", nil, ErrNoText}, {"a.csv", nil, ErrNoText}, {"a.txt", []byte("a\x00b"), ErrBroken},
		{"a.txt", make([]byte, MaxBytes+1), ErrTooBig}, {"a.csv", []byte(strings.Repeat("a\n", MaxRows+1)), ErrTooBig},
	} {
		if _, err := Read(context.Background(), c.name, c.data); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", c.name, err, c.want)
		}
	}
}

func TestRange(t *testing.T) {
	for in, want := range map[string]string{"b2": "B2", "C7:B2": "B2:C7", "$AA$10": "AA10", "A1:A1": "A1"} {
		if r, ok := ParseRange(in); !ok || r.String() != want {
			t.Errorf("%s: %s", in, r)
		}
	}
	for _, in := range []string{"", "2", "B0", "B", "A1:"} {
		if _, ok := ParseRange(in); ok {
			t.Errorf("%q is no range", in)
		}
	}
}
