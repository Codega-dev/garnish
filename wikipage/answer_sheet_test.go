package wikipage

import (
	"slices"
	"strings"
	"testing"
	"time"

	"example.com/garnish/wikipage/wikifake"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

func answering(s *wikifake.Server) {
	setupAnswer(s)
	s.Search.Answers["Who, and when?"] = map[string]any{
		"confidence": "partial", "text": "Ada does.",
		"parts": []any{map[string]any{"question": "Who?", "answered": true}, map[string]any{"question": "When?", "answered": false}},
		"sources": []any{
			map[string]any{"path": "guides/tools.md", "title": "Tools", "sections": []any{map[string]any{}}},
			map[string]any{"path": "about.md", "title": "About us", "cited": true, "sections": []any{map[string]any{"title": "People", "anchor": "people"}}},
			map[string]any{"path": "about.md", "title": "About us", "sections": []any{map[string]any{}}},
		}}
}

func (r *rig) sheet() *AnswerSheet { return r.p.search.sheet }

// row0 is the widget of a row of the sheet.
func (r *rig) row0(i int) *AnswerRow {
	r.Helper()
	r.frame()
	s := r.sheet()
	if i >= len(s.jobs) || s.shown[s.jobs[i].id] == nil {
		r.Fatalf("the sheet has %d rows", len(s.jobs))
	}
	return s.shown[s.jobs[i].id]
}

func (r *rig) answered() {
	r.Helper()
	r.until("the answers", func() bool {
		return !slices.ContainsFunc(r.sheet().jobs, func(j *answerJob) bool { return j.waiting || j.running })
	})
	r.frame()
}

func (r *rig) openSheet() {
	r.Helper()
	r.p.OpenAnswers()
	r.until("the sheet", func() bool { return r.sheet().IsVisible() && len(r.sheet().jobs) > 0 })
}

// Pasted questions become rows, each is answered with what it rests on, a page can be
// left out of the next answer, and the sheet is there again the next time.
func TestAnswerSheet(t *testing.T) {
	h := history(t, "")
	r := open(t, setup{opts: solo(), srv: answering})
	r.p.OpenSearch("")
	r.until("the search", func() bool { return r.visible("wiki-search-served") })
	r.p.search.openSheet()
	r.until("the sheet", func() bool { return r.sheet().IsVisible() })
	r.frame()
	if h.url != "#/?view=answers" || r.visible("wiki-search-served") || !r.visible("wiki-sheet-head") {
		t.Errorf("the sheet is not alone, at %q", h.url)
	}
	r.row0(0).input("wiki-row-question").SetText("What comes first?\nWho, and when?\nNobody knows?\n")
	r.answered()
	var got []string
	for i := range r.sheet().jobs {
		row := r.row0(i)
		got = append(got, row.input("wiki-row-question").Text()+" "+row.input("wiki-row-answer").Text())
	}
	if want := []string{"What comes first? The setup comes first.", "Who, and when? Ada does.", "Nobody knows? "}; !slices.Equal(got, want) {
		t.Errorf("rows %q, want %q", got, want)
	}
	contains(t, "third", core.FindByID(r.row0(2), "wiki-row-state").(*inputs.Label).Text, "do not say")
	row := r.row0(1)
	contains(t, "parts", core.FindByID(row, "wiki-row-parts").(*inputs.Label).Text, "1 of 2", "\nAnswered: Who?", "Not answered: When?")
	if src := r.sheet().jobs[1].Sources; len(src) != 2 || src[0].Title != "About us" || !src[0].Cited || src[0].Anchor != "people" {
		t.Errorf("sources %+v", src)
	}
	req := r.srv.Requests("search.answer")[0].Body
	if req["split"] != true {
		t.Errorf("asked %v", req)
	}

	// Without a page, and with instructions of its own.
	r.tapIn(core.FindByID(row, "wiki-answer-source"), "wiki-source-use")
	row.input("wiki-row-how").SetText("In one word.")
	contains(t, "row", core.FindByID(row, "wiki-row-state").(*inputs.Label).Text, "changed since")
	r.tapIn(row, "wiki-row-run")
	r.answered()
	reqs := r.srv.Requests("search.answer")
	last := reqs[len(reqs)-1].Body
	if ex, _ := last["exclude"].([]any); len(ex) != 1 || ex[0] != "about.md" || last["instructions"] != "In one word." {
		t.Errorf("asked again with %v", last)
	}

	r.until("the sheet to be kept", func() bool { return strings.Contains(r.p.remembered().Get(r.sheet().key()), "In one word.") })
	r.p.search.connected()
	r.openSheet()
	if len(r.sheet().jobs) != 3 || r.row0(0).input("wiki-row-answer").Text() == "" {
		t.Errorf("%d rows came back", len(r.sheet().jobs))
	}
	r.press("wiki-sheet-back")
	r.until("the search again", func() bool { return r.visible("wiki-search-served") })
	if !r.p.SearchShown() || r.sheet().IsVisible() {
		t.Error("the button does not lead back to the search")
	}
}

// Six questions are out at a time, stopping keeps the others, and a row that went away
// takes no answer.
func TestAnswerSheet_Many(t *testing.T) {
	free := make(chan struct{})
	r := open(t, setup{srv: func(s *wikifake.Server) {
		answering(s)
		s.Hold = func(op string, _ map[string]any) {
			if op == "search.answer" {
				<-free
			}
		}
	}})
	r.openSheet()
	r.row0(0).input("wiki-row-question").SetText(strings.Repeat("What comes first?\n", 10))
	r.until("six questions", func() bool { return len(r.srv.Requests("search.answer")) == sheetAtOnce })
	r.quiet(50 * time.Millisecond)
	contains(t, "progress", r.text("wiki-sheet-progress"), "Answering 1 of 10")
	r.sheet().remove(r.sheet().jobs[0].id)
	r.until("the seventh", func() bool { return len(r.srv.Requests("search.answer")) == sheetAtOnce+1 })
	r.press("wiki-sheet-stop")
	close(free)
	r.answered()
	n := 0
	for _, j := range r.sheet().jobs {
		if j.Answer != "" {
			n++
		}
	}
	if got := len(r.srv.Requests("search.answer")); got != sheetAtOnce+1 || n != sheetAtOnce || r.visible("wiki-sheet-state") {
		t.Errorf("%d asked, %d answered, state %q", got, n, r.text("wiki-sheet-progress"))
	}
}

// Other instructions for all rows are offered to those that were answered before.
func TestAnswerSheet_Style(t *testing.T) {
	r := open(t, setup{srv: answering})
	r.openSheet()
	r.row0(0).input("wiki-row-question").SetText("What comes first?")
	r.frame()
	r.tapIn(r.row0(0), "wiki-row-run")
	r.answered()
	r.press("wiki-sheet-how")
	in := r.sheet().input("wiki-sheet-style-text")
	if in.Text() != "Answer in short sentences." || r.widget("wiki-sheet-style-apply").(*inputs.Button).Enabled {
		t.Errorf("the usual instructions are %q", in.Text())
	}
	contains(t, "rules", r.text("wiki-sheet-style-rules"), "only what the passages say")
	in.SetText(strings.Repeat("a", 4001))
	if r.widget("wiki-sheet-style-apply").(*inputs.Button).Enabled {
		t.Error("too long a text can be applied")
	}
	in.SetText("Rhyme.")
	r.press("wiki-sheet-style-apply")
	contains(t, "state", r.text("wiki-sheet-progress"), "other instructions")
	r.press("wiki-sheet-again")
	r.answered()
	reqs := r.srv.Requests("search.answer")
	if len(reqs) != 2 || reqs[1].Body["style"] != "Rhyme." || r.visible("wiki-sheet-again") {
		t.Errorf("%d asked, the last with %v", len(reqs), reqs[len(reqs)-1].Body["style"])
	}
}

// A file's answered rows are not asked again, and what is saved is what was opened.
func TestAnswerSheet_Files(t *testing.T) {
	var saved []byte
	r := open(t, setup{srv: answering, opts: Options{SaveFile: func(name string, data []byte, done func(error)) {
		saved = data
		done(nil)
	}}})
	r.openSheet()
	rows, err := readSheet([]byte("Original Input,Output\nWhat comes first?,\nWho?,Bob.\n"), ',')
	if err != nil {
		t.Fatal(err)
	}
	r.sheet().fill(rows, false)
	r.answered()
	if n := len(r.srv.Requests("search.answer")); n != 1 || len(r.sheet().jobs) != 2 {
		t.Errorf("%d asked, %d rows", n, len(r.sheet().jobs))
	}
	r.press("wiki-sheet-download")
	contains(t, "file", string(saved), "What comes first?,,The setup comes first.", "Who?,,Bob.", "Setup guide||guides/setup.md")
	r.press("wiki-sheet-clear")
	r.press("wiki-ask-ok")
	if len(r.sheet().jobs) != 1 || r.sheet().jobs[0].Question != "" {
		t.Errorf("%d rows are left", len(r.sheet().jobs))
	}
}

// What was typed just before the repository changes is kept for the one it was typed in.
func TestAnswerSheet_KeptWhenTheRepositoryChanges(t *testing.T) {
	r := open(t, setup{srv: func(s *wikifake.Server) { answering(s); yard()(s) }})
	r.openSheet()
	r.row0(0).input("wiki-row-question").SetText("What comes first?")
	key := r.sheet().key()
	r.pickRepo("yard")
	r.until("the yard", func() bool { return r.p.Repo() == "yard" })
	contains(t, "kept", r.p.remembered().Get(key), "What comes first?")
	r.openSheet()
	if got := r.sheet().jobs[0].Question; got != "" {
		t.Errorf("the yard's sheet has %q", got)
	}
}
