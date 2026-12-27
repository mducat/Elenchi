package documents

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"io"
	"strings"

	"github.com/xuri/excelize/v2"
)

func readCSV(data []byte) (Document, error) {
	text, err := decode(data)
	if err != nil {
		return Document{}, err
	}
	r := csv.NewReader(strings.NewReader(text))
	r.Comma, r.FieldsPerRecord, r.LazyQuotes = separator(text), -1, true
	s := Sheet{}
	for {
		record, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return Document{}, ErrBroken
		}
		row := make([]Cell, len(record))
		for i, c := range record {
			row[i] = Cell{Shown: cell(c)}
		}
		if err := s.add(row); err != nil {
			return Document{}, err
		}
	}
	if s.Columns == 0 {
		return Document{}, ErrNoText
	}
	return Document{Kind: CSV, Sheets: []Sheet{s}}, nil
}

func cell(s string) string { return cut(strings.TrimSpace(clean(s)), maxCell) }

func (s *Sheet) add(row []Cell) error {
	for len(row) > 0 && row[len(row)-1].Shown == "" {
		row = row[:len(row)-1]
	}
	if len(row) > MaxColumns || len(s.Rows) >= MaxRows {
		return ErrTooBig
	}
	s.Rows, s.Columns = append(s.Rows, row), max(s.Columns, len(row))
	return nil
}

// separator finds what comes between cells: the one that cuts the first lines most evenly.
func separator(text string) rune {
	lines := strings.SplitN(text, "\n", 11)
	if len(lines) > 10 {
		lines = lines[:10]
	}
	best, most := ',', 0
	for _, sep := range []rune{';', '\t', ',', '|'} {
		least := -1
		for _, l := range lines {
			if strings.TrimSpace(l) != "" {
				if n := strings.Count(l, string(sep)); least < 0 || n < least {
					least = n
				}
			}
		}
		if least > most {
			best, most = sep, least
		}
	}
	return best
}

func readXLSX(ctx context.Context, data []byte) (Document, error) {
	f, err := excelize.OpenReader(bytes.NewReader(data), excelize.Options{UnzipSizeLimit: maxUnzipped, UnzipXMLSizeLimit: 16 << 20})
	if err != nil {
		if errors.Is(err, excelize.ErrWorkbookFileFormat) || !strings.Contains(err.Error(), "unzip size") {
			return Document{}, ErrBroken
		}
		return Document{}, ErrTooBig
	}
	defer f.Close()
	d, left := Document{Kind: XLSX}, MaxRows
	names := f.GetSheetList()
	if len(names) > MaxSheets {
		return Document{}, ErrTooBig
	}
	for _, name := range names {
		if shown, err := f.GetSheetVisible(name); err == nil && !shown { // whoever adds the file may not know that it is there
			continue
		}
		s := Sheet{Name: name}
		values, err := rows(ctx, f, name, left, true)
		if errors.Is(err, errNotCells) { // a chart
			continue
		} else if err != nil {
			return Document{}, err
		}
		shown, err := rows(ctx, f, name, left, false)
		if err != nil {
			return Document{}, err
		}
		for i, line := range shown {
			row := make([]Cell, len(line))
			for j, c := range line {
				row[j] = Cell{Shown: cell(c)}
				if i < len(values) && j < len(values[i]) && values[i][j] != c {
					row[j].Value = cell(values[i][j])
				}
			}
			if err := s.add(row); err != nil {
				return Document{}, err
			}
		}
		if s.Columns > 0 {
			d.Sheets, left = append(d.Sheets, s), left-len(s.Rows)
		}
	}
	return d, nil
}

var errNotCells = errors.New("not a sheet of cells")

func rows(ctx context.Context, f *excelize.File, sheet string, most int, raw bool) ([][]string, error) {
	it, err := f.Rows(sheet)
	if err != nil {
		var not excelize.ErrSheetNotExist
		if errors.As(err, &not) || strings.Contains(err.Error(), "not a worksheet") {
			return nil, errNotCells
		}
		return nil, ErrBroken
	}
	defer it.Close()
	var out [][]string
	last := 0
	for it.Next() {
		if ctx.Err() != nil {
			return nil, ErrTooBig
		}
		row, err := it.Columns(excelize.Options{RawCellValue: raw})
		if err != nil {
			return nil, ErrBroken
		}
		if out = append(out, row); len(row) > 0 {
			last = len(out)
		}
		if last > most || len(out) > 1<<20 {
			return nil, ErrTooBig
		}
	}
	return out[:last], nil
}
