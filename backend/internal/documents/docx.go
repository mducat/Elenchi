package documents

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"regexp"
	"strings"
)

// titleStyle is the name of the styles that Word gives to titles, in English and in French.
var titleStyle = regexp.MustCompile(`(?i)^(heading|titre|title)\s*\d*$`)

// readDOCX reads the paragraphs of a Word file, those of its tables too. The pages are not in the file:
// Word makes them when it shows it.
func readDOCX(data []byte) (Document, error) {
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return Document{}, ErrBroken
	}
	body, err := part(z, "word/document.xml")
	if err != nil {
		return Document{}, err
	}
	names := map[string]string{} // of the styles, by id
	if b, err := part(z, "word/styles.xml"); err == nil {
		var s struct {
			Style []struct {
				ID   string `xml:"styleId,attr"`
				Name struct {
					Val string `xml:"val,attr"`
				} `xml:"name"`
			} `xml:"style"`
		}
		if xml.Unmarshal(b, &s) == nil {
			for _, x := range s.Style {
				names[x.ID] = x.Name.Val
			}
		}
	}
	d, dec := Document{Kind: DOCX}, xml.NewDecoder(bytes.NewReader(body))
	var text []*strings.Builder // of the paragraphs in progress: a text box puts one in another
	var style string
	deleted, inText := 0, false
	for {
		t, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return Document{}, ErrBroken
		}
		switch t := t.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "p":
				text, style = append(text, &strings.Builder{}), ""
			case "pStyle":
				for _, a := range t.Attr {
					if a.Name.Local == "val" {
						style = a.Value
					}
				}
			case "Fallback": // says again what comes before it
				if err := dec.Skip(); err != nil {
					return Document{}, ErrBroken
				}
			case "del", "moveFrom":
				deleted++
			case "t":
				inText = true
			case "tab", "br", "cr":
				if len(text) > 0 {
					text[len(text)-1].WriteByte(' ')
				}
			case "noBreakHyphen":
				if len(text) > 0 {
					text[len(text)-1].WriteByte('-')
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "p":
				if len(text) > 0 {
					said := strings.TrimSpace(text[len(text)-1].String())
					text = text[:len(text)-1]
					d.Passages = append(d.Passages, Passage{Text: said, Title: titleStyle.MatchString(style) || titleStyle.MatchString(names[style]) || titled(said)})
				}
			case "del", "moveFrom":
				deleted--
			case "t":
				inText = false
			}
		case xml.CharData:
			if inText && deleted == 0 && len(text) > 0 {
				text[len(text)-1].Write(t)
			}
		}
	}
	return d, nil
}

// part reads one file of an archive, without trusting the size that the archive says.
func part(z *zip.Reader, name string) ([]byte, error) {
	f, err := z.Open(name)
	if err != nil {
		return nil, ErrBroken
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxUnzipped+1))
	if err != nil {
		return nil, ErrBroken
	}
	if len(b) > maxUnzipped {
		return nil, ErrTooBig
	}
	return b, nil
}
