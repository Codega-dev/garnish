package wikipage

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"time"

	"example.com/garnish/app/pickfile"
	"example.com/garnish/app/wikifs"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
)

// AnswerSheet has a model answer a list of questions from the pages, one row each: for a
// questionnaire somebody sent, or a check of what the wiki says. The questions come from a
// CSV file, from what is pasted, or are typed; answers can be corrected, and written to a
// file with what they rest on. Its shape is declared in answer_sheet.glimmer.go.
//
// The sheet is kept for the person on this device until they clear it.
//
// **invariant:** at most sheetAtOnce questions are with the server at a time.
//
// **invariant:** an answer goes to the row it was asked for, and only while nothing else
// was asked for that row: answerJob.try.
type AnswerSheet struct {
	*core.BaseWidget
	view *SearchView

	jobs    []*answerJob // in order
	rows    *data.Strings
	shown   map[int]*AnswerRow // the row's widget, by the job's id
	next    int
	style   string // for all rows, "" for the server's own
	scope   searchAsk
	offered []wikifs.Guide

	asked, done int    // since the sheet was last idle
	loaded      bool   // from the last time
	saving      string // the key it is kept under soon, "" with nothing to keep
}

// answerJob is a row with how its answer is doing.
type answerJob struct {
	sheetRow
	id, try          int
	waiting, running bool
	err              error
}

const (
	sheetAtOnce = 6
	// sheetSaveAfter is how long after a change the sheet is kept.
	sheetSaveAfter = time.Second
)

func newAnswerSheet() *AnswerSheet {
	s := &AnswerSheet{BaseWidget: core.NewBaseWidget("wiki-sheet"), rows: data.NewStrings(), shown: map[int]*AnswerRow{}}
	s.SetSelf(s)
	s.Build()
	core.FindByID(s, "wiki-sheet-rows").(*inputs.Container).SetSource(data.NewStringsRows(s.rows), func() (core.Widget, func(data.Row)) {
		r := newAnswerRow(s)
		return r, func(row data.Row) { r.show(rowIndex(row)) }
	})
	return s
}

func (s *AnswerSheet) find(id string) core.Widget { return core.FindByID(s, id) }

func (s *AnswerSheet) input(id string) *inputs.TextInput { return s.find(id).(*inputs.TextInput) }

func (s *AnswerSheet) job(id int) *answerJob {
	if i := slices.IndexFunc(s.jobs, func(j *answerJob) bool { return j.id == id }); i >= 0 {
		return s.jobs[i]
	}
	return nil
}

// OpenAnswers shows the sheet that answers a list of questions, in the place of the pages.
func (p *Page) OpenAnswers() {
	p.start()
	p.showSearchFor(searchAsk{sheet: true})
	p.give(p.searchAddress(p.search.ask))
}

// connected drops the sheet: another person, server or repository. What changed last is
// kept first, for those it belongs to.
func (s *AnswerSheet) connected() {
	s.keep()
	s.jobs, s.style, s.scope, s.loaded = nil, "", searchAsk{}, false
	s.rows.SetAll(nil)
	s.shown = map[int]*AnswerRow{}
	s.asked, s.done = 0, 0
	s.find("wiki-sheet-style").Base().SetVisible(false)
}

// open is run when the sheet comes to show.
func (s *AnswerSheet) open() {
	if !s.loaded {
		s.loaded = true
		s.restore()
	}
	if len(s.jobs) == 0 {
		s.insert(0, sheetRow{})
	}
	s.sync()
}

func (s *AnswerSheet) back() {
	v := s.view
	ask := v.ask
	ask.sheet = false
	v.changed(ask)
}

// insert puts rows before the row at i.
func (s *AnswerSheet) insert(i int, rows ...sheetRow) []*answerJob {
	var added []*answerJob
	for n, r := range rows {
		s.next++
		j := &answerJob{sheetRow: r, id: s.next}
		added = append(added, j)
		s.jobs = slices.Insert(s.jobs, i+n, j)
		s.rows.Insert(i+n, itoa(j.id))
	}
	s.changed()
	return added
}

// remove takes a row away. The sheet keeps one to type in.
func (s *AnswerSheet) remove(id int) {
	i := slices.IndexFunc(s.jobs, func(j *answerJob) bool { return j.id == id })
	if i < 0 {
		return
	}
	s.jobs[i].try++
	if s.jobs[i].waiting || s.jobs[i].running {
		s.asked--
	}
	s.jobs = slices.Delete(s.jobs, i, i+1)
	s.rows.Remove(i)
	delete(s.shown, id)
	if len(s.jobs) == 0 {
		s.insert(0, sheetRow{})
	}
	s.changed()
	s.pump()
}

func (s *AnswerSheet) add() {
	j := s.insert(len(s.jobs), sheetRow{})[0]
	s.sync()
	if r := s.shown[j.id]; r != nil {
		s.view.page.focus(r.input("wiki-row-question"))
	}
}

// run has the rows answered, those with a question, and those again that are waiting for
// an answer to something else.
func (s *AnswerSheet) run(jobs ...*answerJob) {
	if o := s.view.options; o == nil || !o.Answers {
		s.sync()
		return
	}
	if !slices.ContainsFunc(s.jobs, func(j *answerJob) bool { return j.waiting || j.running }) {
		s.asked, s.done = 0, 0
	}
	for _, j := range jobs {
		if strings.TrimSpace(j.Question) == "" {
			continue
		}
		if !j.waiting && !j.running {
			s.asked++
		}
		j.try++
		j.waiting, j.running, j.err = true, false, nil
	}
	s.pump()
}

// pump asks as many of the waiting rows as may be out.
func (s *AnswerSheet) pump() {
	out := 0
	for _, j := range s.jobs {
		if j.running {
			out++
		}
	}
	for _, j := range s.jobs {
		if out >= sheetAtOnce {
			break
		}
		if j.waiting {
			j.waiting, j.running = false, true
			s.send(j)
			out++
		}
	}
	s.sync()
}

func (s *AnswerSheet) send(j *answerJob) {
	w := s.view.page.wiki
	ask, try := j.ask(s.style), j.try
	sc := wikifs.SearchScope{Guides: s.scope.guides, Unlisted: s.scope.unlisted, Exclude: ask.Out}
	how := wikifs.AnswerStyle{Style: s.style, Instructions: ask.Instructions, Split: true}
	w.SearchAnswer(ask.Question, how, sc, func(a wikifs.Answer, err error) {
		if s.view.page.wiki != w || s.job(j.id) != j || j.try != try {
			return
		}
		j.running, j.err = false, err
		s.done++
		if err == nil {
			j.take(a, ask)
		}
		s.changed()
		s.pump()
	})
}

// take puts an answer into the row. The pages left out stay in its list, so that they can
// be let in again.
func (j *answerJob) take(a wikifs.Answer, asked sheetAsked) {
	var out []sheetSource
	for _, s := range j.Sources {
		if s.Out {
			s.Cited = false
			out = append(out, s)
		}
	}
	j.Answer, j.Asked, j.Sources, j.Parts, j.OnlyOpen = a.Text, &asked, nil, nil, false
	for _, src := range a.Sources {
		i := slices.IndexFunc(j.Sources, func(s sheetSource) bool { return s.Path == src.Path })
		if i < 0 {
			j.Sources = append(j.Sources, sheetSource{Title: src.Title, Path: src.Path})
			i = len(j.Sources) - 1
		}
		if s := &j.Sources[i]; src.Cited && !s.Cited {
			s.Cited = true
			if len(src.Sections) > 0 {
				s.Anchor = src.Sections[0].Anchor
			}
		}
	}
	slices.SortStableFunc(j.Sources, func(a, b sheetSource) int { return strings.Compare(first(b.Cited), first(a.Cited)) })
	j.Sources = append(j.Sources, out...)
	if len(a.Parts) > 1 {
		for _, p := range a.Parts {
			j.Parts = append(j.Parts, sheetPart{Question: p.Question, Answered: p.Answered})
		}
	}
}

func first(is bool) string {
	if is {
		return "1"
	}
	return ""
}

// stop drops the questions that are not with the server yet.
func (s *AnswerSheet) stop() {
	for _, j := range s.jobs {
		if j.waiting {
			j.waiting = false
			s.asked--
		}
	}
	s.sync()
}

// others are the rows answered with other instructions for all rows than there are now.
func (s *AnswerSheet) others() []*answerJob {
	var out []*answerJob
	for _, j := range s.jobs {
		if j.Asked != nil && j.Asked.Style != s.style && !j.waiting && !j.running {
			out = append(out, j)
		}
	}
	return out
}

func (s *AnswerSheet) again() { s.run(s.others()...) }

func (s *AnswerSheet) sync() {
	v := s.view
	if v == nil || v.options == nil {
		return
	}
	out := s.asked - s.done
	others := len(s.others())
	text := ""
	switch {
	case !v.options.Answers:
		text = "This wiki has no model to write answers, or you may not use it."
	case out > 0:
		text = "Answering " + itoa(min(s.done+1, s.asked)) + " of " + itoa(s.asked) + "…"
	case others > 0:
		text = itoa(others) + " answers were written with other instructions."
		if others == 1 {
			text = "One answer was written with other instructions."
		}
	}
	setText(s, "wiki-sheet-progress", text, "")
	s.find("wiki-sheet-state").Base().SetVisible(text != "")
	s.find("wiki-sheet-stop").Base().SetVisible(slices.ContainsFunc(s.jobs, func(j *answerJob) bool { return j.waiting }))
	s.find("wiki-sheet-again").Base().SetVisible(v.options.Answers && out <= 0 && others > 0)
	v.offerScope(s.find("wiki-sheet-scope").(*inputs.ComboBox), &s.offered, s.scope)
	for id, r := range s.shown {
		if j := s.job(id); j != nil && r.id == id {
			r.sync(j)
		}
	}
}

func (s *AnswerSheet) scopeChanged(picked []string) { s.scope = s.scope.within(picked) }

// The instructions for all rows.

func (s *AnswerSheet) toggleStyle() {
	box := s.find("wiki-sheet-style").Base()
	box.SetVisible(!box.IsVisible())
	if box.IsVisible() {
		o := s.view.options
		text := s.style
		if text == "" && o != nil {
			text = o.DefaultStyle
		}
		s.input("wiki-sheet-style-text").SetText(text)
		if o != nil && o.Rules != "" {
			setText(s, "wiki-sheet-style-rules", "These hold whatever is written above: "+strings.Join(strings.Fields(o.Rules), " "), "")
		}
		s.styleTyped()
	}
}

// typedStyle is the instructions as they are typed, "" for the server's own.
func (s *AnswerSheet) typedStyle() string {
	text := strings.TrimSpace(s.input("wiki-sheet-style-text").Text())
	if o := s.view.options; o != nil && text == strings.TrimSpace(o.DefaultStyle) {
		return ""
	}
	return text
}

func (s *AnswerSheet) styleTyped() {
	in, limit := s.input("wiki-sheet-style-text"), 0
	if s.view.options != nil {
		limit = s.view.options.MaxStyleBytes
	}
	over := len(s.typedStyle()) - limit
	if limit == 0 || over < 0 {
		over = 0
	}
	in.SetErrorText("")
	if over > 0 {
		in.SetErrorText("Too long by " + itoa(over) + " bytes")
	}
	in.SetError(over > 0)
	s.find("wiki-sheet-style-apply").(*inputs.Button).SetEnabled(over == 0 && s.typedStyle() != s.style)
	s.find("wiki-sheet-style-reset").(*inputs.Button).SetEnabled(s.typedStyle() != "")
}

func (s *AnswerSheet) applyStyle() {
	s.style = s.typedStyle()
	s.changed()
	s.styleTyped()
	s.sync()
}

func (s *AnswerSheet) resetStyle() {
	if o := s.view.options; o != nil {
		s.input("wiki-sheet-style-text").SetText(o.DefaultStyle)
	}
	s.styleTyped()
}

// Files.

const sheetTopic = "wiki-sheet"

func (s *AnswerSheet) upload() {
	p := s.view.page
	pickfile.Read(p, pickfile.Ask{Title: "Open a list of questions", Endings: []string{".csv"}, Most: maxUpload}, p.post, func(name string, content []byte, err error) {
		var rows []sheetRow
		if err == nil {
			rows, err = readSheet(content, ',')
		}
		switch {
		case err != nil:
			p.opts.Notify.Error(sheetTopic, name+" could not be read: "+err.Error())
		case len(rows) == 0:
			p.opts.Notify.Warning(sheetTopic, "There are no questions in "+name+".")
		case !slices.ContainsFunc(s.jobs, func(j *answerJob) bool { return j.Question != "" }):
			s.fill(rows, true)
		default:
			p.askFirst(question{title: "Add the questions?", body: name + " has " + itoa(len(rows)) + " rows. Add them below yours, or put them in their place?",
				ok: "Add", other: "Replace", onOK: func() { s.fill(rows, false) }, onOther: func() { s.fill(rows, true) }})
		}
	})
}

// fill adds rows, and has those without an answer answered.
func (s *AnswerSheet) fill(rows []sheetRow, instead bool) {
	if instead {
		s.empty()
	} else if n := len(s.jobs); n > 0 && s.jobs[n-1].Question == "" && s.jobs[n-1].Answer == "" {
		s.remove(s.jobs[n-1].id)
		if len(s.jobs) == 1 && s.jobs[0].Question == "" {
			s.empty()
		}
	}
	added := s.insert(len(s.jobs), rows...)
	s.run(slices.DeleteFunc(added, func(j *answerJob) bool { return j.Answer != "" || j.OnlyOpen })...)
}

func (s *AnswerSheet) empty() {
	for _, j := range s.jobs {
		j.try++
	}
	s.jobs, s.asked, s.done = nil, 0, 0
	s.rows.SetAll(nil)
	s.shown = map[int]*AnswerRow{}
}

func (s *AnswerSheet) clear() {
	s.view.page.askFirst(question{title: "Clear the sheet?", body: "All questions and answers go, also those that are not in a file yet.", ok: "Clear", onOK: func() {
		s.empty()
		s.insert(0, sheetRow{})
		s.sync()
	}})
}

func (s *AnswerSheet) download() {
	p := s.view.page
	var rows []sheetRow
	for _, j := range s.jobs {
		if j.Question != "" {
			rows = append(rows, j.sheetRow)
		}
	}
	if len(rows) == 0 {
		p.opts.Notify.Warning(sheetTopic, "There are no questions to save.")
		return
	}
	data := writeSheet(rows, func(src sheetSource) string {
		if src.Path == "" || p.opts.Routes == nil {
			return ""
		}
		return p.inRepo(address(p.opts.Routes.Prefix, "", src.Path, src.Anchor))
	})
	p.save("answers.csv", data, func(as string, err error) {
		if err != nil {
			p.opts.Notify.Error(sheetTopic, "The answers were not saved: "+err.Error())
			return
		}
		p.opts.Notify.Success(sheetTopic, "Saved "+as)
	})
}

// What is kept.

type keptSheet struct {
	Style string     `json:"style,omitempty"`
	Rows  []sheetRow `json:"rows"`
}

func (s *AnswerSheet) key() string {
	if id := s.view.page.bind.Viewer.ID; id != "" {
		key := "wiki-answers-" + id
		if repo := s.view.page.repos.name; repo != "" { // its sources are that repository's
			key += "-" + repo
		}
		return key
	}
	return ""
}

func (s *AnswerSheet) restore() {
	var kept keptSheet
	if key := s.key(); key == "" || json.Unmarshal([]byte(s.view.page.remembered().Get(key)), &kept) != nil {
		return
	}
	s.style = kept.Style
	s.insert(0, kept.Rows...)
}

// changed keeps the sheet, soon.
func (s *AnswerSheet) changed() {
	if s.saving != "" || s.view == nil || !s.loaded {
		return
	}
	if s.saving = s.key(); s.saving != "" {
		s.view.page.after(sheetSaveAfter, s.keep)
	}
}

// keep writes what changed to the device, if anything did.
func (s *AnswerSheet) keep() {
	key := s.saving
	if key == "" {
		return
	}
	s.saving = ""
	kept := keptSheet{Style: s.style}
	for _, j := range s.jobs {
		if j.Question != "" || j.Answer != "" {
			kept.Rows = append(kept.Rows, j.sheetRow)
		}
	}
	text := ""
	if len(kept.Rows) > 0 || kept.Style != "" {
		raw, _ := json.Marshal(kept) // strings and booleans
		text = string(raw)
	}
	if err := s.view.page.remembered().Set(key, text); err != nil {
		s.view.page.opts.Notify.Warning(sheetTopic, "The sheet is not kept for the next time, so save it as a file: "+err.Error())
	}
}

// rowIndex is what a row of a list of indexes stands for, -1 for none.
func rowIndex(row data.Row) int {
	i, err := strconv.Atoi(row.Label)
	if err != nil {
		return -1
	}
	return i
}
