package files

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	maxUnpacked = 200 << 20 // a small file can unpack into a very large one
	maxColumns  = 500
)

var errExcel = errors.New("not a whole Excel file; open it in Excel and save it again as .xlsx, or as CSV")

// workbook reads the few parts of an .xlsx file that hold a table.
type workbook struct {
	parts map[string]*zip.File
	room  int64
	cells int
	text  int // characters in every cell read so far, blank ones too
	words []string
	dates []bool     // for each cell style, whether its numbers are days
	spans []dateSpan // and how much of the date its format shows
	zeros []int      // and how many digits it always shows, as 007 does
	first time.Time
}

func fromExcel(raw []byte) (File, error) {
	z, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return File{}, errExcel
	}
	w := workbook{parts: map[string]*zip.File{}, room: maxUnpacked, first: time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)}
	for _, f := range z.File {
		w.parts[strings.TrimPrefix(f.Name, "/")] = f
	}
	if w.parts["xl/workbook.xml"] == nil {
		return File{}, other("a packed file, but not an Excel one; unpack it first, or save a spreadsheet as .xlsx or CSV")
	}
	sheets, err := w.sheets()
	if err != nil {
		return File{}, err
	}
	var kept File
	none := error(other("an Excel file with nothing in it"))
	more := false
	for _, s := range sheets {
		rows, err := w.rows(s)
		if err != nil {
			return File{}, err
		}
		if len(rows) == 0 {
			continue
		}
		if kept.Docs != nil {
			more = true
			continue
		}
		f, err := register(rows, sha256.Sum256(raw))
		if errors.Is(err, ErrOther) {
			none, more = err, true
			continue
		}
		if err != nil {
			return File{}, err
		}
		kept = f
	}
	if kept.Docs == nil {
		return File{}, none
	}
	if more {
		kept.Note += " Only the first sheet with known headings was read."
	}
	return kept, nil
}

// each reads one part and gives every start, end and piece of text. A part that is not there is empty.
func (w *workbook) each(name string, see func(xml.Token) error) error {
	f := w.parts[name]
	if f == nil {
		return nil
	}
	in, err := f.Open()
	if err != nil {
		return errExcel
	}
	defer in.Close()
	limit := &io.LimitedReader{R: in, N: w.room + 1}
	d := xml.NewDecoder(limit)
	for n := 0; ; n++ {
		t, err := d.Token()
		if limit.N <= 0 || n > 20*maxParts {
			return errors.New("over 200 MB once unpacked; split it into smaller files")
		}
		if errors.Is(err, io.EOF) {
			w.room = limit.N - 1
			return nil
		}
		if err != nil {
			return errExcel
		}
		if err := see(t); err != nil {
			return err
		}
	}
}

func attr(e xml.StartElement, name string) string {
	for _, a := range e.Attr {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

var quietDate = regexp.MustCompile(`"[^"]*"|\[[^\]]*\]|\\.`)

func (w *workbook) sheets() ([]string, error) {
	var ids, out []string
	targets := map[string]string{}
	err := w.each("xl/workbook.xml", func(t xml.Token) error {
		if e, ok := t.(xml.StartElement); ok {
			switch e.Name.Local {
			case "workbookPr":
				if v := attr(e, "date1904"); v == "1" || v == "true" {
					w.first = time.Date(1904, 1, 1, 0, 0, 0, 0, time.UTC)
				}
			case "sheet":
				for _, a := range e.Attr {
					if a.Name.Local == "id" { // sheetId has its own name
						ids = append(ids, a.Value)
					}
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	err = w.each("xl/_rels/workbook.xml.rels", func(t xml.Token) error {
		if e, ok := t.(xml.StartElement); ok && e.Name.Local == "Relationship" {
			to := attr(e, "Target")
			if !strings.HasPrefix(to, "/") {
				to = path.Join("xl", to)
			}
			targets[attr(e, "Id")] = strings.TrimPrefix(to, "/")
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		if to := targets[id]; strings.HasPrefix(to, "xl/worksheets/") {
			out = append(out, to)
		}
	}
	if err := w.shared(); err != nil {
		return nil, err
	}
	return out, w.styles()
}

// shared reads the list of texts that cells point into.
func (w *workbook) shared() error {
	var b strings.Builder
	text, sound := false, false
	return w.each("xl/sharedStrings.xml", func(t xml.Token) error {
		switch t := t.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "si":
				b.Reset()
			case "t":
				text = true
			case "rPh": // how to say it, not what it says
				sound = true
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "si":
				if w.words = append(w.words, b.String()); len(w.words) > maxParts {
					return errParts
				}
			case "t":
				text = false
			case "rPh":
				sound = false
			}
		case xml.CharData:
			if text && !sound {
				b.Write(t)
			}
		}
		return nil
	})
}

// dateSpan is how much of a date a format shows. A vial often prints only a
// month and a year ("Dec-26"), and Excel then stores the first day of that
// month: a day nobody wrote down.
type dateSpan uint8

const (
	dateFull  dateSpan = iota // the day, or a time of day, which it also prints
	dateMonth                 // month and year only, as mmm-yy does
	dateYear                  // year only
)

// spanOf reads a format code, its quoted and bracketed parts already gone, as
// the amount of the date it shows.
func spanOf(code string) dateSpan {
	switch {
	case strings.Contains(code, "d"):
		return dateFull
	case strings.Contains(code, "m"):
		return dateMonth
	default:
		return dateYear
	}
}

// builtinSpan says how much of a date an Excel built-in format shows. Format 17
// is mmm-yy, the one a month-and-year vial gets. The locale-specific ones, 27 to
// 36 and 50 to 58, are left at the full date: some print a day, and some, such as
// 27 in Simplified Chinese, only a year and a month, which the table cannot tell
// apart, so a day they do not show is read as the first of the month.
func builtinSpan(id int) dateSpan {
	if id == 17 {
		return dateMonth
	}
	return dateFull
}

func (w *workbook) styles() error {
	own, span, pad, cells := map[int]bool{}, map[int]dateSpan{}, map[int]int{}, false
	return w.each("xl/styles.xml", func(t xml.Token) error {
		switch t := t.(type) {
		case xml.StartElement:
			id, _ := strconv.Atoi(attr(t, "numFmtId"))
			switch {
			case t.Name.Local == "numFmt":
				code := strings.ToLower(quietDate.ReplaceAllString(attr(t, "formatCode"), ""))
				own[id] = strings.ContainsAny(code, "yd")
				span[id] = spanOf(code)
				if f := attr(t, "formatCode"); strings.Trim(f, "0") == "" && len(f) <= 40 {
					pad[id] = len(f)
				}
			case t.Name.Local == "cellXfs":
				cells = true
			case cells && t.Name.Local == "xf":
				w.zeros = append(w.zeros, pad[id])
				custom, known := own[id]
				w.dates = append(w.dates, known && custom || !known && (id >= 14 && id <= 17 || id == 22 || id >= 27 && id <= 36 || id >= 50 && id <= 58))
				if custom {
					w.spans = append(w.spans, span[id])
				} else {
					w.spans = append(w.spans, builtinSpan(id))
				}
			}
		case xml.EndElement:
			if t.Name.Local == "cellXfs" {
				cells = false
			}
		}
		return nil
	})
}

func (w *workbook) rows(sheet string) (out []row, err error) {
	var now row
	var value strings.Builder
	var used []bool // the columns this row has filled
	kind, style, col, inside, sound, sum, said := "", 0, 0, false, false, false, false
	err = w.each(sheet, func(t xml.Token) error {
		switch t := t.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "row":
				line := now.line + 1
				if n, err := strconv.Atoi(attr(t, "r")); err == nil && n > 0 {
					line = n
				}
				if line <= now.line {
					return fmt.Errorf("damaged: row %d comes twice or out of order; open it in Excel and save it again", line)
				}
				now, col, used = row{line: line}, 0, used[:0]
			case "c":
				kind, style = attr(t, "t"), 0
				if n, err := strconv.Atoi(attr(t, "s")); err == nil {
					style = n
				}
				if n := column(attr(t, "r")); n >= 0 {
					col = n
				}
				value.Reset()
				sum, said = false, false
			case "f":
				sum = true
			case "v", "t":
				inside, said = true, true
			case "rPh":
				sound = true
			}
		case xml.CharData:
			if inside && !sound {
				value.Write(t)
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "v", "t":
				inside = false
			case "rPh":
				sound = false
			case "c":
				s, ok := w.show(kind, style, value.String())
				// One long text can stand in many cells, so its length counts each time, before anything reads it through.
				if tooLong(s) {
					return longCell(now.line)
				}
				if w.text += len(s); w.text > maxText {
					return errText
				}
				if col < maxColumns {
					for len(used) <= col {
						used = append(used, false)
					}
					if used[col] {
						return fmt.Errorf("damaged: row %d holds one cell twice; open it in Excel and save it again", now.line)
					}
					used[col] = true
				}
				why := ""
				if sum && s == "" && !(said && kind == "str") { // an answer that is empty text is a real one
					why = "missing the answer to a formula in cell %s; open it in Excel, save it again and use the new file"
				} else if !ok {
					why = "damaged: cell %s points to a text that is not there; open it in Excel and save it again"
				}
				if why != "" {
					if now.lost == nil {
						now.lost = map[int]string{}
					}
					now.lost[col], s = why, "?"
				}
				if strings.TrimSpace(s) != "" {
					if col >= maxColumns {
						return errors.New("over 500 columns wide; keep one row for each person or dose")
					}
					for len(now.cells) <= col {
						now.cells = append(now.cells, "")
						if w.cells++; w.cells > maxParts {
							return errParts
						}
					}
					now.cells[col] = s
				}
				col++
			case "row":
				if len(now.cells) > 0 {
					out = append(out, now)
				}
			}
		}
		return nil
	})
	return out, err
}

// column reads the letters of a cell's place, such as AB12.
func column(place string) int {
	n := 0
	for _, c := range place {
		if c < 'A' || c > 'Z' || n > maxColumns {
			break
		}
		n = n*26 + int(c-'A') + 1
	}
	return n - 1
}

// show gives a cell as a person sees it, or false when it points to nothing.
func (w *workbook) show(kind string, style int, v string) (string, bool) {
	switch kind {
	case "s":
		n, err := strconv.Atoi(v)
		if err == nil && n >= 0 && n < len(w.words) {
			return w.words[n], true
		}
		return "", v == ""
	case "", "n":
		return w.number(style, v), true
	}
	return v, true
}

func (w *workbook) number(style int, v string) string {
	n, err := strconv.ParseFloat(v, 64)
	switch {
	case err != nil:
		return v
	case style >= 0 && style < len(w.dates) && w.dates[style] && (n >= 1 || n >= 0 && w.first.Year() == 1904) && n < 3_000_000:
		if w.first.Year() == 1899 && n < 60 {
			n++ // Excel counts a 29 February 1900 that never was
		}
		day, part := math.Modf(n)
		at := w.first.AddDate(0, 0, int(day)).Add(time.Duration(min(math.Round(part*86400), 86399)) * time.Second) // rounding never reaches the next day
		if at.Hour()+at.Minute()+at.Second() != 0 {
			return at.Format(time.DateTime)
		}
		// A format with no day keeps none: the number behind "Dec-26" is the
		// first of the month, and the vial is good to the end of it.
		switch w.spans[style] {
		case dateMonth:
			return at.Format("2006-01")
		case dateYear:
			return at.Format("2006")
		}
		return at.Format(time.DateOnly)
	case n == float64(int64(n)) && n < 1e15 && n > -1e15:
		s := strconv.FormatInt(int64(n), 10)
		if n >= 0 && style >= 0 && style < len(w.zeros) {
			s = strings.Repeat("0", max(0, w.zeros[style]-len(s))) + s
		}
		return s
	}
	return v
}
