package mail

import (
	"archive/zip"
	"encoding/xml"
	"io"
	"path"
	"slices"
	"strconv"
	"strings"
)

// Office files are .zip files with XML inside: Word (.docx), Excel (.xlsx),
// PowerPoint (.pptx) and the OpenDocument ones (.odt, .ods, .odp). Their
// text is read; layout, pictures and formulas are not. The old binary
// formats (.doc, .xls, .ppt) are not read.

var officeExt = map[string]bool{".docx": true, ".xlsx": true, ".pptx": true, ".odt": true, ".ods": true, ".odp": true}

// maxSlides, maxSheets: how much of a presentation or a workbook is read.
const (
	maxSlides = 40
	maxSheets = 5
	maxCells  = 5000
)

// officeText is the text of an office file, or ok=false when zr isn't one.
func officeText(zr *zip.Reader) (text string, ok bool) {
	files := map[string]*zip.File{}
	for _, f := range zr.File {
		files[f.Name] = f
	}
	switch {
	case files["word/document.xml"] != nil:
		return xmlText(files["word/document.xml"]), true
	case files["content.xml"] != nil && files["mimetype"] != nil:
		return xmlText(files["content.xml"]), true
	case files["ppt/presentation.xml"] != nil:
		var names []string
		for name := range files {
			if strings.HasPrefix(name, "ppt/slides/slide") && strings.HasSuffix(name, ".xml") {
				names = append(names, name)
			}
		}
		// slide2 before slide10.
		slices.SortFunc(names, func(a, b string) int {
			if len(a) != len(b) {
				return len(a) - len(b)
			}
			return strings.Compare(a, b)
		})
		var parts []string
		for _, name := range names[:min(len(names), maxSlides)] {
			if t := xmlText(files[name]); t != "" {
				parts = append(parts, t)
			}
		}
		return strings.Join(parts, "\n\n"), true
	case files["xl/workbook.xml"] != nil:
		return sheetText(files), true
	}
	return "", false
}

func open(f *zip.File) io.ReadCloser {
	if f == nil {
		return nil
	}
	rc, err := f.Open()
	if err != nil {
		return nil
	}
	return struct {
		io.Reader
		io.Closer
	}{io.LimitReader(rc, maxUnpacked), rc}
}

// xmlText reads the words out of a document's XML: every paragraph, table
// row and heading on its own line, the cells of a row with a tab between.
func xmlText(f *zip.File) string {
	rc := open(f)
	if rc == nil {
		return ""
	}
	defer func() { _ = rc.Close() }()
	var b strings.Builder
	dec := xml.NewDecoder(rc)
	dec.Strict = false
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.CharData:
			b.Write(t)
		case xml.StartElement:
			switch t.Name.Local {
			case "tab":
				b.WriteByte('\t')
			case "br", "line-break":
				b.WriteByte('\n')
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "p", "h", "tr", "table-row":
				b.WriteByte('\n')
			case "tc", "table-cell":
				b.WriteByte('\t')
			}
		}
	}
	return clean(b.String())
}

// sheetText reads a workbook's first sheets: one line per row, the cells
// with a tab between. Formulas give the value Excel last worked out.
func sheetText(files map[string]*zip.File) string {
	// Texts are kept once for the whole workbook; a cell holds a number
	// into that list.
	var shared []string
	if rc := open(files["xl/sharedStrings.xml"]); rc != nil {
		dec := xml.NewDecoder(rc)
		dec.Strict = false
		var cur strings.Builder
		in := false
		for {
			tok, err := dec.Token()
			if err != nil {
				break
			}
			switch t := tok.(type) {
			case xml.StartElement:
				switch t.Name.Local {
				case "si":
					cur.Reset()
				case "t":
					in = true
				case "rPh": // how a word is read aloud (Japanese): not text
					_ = dec.Skip()
				}
			case xml.CharData:
				if in {
					cur.Write(t)
				}
			case xml.EndElement:
				switch t.Name.Local {
				case "t":
					in = false
				case "si":
					shared = append(shared, cur.String())
				}
			}
		}
		_ = rc.Close()
	}
	var names []string
	for name := range files {
		if path.Dir(name) == "xl/worksheets" && strings.HasSuffix(name, ".xml") {
			names = append(names, name)
		}
	}
	slices.SortFunc(names, func(a, b string) int {
		if len(a) != len(b) {
			return len(a) - len(b)
		}
		return strings.Compare(a, b)
	})
	var out strings.Builder
	cells := 0
	for _, name := range names[:min(len(names), maxSheets)] {
		rc := open(files[name])
		if rc == nil {
			continue
		}
		dec := xml.NewDecoder(rc)
		dec.Strict = false
		var row []string
		var val strings.Builder
		kind, inVal := "", false
		for cells < maxCells {
			tok, err := dec.Token()
			if err != nil {
				break
			}
			switch t := tok.(type) {
			case xml.StartElement:
				switch t.Name.Local {
				case "row":
					row = row[:0]
				case "c":
					kind = ""
					for _, a := range t.Attr {
						if a.Name.Local == "t" {
							kind = a.Value
						}
					}
					val.Reset()
				case "v", "t":
					inVal = true
				case "f":
					_ = dec.Skip()
				}
			case xml.CharData:
				if inVal {
					val.Write(t)
				}
			case xml.EndElement:
				switch t.Name.Local {
				case "v", "t":
					inVal = false
				case "c":
					v := strings.TrimSpace(val.String())
					if kind == "s" {
						if i, err := strconv.Atoi(v); err == nil && i >= 0 && i < len(shared) {
							v = shared[i]
						} else {
							v = ""
						}
					}
					if v != "" {
						row = append(row, strings.Join(strings.Fields(v), " "))
						cells++
					}
				case "row":
					if len(row) > 0 {
						out.WriteString(strings.Join(row, "\t"))
						out.WriteByte('\n')
					}
				}
			}
		}
		_ = rc.Close()
		out.WriteByte('\n')
	}
	return clean(out.String())
}
