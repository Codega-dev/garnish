package wikipage

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"example.com/garnish/wikipage/wikifake"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
)

const problemsPage = `package views

type Problems struct{}

func (problems *Problems) Build() {
	problems_note := inputs.NewLabel("problems-note", "")
	problems.AddChild(problems_note)
	problems_list := inputs.NewTree("problems-list")
	problems_list.HideRoot = true
	problems.AddChild(problems_list)
}

const ProblemsBindings = ` + "`" + `{"Title": "What is wrong",
  "Lists": [{"Target": "problems-list", "Handler": "wiki.problems", "Args": [{"Name": "draft", "Param": "draft"}]}],
  "Records": [{"List": "problems-list", "Fields": [{"Target": "problems-note", "Column": "note"}]}],
  "Wires": [{"SenderID": "problems-list", "Signal": "RowClicked", "Command": "open", "Args": [{"Name": "href", "Column": "href"}]}]}` + "`" + `
`

// servedProblems is a wiki whose plugin serves the page, for a host that takes it.
func servedProblems(source string) setup {
	return setup{
		srv: func(s *wikifake.Server) {
			s.Views = []map[string]string{{"kind": "problems", "source": source}}
			s.Answer = func(op string, req map[string]any) (int, any, bool) {
				rows := []any{map[string]any{"key": "a", "label": "About us", "record": map[string]any{"href": "/about.md"}}}
				return http.StatusOK, map[string]any{"note": fmt.Sprintf("One in <%v>", req["draft"]), "rows": rows}, op == "problems"
			}
		},
	}
}

func (r *rig) servedOpen() bool {
	return r.isOpen("wiki-served-dialog")
}

func (r *rig) servedNote() string {
	return core.FindByID(r.p.servedPage.view, "problems-note").(*inputs.Label).Text
}

func TestServedPages_TheDialogIsThePluginsOwn(t *testing.T) {
	r := open(t, servedProblems(problemsPage))
	r.showing("/_index.md")
	r.menu("Problems in the wiki…")
	list := func() *inputs.Tree { return core.FindByID(r.p.servedPage.view, "problems-list").(*inputs.Tree) }
	r.until("the answer", func() bool { return r.servedOpen() && r.servedNote() == "One in <>" })
	if title := r.p.dialog("wiki-served-dialog").Title; title != "What is wrong" {
		t.Errorf("the dialog is %q", title)
	}
	r.row(list(), "About us")
	r.showing("/about.md")
	if r.servedOpen() {
		t.Error("the list covers the page it led to")
	}
	r.p.OpenProblems()
	r.until("the dialog", r.servedOpen)
	r.p.closeReviews()
	if r.servedOpen() {
		t.Error("the list of one draft stays for another")
	}
}

// A page that is not there is told of where it would be, and can be asked for again.
func TestServedPages_AMissingPage(t *testing.T) {
	for want, s := range map[string]setup{
		"cannot show":   servedProblems("package views"),
		"does not have": servedProblems(""),
	} {
		r := open(t, s)
		r.showing("/_index.md")
		r.p.OpenProblems()
		r.until("the dialog", r.servedOpen)
		said, _ := core.FindByID(r.p.servedPage.view, "served-missing").(*inputs.EmptyState)
		if said == nil || !strings.Contains(said.Title, want) {
			t.Fatalf("said %+v, want %q", said, want)
		}
		r.srv.With(func() { r.srv.Views = []map[string]string{{"kind": "problems", "source": problemsPage}} })
		r.press("served-missing-action")
		r.until("the page", func() bool { return !r.p.servedPage.view.Missing() && r.servedNote() == "One in <>" })
		if !r.servedOpen() || r.p.dialog("wiki-served-dialog").Title != "What is wrong" {
			t.Error("the page is not in the dialog")
		}
		r.p.closeServed()
		r.srv.With(func() { r.srv.Views = nil })
		r.p.OpenProblems()
		r.until("the dialog without it", func() bool { return r.servedOpen() && r.p.servedPage.view.Missing() })
		r.press("served-missing-close")
		if r.servedOpen() {
			t.Error("it cannot be closed")
		}
	}
}

// The words of a failure are those of the rest of the wiki.
func TestServedPages_AFailure(t *testing.T) {
	s := servedProblems(strings.Replace(problemsPage, `"Column": "note"`, `"Column": "error"`, 1))
	serve := s.srv
	s.srv = func(srv *wikifake.Server) {
		serve(srv)
		srv.Answer = func(op string, _ map[string]any) (int, any, bool) {
			return http.StatusForbidden, "not authorized to invoke wiki.problems", op == "problems"
		}
	}
	r := open(t, s)
	r.showing("/_index.md")
	r.p.OpenProblems()
	r.until("the failure", func() bool { return r.servedOpen() && r.servedNote() != "" })
	contains(t, "note", r.servedNote(), "the server does not allow it")
}

const historyPage = `package views

type PageHistory struct{}

func (pageHistory *PageHistory) Build() {
	past_list := inputs.NewTree("past-list")
	past_list.HideRoot = true
	pageHistory.AddChild(past_list)
	past_changes := inputs.NewContainer("past-changes")
	pageHistory.AddChild(past_changes)
	past_open := inputs.NewButton("past-open", "Open")
	pageHistory.AddChild(past_open)
	past_pdf := inputs.NewButton("past-pdf", "PDF")
	pageHistory.AddChild(past_pdf)
	past_restore := inputs.NewButton("past-restore", "Restore")
	pageHistory.AddChild(past_restore)
}

const PageHistoryBindings = ` + "`" + `{"Title": "What {title} was", "Width": "lg",
  "Lists": [{"Target": "past-list", "Handler": "wiki.history", "Args": [{"Name": "path", "Param": "path"}, {"Name": "draft", "Param": "draft"}, {"Name": "rows", "Value": true}]}],
  "Slots": [{"Target": "past-changes", "Name": "comparison", "Args": [
    {"Name": "version", "Widget": "past-list", "Column": "version"}, {"Name": "before", "Widget": "past-list", "Column": "before"}, {"Name": "lines", "Widget": "past-list", "Column": "lines"}]}],
  "Wires": [
    {"SenderID": "past-open", "Signal": "Clicked", "Command": "open_version", "Args": [{"Name": "version", "Widget": "past-list", "Column": "version"}, {"Name": "date", "Widget": "past-list", "Column": "date"}]},
    {"SenderID": "past-pdf", "Signal": "Clicked", "Command": "save_pdf", "Args": [{"Name": "name", "Widget": "past-list", "Column": "pdf"}]},
    {"SenderID": "past-restore", "Signal": "Clicked", "Command": "restore", "Args": [{"Name": "version", "Widget": "past-list", "Column": "version"}, {"Name": "date", "Widget": "past-list", "Column": "date"}],
      "Confirm": {"Title": "Put it back?", "Body": {"Widget": "past-list", "Column": "date"}, "OK": "Yes"}}]}` + "`" + `
`

func TestServedPages_TheHistoryOfThePageInFront(t *testing.T) {
	saved := map[string]string{}
	var asked map[string]any
	r := open(t, setup{
		opts: Options{SaveFile: func(name string, data []byte, done func(error)) { saved[name] = string(data); done(nil) }},
		srv: func(s *wikifake.Server) {
			longPast(s)
			s.Views = []map[string]string{{"kind": "page_history", "source": historyPage}}
			was, now := s.Keep(oldSetup), s.Keep(s.Pages[""]["guides/setup.md"])
			s.Answer = func(op string, req map[string]any) (int, any, bool) {
				if op != "history" {
					return 0, nil, false
				}
				asked = req
				return http.StatusOK, map[string]any{"rows": []any{
					map[string]any{"key": "abc", "label": "now", "record": map[string]any{"version": now, "before": was, "lines": "@@ -5 +5 @@"}},
					map[string]any{"key": "def", "label": "then", "record": map[string]any{"version": was, "date": "on Friday", "pdf": "then.pdf"}},
				}}, true
			}
		}})
	r.p.openPath("/guides/setup.md", "")
	r.showing("/guides/setup.md")
	r.p.openHistory()
	in := func(id string) core.Widget { return core.FindByID(r.p.servedPage.view, id) }
	r.until("the versions", func() bool { return r.servedOpen() && len(in("past-list").(*inputs.Tree).VisibleNodes()) == 2 })
	if d := r.p.dialog("wiki-served-dialog"); d.Title != "What Setup guide was" || d.MaxWidthVariant != dialogs.DialogMaxWidthLG {
		t.Errorf("the dialog is %q, %v wide", d.Title, d.MaxWidthVariant)
	}
	if asked["path"] != "guides/setup.md" || asked["draft"] != "" {
		t.Errorf("asked for %v", asked)
	}
	pick := func(row string) { r.row(in("past-list").(*inputs.Tree), row); r.frame() }
	press := func(id string) { r.Helper(); in(id).(*inputs.Button).TriggerClick(); r.frame() }

	pick("now")
	r.until("the changes marked in the text", func() bool {
		ed, _ := in("wiki-served-comparison").(*editors.Editor)
		return ed != nil && !strings.Contains(ed.Source(), "@@") && strings.Contains(ed.Source(), "the shed")
	})
	pick("then")
	press("past-open")
	r.until("the old page", func() bool { return r.p.lookup("wiki-version-page") != nil })
	contains(t, "banner", r.widget("wiki-version-note").(*inputs.Notice).BodyText(), "as it was on on Friday")
	r.press("wiki-version-back")
	if !r.servedOpen() || r.isOpen("wiki-version-dialog") {
		t.Fatal("Back does not lead to the history")
	}
	press("past-pdf")
	r.until("the PDF", func() bool { return saved["then.pdf"] == "%PDF kept" })
	press("past-restore")
	contains(t, "question", r.text("wiki-ask-body"), "on Friday")
	r.press("wiki-ask-ok")
	r.until("the new draft", func() bool { return r.p.ref == "restored" })
	if r.servedOpen() {
		t.Error("the history is still open")
	}
}
