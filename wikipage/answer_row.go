package wikipage

import (
	"path"
	"slices"
	"strings"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// AnswerRow is a row of the sheet on the screen. Its shape is declared in
// answer_row.glimmer.go.
type AnswerRow struct {
	*core.BaseWidget
	sheet   *AnswerSheet
	id      int
	filling bool // the fields change because the row does
	sources *data.Strings
	listed  []sheetSource
	narrow  bool
}

func newAnswerRow(s *AnswerSheet) *AnswerRow {
	r := &AnswerRow{BaseWidget: core.NewBaseWidget("wiki-answer-row"), sheet: s, sources: data.NewStrings()}
	r.SetSelf(r)
	r.Build()
	core.FindByID(r, "wiki-row-sources").(*inputs.Container).SetSource(data.NewStringsRows(r.sources), func() (core.Widget, func(data.Row)) {
		src := newAnswerSource(r)
		return src, func(row data.Row) { src.show(rowIndex(row)) }
	})
	return r
}

func (r *AnswerRow) find(id string) core.Widget { return core.FindByID(r, id) }

func (r *AnswerRow) input(id string) *inputs.TextInput { return r.find(id).(*inputs.TextInput) }

func (r *AnswerRow) job() *answerJob { return r.sheet.job(r.id) }

func (r *AnswerRow) show(id int) {
	r.id = id
	r.sheet.shown[id] = r
	if j := r.job(); j != nil {
		r.sync(j)
	}
}

func (r *AnswerRow) sync(j *answerJob) {
	r.filling = true
	defer func() { r.filling = false }()
	for id, text := range map[string]string{"wiki-row-question": j.Question, "wiki-row-how": j.Instructions, "wiki-row-answer": j.Answer} {
		if in := r.input(id); in.Text() != text {
			in.SetText(text)
		}
	}
	busy := j.waiting || j.running
	run := r.find("wiki-row-run").(*inputs.Button)
	run.SetText("Answer")
	if j.Asked != nil {
		run.SetText("Answer again")
	}
	run.SetEnabled(!busy && strings.TrimSpace(j.Question) != "" && r.sheet.view.options != nil && r.sheet.view.options.Answers)
	state := ""
	switch {
	case j.running:
		state = "Writing an answer…"
	case j.waiting:
		state = "Waiting for its turn…"
	case j.err != nil:
		state = "No answer: " + plain(j.err)
	case j.stale() && j.Asked != nil:
		state = "The question or its sources changed since this was written."
	case j.Asked != nil && j.Answer == "":
		state = "The pages do not say."
	}
	setText(r, "wiki-row-state", state, "")
	setText(r, "wiki-row-parts", partsText(j.sheetRow), "")
	if !slices.Equal(j.Sources, r.listed) {
		r.listed = slices.Clone(j.Sources)
		list := make([]string, len(r.listed))
		for i := range list {
			list[i] = itoa(i)
		}
		r.sources.SetAll(list)
	}
	r.find("wiki-row-from-title").Base().SetVisible(len(j.Sources) > 0)
}

// partsText says which of a row's questions have an answer.
func partsText(j sheetRow) string {
	open := j.open()
	if len(j.Parts) == 0 {
		return ""
	}
	lines := []string{"Not answered:"}
	if !j.OnlyOpen {
		lines[0] = itoa(len(open)) + " of " + itoa(len(j.Parts)) + " questions are not answered"
		for _, p := range j.Parts {
			mark := "Answered: "
			if !p.Answered {
				mark = "Not answered: "
			}
			lines = append(lines, mark+p.Question)
		}
		return strings.Join(lines, "\n")
	}
	for _, q := range open {
		lines = append(lines, "- "+q)
	}
	return strings.Join(lines, "\n")
}

// Layout implements core.Widget: in a narrow window the parts are below each other.
func (r *AnswerRow) Layout(b render.Rect) {
	r.arrange(b.W)
	r.BaseWidget.Layout(b)
}

// Measure implements core.Widget.
func (r *AnswerRow) Measure(c render.Constraints) render.Size {
	r.arrange(c.MaxW)
	return r.BaseWidget.Measure(c)
}

func (r *AnswerRow) arrange(w int) {
	if narrow := w > 0 && float64(w) < float64(core.BreakpointMd)*render.UIScale(); narrow != r.narrow {
		r.narrow = narrow
		space := theme.Active().Tokens.Space(theme.GapUnitLoose)
		row := r.find("wiki-row").(*inputs.Container)
		if narrow {
			row.SetLayout(layout.NewVerticalLayout(space))
		} else {
			row.SetLayout(layout.NewHorizontalLayout(space))
		}
		for id, share := range map[string]int{"wiki-row-asks": 2, "wiki-row-says": 3, "wiki-row-from": 2} {
			if narrow {
				share = 1
			}
			r.find(id).Base().SetStretch(share, 0)
		}
	}
}

func (r *AnswerRow) typed(text string) {
	j := r.job()
	if r.filling || j == nil {
		return
	}
	if rows := pastedRows(text); rows != nil && strings.TrimSpace(j.Question) == "" && len(text) > len(j.Question)+1 {
		more := make([]sheetRow, len(rows)-1)
		for i, q := range rows[1:] {
			more[i].Question = q
		}
		j.Question = rows[0]
		s := r.sheet
		s.run(append([]*answerJob{j}, s.insert(slices.Index(s.jobs, j)+1, more...)...)...)
		return
	}
	j.Question = text
	r.edited(j)
}

func (r *AnswerRow) instructed(text string) {
	if j := r.job(); !r.filling && j != nil {
		j.Instructions = text
		r.edited(j)
	}
}

func (r *AnswerRow) rewritten(text string) {
	if j := r.job(); !r.filling && j != nil {
		j.Answer = text
		r.edited(j)
	}
}

func (r *AnswerRow) edited(j *answerJob) {
	r.sheet.changed()
	r.sync(j)
}

func (r *AnswerRow) run() {
	if j := r.job(); j != nil {
		r.sheet.run(j)
	}
}

func (r *AnswerRow) insert() {
	s := r.sheet
	j := s.insert(slices.Index(s.jobs, r.job())+1, sheetRow{})[0]
	if below := s.shown[j.id]; below != nil {
		s.view.page.focus(below.input("wiki-row-question"))
	}
}

func (r *AnswerRow) remove() { r.sheet.remove(r.id) }

// AnswerSource is a page a row's answer could rest on. Its shape is declared in
// answer_source.glimmer.go.
type AnswerSource struct {
	*core.BaseWidget
	row *AnswerRow
	at  int
}

func newAnswerSource(r *AnswerRow) *AnswerSource {
	s := &AnswerSource{BaseWidget: core.NewBaseWidget("wiki-answer-source"), row: r}
	s.SetSelf(s)
	s.Build()
	// A checkbox stretches by itself, and the designer leaves out a stretch of nothing.
	core.FindByID(s, "wiki-source-use").Base().SetStretch(0, 0)
	return s
}

func (s *AnswerSource) source() *sheetSource {
	if j := s.row.job(); j != nil && s.at >= 0 && s.at < len(j.Sources) {
		return &j.Sources[s.at]
	}
	return nil
}

func (s *AnswerSource) show(at int) {
	s.at = at
	src := s.source()
	if src == nil {
		return
	}
	use := core.FindByID(s, "wiki-source-use").(*inputs.Checkbox)
	use.SetChecked(!src.Out)
	use.SetVisible(src.Path != "")
	title := core.FindByID(s, "wiki-source-title").(*inputs.Link)
	title.SetText(src.Title)
	title.SetStrikethrough(src.Out)
	core.FindByID(s, "wiki-source-cited").Base().SetVisible(src.Cited)
}

func (s *AnswerSource) toggled() {
	if src := s.source(); src != nil {
		src.Out = !core.FindByID(s, "wiki-source-use").(*inputs.Checkbox).Checked()
		s.row.edited(s.row.job())
	}
}

func (s *AnswerSource) open() {
	if src := s.source(); src != nil && src.Path != "" {
		s.row.sheet.view.open(path.Clean(src.Path), src.Anchor)
	}
}
