package wikipage

import (
	"bytes"
	"encoding/csv"
	"slices"
	"strings"
)

// sheetRow is one question of an answer sheet with its answer.
type sheetRow struct {
	Question     string `json:"q"`
	Instructions string `json:"how,omitempty"` // for this row, beside the sheet's
	Answer       string `json:"a,omitempty"`   // the model's, or what the person made of it
	// Sources are the pages the answer could rest on, one each.
	Sources []sheetSource `json:"src,omitempty"`
	// Parts are the questions within the question, when there are several. From a file
	// only those without an answer are known, and OnlyOpen says so.
	Parts    []sheetPart `json:"parts,omitempty"`
	OnlyOpen bool        `json:"onlyOpen,omitempty"`
	// Asked is what the answer was asked with, nil before there was one.
	Asked *sheetAsked `json:"asked,omitempty"`
}

type sheetSource struct {
	Title  string `json:"t"`
	Path   string `json:"p,omitempty"` // FS path, "" for a title from a file
	Anchor string `json:"h,omitempty"`
	Cited  bool   `json:"c,omitempty"`
	Out    bool   `json:"x,omitempty"` // left out of the next answer
}

type sheetPart struct {
	Question string `json:"q"`
	Answered bool   `json:"ok,omitempty"`
}

type sheetAsked struct {
	Question     string   `json:"q"`
	Instructions string   `json:"how,omitempty"`
	Style        string   `json:"style,omitempty"`
	Out          []string `json:"x,omitempty"`
}

// ask is what the row would be asked with now.
func (r *sheetRow) ask(style string) sheetAsked {
	a := sheetAsked{Question: strings.TrimSpace(r.Question), Instructions: strings.TrimSpace(r.Instructions), Style: style}
	for _, s := range r.Sources {
		if s.Out && s.Path != "" {
			a.Out = append(a.Out, s.Path)
		}
	}
	return a
}

// stale reports whether the answer is to something else than what the row says now. The
// sheet's style is not looked at: a new one is applied to all rows at once.
func (r *sheetRow) stale() bool {
	if strings.TrimSpace(r.Question) == "" {
		return false
	}
	if r.Asked == nil {
		return r.Answer == ""
	}
	now := r.ask(r.Asked.Style)
	return now.Question != r.Asked.Question || now.Instructions != r.Asked.Instructions || !slices.Equal(now.Out, r.Asked.Out)
}

// open are the questions of the row the pages do not answer.
func (r *sheetRow) open() []string {
	var out []string
	for _, p := range r.Parts {
		if !p.Answered {
			out = append(out, p.Question)
		}
	}
	return out
}

// The columns of a file.
const (
	colQuestion = "Original Input"
	colRowHow   = "Instructions"
	colAnswer   = "Output"
	colSources  = "Input Sources"
	colCited    = "Cited Sources"
	colOpen     = "Unanswered Questions"
	colStyle    = "Sheet Instructions"
)

var sheetColumns = []string{colQuestion, colRowHow, colAnswer, colSources, colCited, colOpen, colStyle}

// readSheet reads the questions of a CSV file: the first column, below a header or not, or
// all that writeSheet wrote. A file with fewer of its columns is read by its header.
//
// **Ensures:** a cell may hold line breaks and commas when it is quoted. Rows without a
// question are left out.
func readSheet(data []byte, comma rune) ([]sheetRow, error) {
	r := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(data, []byte(string(rune(0xFEFF))))))
	r.Comma, r.FieldsPerRecord, r.LazyQuotes = comma, -1, true
	records, err := r.ReadAll()
	if err != nil {
		return nil, err
	}
	at := map[string]int{colQuestion: 0}
	if len(records) > 0 {
		switch first := strings.ToLower(strings.TrimSpace(records[0][0])); first {
		case strings.ToLower(colQuestion):
			for i, name := range records[0] {
				for _, col := range sheetColumns {
					if strings.EqualFold(strings.TrimSpace(name), col) {
						at[col] = i
					}
				}
			}
			records = records[1:]
		case "question", "questions":
			records = records[1:]
		}
	}
	var rows []sheetRow
	for _, rec := range records {
		cell := func(col string) string {
			if i, ok := at[col]; ok && i < len(rec) {
				return strings.TrimSpace(rec[i])
			}
			return ""
		}
		row := sheetRow{Question: cell(colQuestion), Instructions: cell(colRowHow), Answer: cell(colAnswer)}
		if row.Question == "" {
			continue
		}
		cited := readSources(cell(colCited))
		row.Sources = readSources(cell(colSources))
		for _, c := range cited {
			i := slices.IndexFunc(row.Sources, func(s sheetSource) bool { return s.Path == c.Path && s.Title == c.Title })
			if i < 0 {
				row.Sources = append(row.Sources, c)
				i = len(row.Sources) - 1
			}
			row.Sources[i].Cited = true
		}
		for _, q := range strings.Split(cell(colOpen), " | ") {
			if q = strings.TrimSpace(q); q != "" {
				row.Parts, row.OnlyOpen = append(row.Parts, sheetPart{Question: q}), true
			}
		}
		if row.Answer != "" || row.OnlyOpen {
			a := row.ask(cell(colStyle))
			row.Asked = &a
		}
		rows = append(rows, row)
	}
	return rows, nil
}

// writeSheet is the rows as a CSV file. link is the address of a source.
func writeSheet(rows []sheetRow, link func(sheetSource) string) []byte {
	var b bytes.Buffer
	b.WriteString(string(rune(0xFEFF))) // else Excel takes it for something other than UTF-8
	w := csv.NewWriter(&b)
	_ = w.Write(sheetColumns) // a Buffer takes everything
	for _, r := range rows {
		var in, cited []string
		for _, s := range r.Sources {
			one := strings.ReplaceAll(s.Title, ";", ",") + "||" + strings.TrimPrefix(s.Path, "/") + "||" + strings.ReplaceAll(link(s), ";", "%3B")
			one = strings.TrimRight(one, "|")
			if s.Cited {
				cited = append(cited, one)
			}
			if !s.Out {
				in = append(in, one)
			}
		}
		style := ""
		if r.Asked != nil {
			style = r.Asked.Style
		}
		_ = w.Write([]string{asText(r.Question), asText(r.Instructions), asText(r.Answer), asText(strings.Join(in, "; ")), asText(strings.Join(cited, "; ")), asText(strings.Join(r.open(), " | ")), asText(style)})
	}
	w.Flush()
	return b.Bytes()
}

// asText keeps a spreadsheet from running a cell as a formula: the cell starts with a
// space then, which readSheet drops.
func asText(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return " " + s
	}
	return s
}

func readSources(cell string) []sheetSource {
	var out []sheetSource
	for _, one := range strings.Split(cell, ";") {
		f := strings.SplitN(one, "||", 3)
		s := sheetSource{Title: strings.TrimSpace(f[0])}
		if s.Title == "" {
			continue
		}
		if len(f) > 1 {
			if p := strings.TrimSpace(f[1]); p != "" {
				s.Path = "/" + strings.TrimPrefix(p, "/")
			}
		}
		if !slices.ContainsFunc(out, func(o sheetSource) bool { return o.Path == s.Path && o.Title == s.Title }) {
			out = append(out, s)
		}
	}
	return out
}

// pastedRows are the questions of a text pasted into a question's field: the first column
// of cells copied from a spreadsheet, or lines. nil when it is one question.
func pastedRows(text string) []string {
	if !strings.Contains(strings.TrimSpace(text), "\n") {
		return nil
	}
	rows, err := readSheet([]byte(text), '\t')
	if err != nil || len(rows) < 2 {
		return nil
	}
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = r.Question
	}
	return out
}
