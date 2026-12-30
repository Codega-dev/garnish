package wikipage

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"

	"example.com/garnish/app/servedpage"
	"example.com/garnish/app/wikifs"
	"example.com/garnish/wikipage/wikifake"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/dispatch"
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

const draftsPage = `package views

type DraftList struct{}

func (draftList *DraftList) Build() {
	listed_none := inputs.NewLabel("listed-none", "")
	draftList.AddChild(listed_none)
	listed_cards := inputs.NewContainer("listed-cards")
	draftList.AddChild(listed_cards)
	listed_card := inputs.NewContainer("listed-card")
	listed_cards.AddChild(listed_card)
	listed_name := inputs.NewButton("listed-name", "")
	listed_card.AddChild(listed_name)
	listed_discard := inputs.NewButton("listed-discard", "")
	listed_card.AddChild(listed_discard)
	listed_talk := inputs.NewContainer("listed-talk")
	listed_card.AddChild(listed_talk)
	listed_change := inputs.NewContainer("listed-change")
	listed_card.AddChild(listed_change)
}

const DraftListBindings = ` + "`" + `{
  "Lists": [{"Target": "listed-cards", "Card": "listed-card", "Handler": "wiki.drafts.list", "On": ["wiki.draft.changed"],
    "Args": [{"Name": "rows", "Value": true}, {"Name": "wanted", "Param": "draft"}]}],
  "Records": [{"List": "listed-cards", "Fields": [{"Target": "listed-none", "Column": "title"}]},
    {"List": "listed-cards", "Selected": true, "Fields": [{"Target": "listed-name", "Column": "label"}]}],
  "Slots": [{"Target": "listed-talk", "Name": "discussion", "Args": [{"Name": "draft", "FromKey": true}]},
    {"Target": "listed-change", "Name": "changed_file", "Args": [{"Name": "draft", "FromKey": true}, {"Name": "path", "Column": "path"}, {"Name": "status", "Value": "A"}]}],
  "Wires": [{"SenderID": "listed-name", "Signal": "Clicked", "Command": "open_page", "Args": [{"Name": "draft", "FromKey": true}, {"Name": "path", "Column": "path"}]},
    {"SenderID": "listed-discard", "Signal": "Clicked", "Command": "discard", "Args": [{"Name": "draft", "FromKey": true}]}]}` + "`" + `
`

// The list of drafts is the plugin's page: the address, the heading and what is done to a
// draft are the wiki's.
func TestServedPages_TheListOfDrafts(t *testing.T) {
	for _, channel := range []string{"wiki.draft.changed", "wiki.changed"} { // a plugin tells of drafts on either
		t.Run(channel, func(t *testing.T) {
			listOfDrafts(t, strings.Replace(draftsPage, "wiki.draft.changed", channel, 1))
		})
	}
}

func listOfDrafts(t *testing.T, page string) {
	var mu sync.Mutex
	var wanted []any
	s := setup{
		srv: func(s *wikifake.Server) {
			s.Views = []map[string]string{{"kind": "draft_list", "source": page}}
			s.Answer = func(op string, req map[string]any) (int, any, bool) {
				switch {
				case op == "drafts.list" && req["rows"] == true:
					mu.Lock()
					defer mu.Unlock()
					wanted = append(wanted, req["wanted"])
					return http.StatusOK, map[string]any{"title": fmt.Sprint("asked ", len(wanted)), "rows": []any{
						map[string]any{"key": "d1", "label": "Spring", "record": map[string]any{"path": "about.md"}}}}, true
				case op == "draft.comments":
					return http.StatusOK, map[string]any{"comments": []any{map[string]any{"author_name": "Ada", "text": "Well done"}}}, true
				}
				return 0, nil, false
			}
		},
	}
	r := open(t, s)
	r.showing("/_index.md")
	r.p.OpenDrafts()
	view := func() *servedpage.View { return r.p.servedList.view }
	name := func() *inputs.Button {
		if view() == nil {
			return nil
		}
		b, _ := core.FindByID(view(), "listed-name").(*inputs.Button)
		return b
	}
	r.until("the card", func() bool { return name() != nil && name().Text == "Spring" })
	if r.p.find("wiki-drafts-state").IsVisible() || !r.p.find("wiki-drafts-served").IsVisible() {
		t.Error("the state shows beside the list")
	}
	r.until("the discussion", func() bool { return len(r.p.servedList.talks) == 1 && len(r.p.servedList.talks[0].shown) == 1 })
	if core.FindByID(view(), "wiki-changed-file") == nil {
		t.Error("no change is drawn")
	}
	first := view()
	r.p.soonDrafts()
	r.until("the drafts after a change", func() bool { return core.FindByID(view(), "listed-none").(*inputs.Label).Text == "asked 2" })
	if view() != first {
		t.Error("the page was read again")
	}
	r.p.follow(place{drafts: true, ref: "d1"})
	r.until("the draft of an address", func() bool { mu.Lock(); defer mu.Unlock(); return slices.Contains(wanted, any("d1")) })
	r.until("its page", func() bool { return view() != first && name() != nil && name().Text == "Spring" })
	name().TriggerClick()
	r.showing("/about.md")
	if r.p.DraftsShown() || r.p.ref != "d1" {
		t.Errorf("shown %v, in %q", r.p.DraftsShown(), r.p.ref)
	}
}

const languagesPage = `package views

type Languages struct{}

func (languages *Languages) Build() {
	langs_files := inputs.NewTree("langs-files")
	languages.AddChild(langs_files)
	langs_all := inputs.NewButton("langs-all", "All")
	languages.AddChild(langs_all)
}

const LanguagesBindings = ` + "`" + `{
  "Lists": [{"Target": "langs-files", "Handler": "wiki.translations", "On": ["wiki.changed"], "Args": [{"Name": "rows", "Value": "files"}, {"Name": "draft", "Param": "draft"}]}],
  "Wires": [{"SenderID": "langs-all", "Signal": "Clicked", "Command": "translate", "Args": [{"Name": "draft", "Param": "draft"}, {"Name": "languages", "Value": ["de"]}, {"Name": "only", "Value": "missing"}]}]}` + "`" + `
`

// The translations are the plugin's page below the wiki's heading: it is about the draft
// chosen there, and what it starts leads to the draft that gets the translations.
func TestServedPages_TheLanguages(t *testing.T) {
	r := open(t, setup{
		srv: func(s *wikifake.Server) {
			threeLanguages(s)
			s.Views = []map[string]string{{"kind": "languages", "source": languagesPage}}
			s.Answer = func(op string, req map[string]any) (int, any, bool) {
				if op == "translations" && req["rows"] == "files" {
					return http.StatusOK, map[string]any{"rows": []any{map[string]any{"key": "k", "label": fmt.Sprintf("of %q", req["draft"])}}}, true
				}
				return 0, nil, false
			}
		},
	})
	r.until("the languages to be known", r.p.HasLanguages)
	r.p.OpenLanguages()
	list := func() string {
		if r.p.tongues.served.view == nil {
			return ""
		}
		var out string
		for _, n := range core.FindByID(r.p.tongues.served.view, "langs-files").(*inputs.Tree).VisibleNodes() {
			out += n.Label
		}
		return out
	}
	r.until("the page", func() bool { return list() == `of ""` && r.visible("wiki-languages-served") })
	if r.visible("wiki-languages-state") {
		t.Error("it is loading still")
	}
	asked := len(r.srv.Requests("translations"))
	r.p.serverChanged(wikifs.Change{})
	r.until("a change", func() bool { return len(r.srv.Requests("translations")) > asked })
	r.press("langs-all")
	r.until("the draft with the translations", func() bool { return r.p.tongues.ref == "translations" && list() == `of "translations"` })
	if req := r.last("translate"); fmt.Sprintf("%v %v %v", req["languages"], req["only"], req["changed"]) != "[de] missing false" {
		t.Errorf("sent %v", req)
	}
}

const draftChangesPage = `package views

type DraftChanges struct{}

func (draftChanges *DraftChanges) Build() {
	differ_list := inputs.NewTree("differ-list")
	draftChanges.AddChild(differ_list)
	differ_undo := inputs.NewButton("differ-undo", "Go")
	draftChanges.AddChild(differ_undo)
}

const DraftChangesBindings = ` + "`" + `{
  "Lists": [{"Target": "differ-list", "Handler": "wiki.draft.details", "On": ["wiki.draft.changed"], "Args": [{"Name": "draft", "Param": "draft"}, {"Name": "front", "Param": "path"}]}],
  "Wires": [{"SenderID": "differ-undo", "Signal": "Clicked", "Command": "undo_change", "Args": [{"Name": "draft", "Param": "draft"}, {"Name": "path", "Param": "path"}, {"Name": "status", "Value": "M"}, {"Name": "title", "Value": "About us"}]}]}` + "`" + `
`

const renameDraftPage = `package views

type RenameDraft struct{}

func (renameDraft *RenameDraft) Build() {
	named_name := inputs.NewTextInput("named-name")
	renameDraft.AddChild(named_name)
	named_ok := inputs.NewButton("named-ok", "Go")
	renameDraft.AddChild(named_ok)
}

const RenameDraftBindings = ` + "`" + `{
  "Records": [{"Target": "renameDraft-root", "Fields": [{"Target": "named-name", "Column": "name", "Property": "Text", "Once": true}]}],
  "Wires": [{"SenderID": "named-ok", "Signal": "Clicked", "Command": "wiki.draft.rename", "Args": [{"Name": "draft", "Param": "draft"}, {"Name": "name", "Widget": "named-name"}], "Then": [{"Command": "close"}]}]}` + "`" + `
`

const assignDraftPage = `package views

type AssignDraft struct{}

func (assignDraft *AssignDraft) Build() {
	given_ben := inputs.NewButton("given-ben", "Go")
	assignDraft.AddChild(given_ben)
}

const AssignDraftBindings = ` + "`" + `{
  "Title": "{title}",
  "Wires": [{"SenderID": "given-ben", "Signal": "Clicked", "Command": "wiki.draft.assign", "Args": [{"Name": "draft", "Param": "draft"}, {"Name": "assignee", "Value": "ben@example.com"}], "Then": [{"Command": "close"}]}]}` + "`" + `
`

func servedKind(kind, source string, more ...func(*wikifake.Server)) setup {
	return setup{
		srv: func(s *wikifake.Server) {
			bigDraft(s)
			s.Views = []map[string]string{{"kind": kind, "source": source}}
			for _, fn := range more {
				fn(s)
			}
		},
	}
}

// The plugin's page lists what a draft changes, is told of the page in front, and reads
// the list again after the host has taken a change back, which it asks about first.
func TestServedPages_WhatADraftChanges(t *testing.T) {
	r := open(t, servedKind("draft_changes", draftChangesPage, func(s *wikifake.Server) { s.Pages["d1"]["about.md"] = doc("About us", "Other words.") }))
	r.draft("d1")
	r.page("/about.md")
	r.menu("Changes in this draft…")
	r.until("the page", r.servedOpen)
	r.until("its list", func() bool { return len(r.srv.Requests("draft.details")) > 0 })
	if got := r.last("draft.details"); got["draft"] != "d1" || got["front"] != "about.md" {
		t.Errorf("asked %v", got)
	}
	r.press("differ-undo")
	contains(t, "the question", r.text("wiki-ask-body"), "as it is published")
	asked := len(r.srv.Requests("draft.details"))
	r.press("wiki-ask-ok")
	r.until("the published text", func() bool {
		now, _ := r.srv.Page("d1", "about.md")
		was, _ := r.srv.Page("", "about.md")
		return now == was
	})
	r.until("the list again", func() bool { return len(r.srv.Requests("draft.details")) > asked })
	if !r.servedOpen() {
		t.Error("the page closed")
	}
}

func TestServedPages_RenamingADraft(t *testing.T) {
	r := open(t, servedKind("rename_draft", renameDraftPage, twoDrafts))
	r.draft("d1")
	r.menu("Rename this draft…")
	r.until("the page", r.servedOpen)
	in := core.FindByID(r.p.servedPage.view, "named-name").(*inputs.TextInput)
	if in.Text() != "My draft" || dispatch.Focused() != core.Widget(in) {
		t.Errorf("starts from %q, the keyboard is with %v", in.Text(), dispatch.Focused())
	}
	in.SetText("Second")
	r.press("named-ok")
	r.until("the refusal", func() bool { return strings.Contains(r.note("wiki-served:").Text, "another draft is called") })
	if !r.servedOpen() {
		t.Fatal("a refused name closes the page")
	}
	in.SetText("Better name")
	r.press("named-ok")
	r.until("the new name", func() bool { return r.p.draftName("d1") == "Better name" && !r.servedOpen() })
	r.menu("Rename this draft…")
	r.until("the page again", r.servedOpen)
	if in := core.FindByID(r.p.servedPage.view, "named-name").(*inputs.TextInput); in.Text() != "Better name" {
		t.Errorf("then it starts from %q", in.Text())
	}
}

func TestServedPages_AssigningADraft(t *testing.T) {
	r := open(t, servedKind("assign_draft", assignDraftPage))
	r.draft("d1")
	r.menu("Assign this draft…")
	r.until("the page", r.servedOpen)
	if got := r.p.dialog("wiki-served-dialog").Title; got != "Assign “My draft”" {
		t.Errorf("called %q", got)
	}
	r.press("given-ben")
	r.until("the assignee", func() bool { return r.p.draftRow("d1").AssigneeName == "Ben Moss" && !r.servedOpen() })
}
