package wikipage

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"example.com/garnish/app/notify"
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
	r.p.followIn(place{drafts: true, ref: "d1"})
	r.until("the draft of an address", func() bool { mu.Lock(); defer mu.Unlock(); return slices.Contains(wanted, any("d1")) })
	r.until("its page", func() bool { return view() != first && name() != nil && name().Text == "Spring" })
	name().TriggerClick()
	r.showing("/about.md")
	if r.p.DraftsShown() || r.p.ref != "d1" {
		t.Errorf("shown %v, in %q", r.p.DraftsShown(), r.p.ref)
	}
}

const publishPage = `package views

type Publish struct{}

func (publish *Publish) Build() {
	send_later := inputs.NewCheckbox("send-later", []string{"Later"})
	publish.AddChild(send_later)
	send_ok := inputs.NewButton("send-ok", "")
	publish.AddChild(send_ok)
	send_list := inputs.NewTree("send-list")
	publish.AddChild(send_list)
}

const PublishBindings = ` + "`" + `{
  "Title": "Publish “{name}”",
  "Lists": [{"Target": "send-list", "Handler": "wiki.draft.publish_check", "Args": [{"Name": "rows", "Value": true}, {"Name": "draft", "Param": "draft"}, {"Name": "later", "Widget": "send-later"}]}],
  "Records": [{"List": "send-list", "Fields": [{"Target": "send-ok", "Column": "ok", "Property": "Text"}]}],
  "Wires": [
    {"SenderID": "send-later", "Signal": "Changed", "Command": "refresh"},
    {"SenderID": "send-ok", "Signal": "Clicked", "Command": "send", "Args": [{"Name": "draft", "Param": "draft"}, {"Name": "head", "List": "send-list", "Column": "head"},
      {"Name": "minor", "Value": true}, {"Name": "later", "Widget": "send-later"}, {"Name": "at", "Value": "2031-02-03T09:00:00Z"}]}]}` + "`" + `
`

// The page of the plugin asks before a draft is published, and the wiki does it: at a set
// time, which leaves the page open when the server refuses it, or at once.
func TestServedPages_PublishingADraft(t *testing.T) {
	var early atomic.Bool
	early.Store(true)
	r := open(t, setup{
		srv: func(s *wikifake.Server) {
			s.Views = []map[string]string{{"kind": "draft_publish", "source": publishPage}}
			s.Answer = func(op string, req map[string]any) (int, any, bool) {
				switch {
				case op == "draft.publish_check" && req["rows"] == true:
					ok := "Now"
					if req["later"] == true {
						ok = "Then"
					}
					return http.StatusOK, map[string]any{"rows": []any{}, "head": "h7", "ok": ok}, true
				case op == "draft.schedule" && early.Load():
					return http.StatusOK, map[string]any{"status": "invalid", "message": "too early"}, true
				case op == "draft.publish":
					return http.StatusOK, map[string]any{"status": "moved"}, true
				}
				return 0, nil, false
			}
		},
	})
	r.draft("d1")
	r.press("wiki-publish")
	ok := func() *inputs.Button {
		if r.p.servedPage.view == nil {
			return nil
		}
		b, _ := core.FindByID(r.p.servedPage.view, "send-ok").(*inputs.Button)
		return b
	}
	shows := func(text string) { r.until(text, func() bool { return ok() != nil && ok().Text == text }) }
	shows("Now")
	r.press("send-later")
	shows("Then")
	ok().TriggerClick()
	r.until("the refusal", func() bool {
		return slices.ContainsFunc(r.notes, func(n notify.Note) bool { return strings.Contains(n.Text, "too early") })
	})
	if got := r.last("draft.schedule"); !r.servedOpen() || got["head"] != "h7" || got["minor_correction"] != true || got["publish_at"] != "2031-02-03T09:00:00Z" {
		t.Errorf("open %v, sent %v", r.servedOpen(), got)
	}
	early.Store(false)
	ok().TriggerClick()
	r.until("the end of the page", func() bool { return !r.servedOpen() })
	r.press("wiki-publish")
	shows("Now")
	ok().TriggerClick()
	r.until("the publish", func() bool { return len(r.srv.Requests("draft.publish")) == 1 })
	if r.servedOpen() {
		t.Error("the page stayed open")
	}
}

const searchPage = `package views

type Search struct{}

func (search *Search) Build() {
	find := inputs.NewTextInput("find")
	search.AddChild(find)
	by_word := inputs.NewCheckbox("by-word", []string{"By word"})
	search.AddChild(by_word)
	head := inputs.NewContainer("wiki-search-head")
	search.AddChild(head)
	found := inputs.NewTree("found")
	found.HideRoot = true
	search.AddChild(found)
	list := inputs.NewButton("list", "A list")
	search.AddChild(list)
}

const SearchBindings = ` + "`" + `{"Title": "Search",
  "Lists": [{"Target": "found", "Handler": "wiki.search.query", "Needs": ["query"], "Args": [{"Name": "query", "Widget": "find"}, {"Name": "word", "Widget": "by-word"}, {"Name": "lang", "Param": "lang"}]}],
  "Records": [{"Fields": [{"Target": "find", "Column": "query"}, {"Target": "by-word", "Column": "word"}]}],
  "Wires": [
    {"SenderID": "find", "Signal": "Submitted", "Command": "refresh"},
    {"SenderID": "find", "Signal": "Submitted", "Command": "searched", "Args": [{"Name": "query", "Widget": "find"}, {"Name": "word", "Widget": "by-word"}]},
    {"SenderID": "list", "Signal": "Clicked", "Command": "answers"},
    {"SenderID": "found", "Signal": "RowClicked", "Command": "open", "Args": [{"Name": "href", "Column": "href"}]}]}` + "`" + `
`

func TestServedPages_TheSearch(t *testing.T) {
	var mu sync.Mutex
	var asked []string
	h := history(t, "")
	r := open(t, setup{
		opts: Options{Routes: &Routes{}},
		srv: func(s *wikifake.Server) {
			s.Views = []map[string]string{{"kind": "search", "source": searchPage}}
			s.Answer = func(op string, req map[string]any) (int, any, bool) {
				if op != "search.query" {
					return 0, nil, false
				}
				mu.Lock()
				defer mu.Unlock()
				asked = append(asked, fmt.Sprint(req["query"], " ", req["word"]))
				return http.StatusOK, map[string]any{"rows": []any{map[string]any{"key": "a", "label": "About us", "record": map[string]any{"href": "/about.md"}}}}, true
			}
		},
	})
	r.showing("/_index.md")
	r.p.OpenSearch("")
	v := r.p.search
	in := func(id string) core.Widget { return core.FindByID(v.served.view, id) }
	list := func() *inputs.Tree { return in("found").(*inputs.Tree) }
	r.until("the page", func() bool { return v.served.view != nil })
	if !v.find("wiki-search-served").Base().IsVisible() || v.find("wiki-search-state").Base().IsVisible() {
		t.Error("it is loading still")
	}
	if !in("by-word").(*inputs.Checkbox).Checked() {
		t.Error("the ways to search are not those that were on last")
	}
	in("find").(*inputs.TextInput).SetText("tea")
	r.frame()
	r.mw.Dispatcher().SimulateKeyDown(r.p, core.KeyEnter, 0)
	r.until("the answer", func() bool { return len(list().VisibleNodes()) == 1 })
	if v.ask.query != "tea" || !slices.Equal(v.ask.modes, []string{"word"}) {
		t.Errorf("the address has %+v", v.ask)
	}
	if want := "#/?view=search&by=word&q=tea"; h.url != want {
		t.Errorf("the address is %q, want %q", h.url, want)
	}
	r.row(list(), "About us")
	r.showing("/about.md")
	if r.p.SearchShown() {
		t.Error("the search covers the page it led to")
	}

	// Back leads to what was found, without asking again, and another address asks.
	r.p.Back()
	r.until("the search again", r.p.SearchShown)
	r.p.OpenSearch("rye")
	r.until("the other answer", func() bool { mu.Lock(); defer mu.Unlock(); return len(asked) == 2 })
	mu.Lock()
	if want := []string{"tea true", "rye true"}; !slices.Equal(asked, want) {
		t.Errorf("asked %q, want %q", asked, want)
	}
	mu.Unlock()
	in("list").(*inputs.Button).TriggerClick()
	r.until("the list of questions, which is not there", func() bool { return r.visible("wiki-sheet-served") && v.sheet.view.Missing() })
	if v.find("wiki-search-served").Base().IsVisible() {
		t.Error("the search covers the list of questions")
	}
}

// What was typed in the list just before the repository changes goes to the list it was typed
// in, and the other repository shows its own.
func TestServedPages_AListOfQuestionsInTwoRepositories(t *testing.T) {
	page := pluginPage(t, "answer_sheet")
	var mu sync.Mutex
	kept := map[string]string{}
	views := func(s *wikifake.Server) { s.Views = []map[string]string{{"kind": "answer_sheet", "source": page}} }
	r := open(t, setup{srv: func(s *wikifake.Server) {
		views(s)
		yard(views)(s)
		s.Answer = func(op string, req map[string]any) (int, any, bool) {
			mu.Lock()
			defer mu.Unlock()
			repo, _ := req["repo"].(string)
			switch op {
			case "sheet.rows":
				return http.StatusOK, map[string]any{"may": true, "total": 1, "rows": []any{map[string]any{"key": "1", "record": map[string]any{"question": kept[repo]}}}}, true
			case "sheet.edit":
				kept[repo], _ = req["question"].(string)
				return http.StatusOK, map[string]any{}, true
			}
			return 0, nil, false
		}
	}})
	question := func() *inputs.TextInput {
		if r.p.search.sheet.view == nil {
			return nil
		}
		in, _ := core.FindByID(r.p.search.sheet.view, "wiki-row-question").(*inputs.TextInput)
		return in
	}
	r.p.OpenAnswers()
	r.until("the list", func() bool { return question() != nil })
	question().SetText("Who winds the clock?")
	r.pickRepo("yard")
	r.until("the yard", func() bool { return r.p.Repo() == "yard" })
	r.until("what was typed", func() bool { mu.Lock(); defer mu.Unlock(); return kept[""] == "Who winds the clock?" })
	r.p.OpenAnswers()
	r.until("the list of the yard", func() bool { return question() != nil })
	if got := question().Text(); got != "" {
		t.Errorf("the yard's list has %q", got)
	}
	mu.Lock()
	defer mu.Unlock()
	if _, there := kept["yard"]; there {
		t.Errorf("the yard's list got %q", kept["yard"])
	}
}

// The list of questions has an address of its own, takes a file and gives one, and leads back
// to the search it was opened from.
func TestServedPages_AListOfQuestions(t *testing.T) {
	h := history(t, "#/?view=answers")
	page, saved := pluginPage(t, "answer_sheet"), ""
	question := "Who trims the lamp?"
	r := open(t, setup{
		opts: func() Options {
			o := solo()
			o.SaveFile = func(name string, data []byte, done func(error)) { saved = name + ": " + string(data); done(nil) }
			return o
		}(),
		srv: func(s *wikifake.Server) {
			s.Views = []map[string]string{{"kind": "answer_sheet", "source": page}}
			s.Answer = func(op string, req map[string]any) (int, any, bool) {
				switch op {
				case "sheet.rows":
					source := map[string]any{"key": "about.md", "label": "About us", "record": map[string]any{"question": "1", "path": "about.md", "use": true, "note": "cited", "href": "/about.md"}}
					return http.StatusOK, map[string]any{"may": true, "filled": true, "total": 1, "rows": []any{map[string]any{"key": "1",
						"record": map[string]any{"question": question, "answer": "The watch.", "run": "Answer again", "ready": true, "sourced": true, "sources": []any{source}}}}}, true
				case "sheet.edit":
					question = req["question"].(string)
					return http.StatusOK, map[string]any{}, true
				case "sheet.file":
					return http.StatusOK, map[string]any{"name": "answers.csv", "text": question}, true
				}
				return 0, nil, false
			}
		},
	})
	v := r.p.search
	in := func(id string) core.Widget { return core.FindByID(v.sheet.view, id) }
	r.until("the list", func() bool {
		return v.sheet.view != nil && in("wiki-source-title") != nil && r.visible("wiki-sheet-served")
	})
	in("wiki-row-question").(*inputs.TextInput).SetText("Who winds the clock?")
	in("wiki-sheet-download").(*inputs.Button).TriggerClick()
	r.until("the file", func() bool { return saved != "" })
	if saved != "answers.csv: Who winds the clock?" { // with what was typed just before
		t.Errorf("saved %q", saved)
	}
	in("wiki-sheet-back").(*inputs.Button).TriggerClick()
	if !r.p.SearchShown() || r.visible("wiki-sheet-served") || !strings.HasPrefix(h.url, "#/?view=search") {
		t.Errorf("the button leads to %q", h.url)
	}
	r.p.OpenAnswers()
	r.until("the list again", func() bool { return r.visible("wiki-sheet-served") })
	r.frame()
	r.tapIn(v.sheet.view, "wiki-source-title")
	r.showing("/about.md")
	if r.p.SearchShown() {
		t.Error("the list covers the page it led to")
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

const guidesPage = `package views

type Guides struct{}

func (guides *Guides) Build() {
	guides_title := inputs.NewTextInput("guides-title")
	guides.AddChild(guides_title)
	guides_delete := inputs.NewButton("guides-delete", "Delete")
	guides.AddChild(guides_delete)
}

const GuidesBindings = ` + "`" + `{
  "Title": "Guides",
  "Wires": [
    {"SenderID": "guides-title", "Signal": "Submitted", "Command": "wiki.guide.create", "Args": [{"Name": "draft", "Param": "draft"}, {"Name": "title", "Widget": "guides-title"}],
      "Then": [{"Command": "open_page", "Args": [{"Name": "draft", "Answer": "draft"}, {"Name": "path", "Answer": "path"}]}]},
    {"SenderID": "guides-delete", "Signal": "Clicked", "Command": "delete_file", "Args": [{"Name": "draft", "Param": "draft"}, {"Name": "path", "Value": "ropes.md"}, {"Name": "title", "Value": "About"}]}]}` + "`" + `
`

// The guides are the plugin's page: the first field has the keyboard, what the plugin made
// opens, and a file that the page has deleted closes.
func TestServedPages_TheGuides(t *testing.T) {
	r := open(t, setup{
		srv: func(s *wikifake.Server) {
			s.Views = []map[string]string{{"kind": "guides", "source": guidesPage}}
			s.Pages["d1"]["ropes.md"] = doc("Ropes", "Coil them.")
			s.Answer = func(op string, req map[string]any) (int, any, bool) {
				if op == "guide.create" {
					return http.StatusOK, map[string]any{"draft": req["draft"], "path": "ropes.md"}, true
				}
				return 0, nil, false
			}
		},
	})
	r.draft("d1")
	r.p.openGuides()
	r.until("the page", r.servedOpen)
	field := core.FindByID(r.p.servedPage.view, "guides-title").(*inputs.TextInput)
	if dispatch.Focused() != core.Widget(field) {
		t.Errorf("the keyboard is with %v", dispatch.Focused())
	}
	field.SetText("Crew")
	field.OnKeyDown(&core.KeyEvent{Key: core.KeyEnter})
	r.until("the new page", func() bool { return r.p.active == "/ropes.md" })
	if got := r.last("guide.create"); r.servedOpen() || got["title"] != "Crew" || got["draft"] != "d1" {
		t.Errorf("open %v, sent %v", r.servedOpen(), got)
	}
	r.p.openGuides()
	r.until("the page again", r.servedOpen)
	r.press("guides-delete")
	r.until("the tab to close", func() bool { return r.p.active != "/ropes.md" })
}

const printPage = `package views

type PrintChoice struct{}

func (printChoice *PrintChoice) Build() {
	print_go := inputs.NewButton("print-go", "Generate PDF")
	printChoice.AddChild(print_go)
}

const PrintChoiceBindings = ` + "`" + `{
  "Title": "{title}",
  "Wires": [
    {"SenderID": "print-go", "Signal": "Clicked", "Command": "print", "Args": [{"Name": "exclude", "Value": ["en/deck/watch.md"]}]}]}` + "`" + `
`

// What is printed of a guide is chosen on the plugin's page, and the host makes the PDF.
func TestServedPages_WhatToPrint(t *testing.T) {
	r, saved := printing(t, func(s *wikifake.Server) {
		s.Views = []map[string]string{{"kind": "print_choice", "source": printPage}}
	})
	r.menu("Save “Crew book” as PDF…")
	r.until("the page", r.servedOpen)
	r.press("print-go")
	r.until("the PDF", func() bool { return len(saved) == 1 })
	if got := r.leftOut(); got != "[en/deck/watch.md]" || r.servedOpen() {
		t.Errorf("left out %q, open %v", got, r.servedOpen())
	}
}

const syncQuestionsPage = `package views

type SyncQuestions struct{}

func (syncQuestions *SyncQuestions) Build() {
	clash_ok := inputs.NewButton("clash-ok", "Go")
	syncQuestions.AddChild(clash_ok)
}

const SyncQuestionsBindings = ` + "`" + `{
  "Wires": [{"SenderID": "clash-ok", "Signal": "Clicked", "Command": "bring_in", "Args": [{"Name": "draft", "Param": "draft"}, {"Name": "head", "Param": "head"}, {"Name": "trunk", "Param": "trunk"},
    {"Name": "choices", "Value": [{"path": "about.md", "kind": "setting", "key": "owner", "take": "published"}]}]}]}` + "`" + `
`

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

// What both sides changed is asked on the plugin's page, which gets the conflict, and the
// host sends what was chosen there.
func TestServedPages_TheQuestionsOfASync(t *testing.T) {
	r := open(t, servedKind("sync_questions", syncQuestionsPage))
	r.draft("d1")
	r.syncAnswers(map[string]any{"status": "conflict", "head": "h1", "trunk": "t1", "choices": []any{map[string]any{"path": "about.md", "kind": "setting", "key": "owner", "draft": "Ana", "published": "Ben"}}},
		map[string]any{"status": "synced", "head": "h2"})
	r.menu(syncItem)
	r.until("the page", r.servedOpen)
	r.press("clash-ok")
	r.until("it to be done", func() bool { return strings.Contains(r.note(draftTopic+"d1").Text, "has everything that is published") })
	if got := fmt.Sprint(r.last("draft.sync")); r.servedOpen() || got != "map[choices:[map[key:owner kind:setting path:about.md take:published]] draft:d1 head:h1 trunk:t1]" {
		t.Errorf("open %v, sent %s", r.servedOpen(), got)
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

// The name in a page's title is the draft's, also when the drafts are not there yet.
func TestWhenNamed(t *testing.T) {
	r := open(t, setup{})
	r.draft("d1")
	r.until("the drafts", func() bool { return r.p.draftRow("d1") != nil })
	r.p.drafts, r.p.draftsIn = nil, false
	var got string
	r.p.whenNamed("d1", func() { got = r.p.draftName("d1") })
	r.p.loadDrafts()
	r.until("the name", func() bool { return got != "" })
	if got == "d1" {
		t.Error("the title has the id")
	}
}

const notePage = `package views

type Note struct{}

func (note *Note) Build() {
	note_text := inputs.NewTextInput("note-text")
	note.AddChild(note_text)
	note_file := inputs.NewButton("note-file", "File")
	note.AddChild(note_file)
}

const NoteBindings = ` + "`" + `{"Wires": [
  {"SenderID": "note-text", "Signal": "Changed", "Wait": 10, "Command": "wiki.note", "Args": [{"Name": "text", "Widget": "note-text"}], "Then": []},
  {"SenderID": "note-file", "Signal": "Clicked", "Command": "wiki.file", "Then": []}]}` + "`" + `
`

// Nobody draws the wiki once it is left, or reads the answers of the server before. What was
// typed and pressed until then is sent all the same.
func TestServedPages_LeftWhileTheServerIsSlow(t *testing.T) {
	for name, leave := range map[string]func(*rig){
		"the wiki goes away": func(r *rig) { core.FireUnmount(r.p) },
		"another repository": func(r *rig) { r.p.useRepo("other") },
		"another person": func(r *rig) {
			r.p.Retarget(Binding{Endpoint: r.srv.Endpoint(), Token: "another", Viewer: Viewer{ID: "u2"}})
		},
		"the dialog is closed": func(r *rig) { r.p.closeServed() },
	} {
		t.Run(name, func(t *testing.T) {
			var mu sync.Mutex
			var got []string
			slow := make(chan struct{})
			s := servedProblems(notePage)
			serve := s.srv
			s.srv = func(srv *wikifake.Server) {
				serve(srv)
				srv.Answer = func(op string, req map[string]any) (int, any, bool) {
					if op != "note" && op != "file" {
						return 0, nil, false
					}
					mu.Lock()
					defer mu.Unlock()
					got = append(got, strings.TrimSpace(op+" "+fmt.Sprint(req["text"])))
					return http.StatusOK, map[string]any{}, true
				}
				srv.Hold = func(op string, _ map[string]any) {
					if op == "note" {
						<-slow
					}
				}
			}
			r := open(t, s)
			free := sync.OnceFunc(func() { close(slow) })
			t.Cleanup(free) // before the server is closed, which waits for it
			has := func(want string) func() bool {
				return func() bool {
					mu.Lock()
					defer mu.Unlock()
					return slices.ContainsFunc(got, func(g string) bool { return strings.HasPrefix(g, want) })
				}
			}
			r.showing("/_index.md")
			r.p.OpenProblems()
			r.until("the dialog", r.servedOpen)
			view := r.p.servedPage.view
			text := core.FindByID(view, "note-text").(*inputs.TextInput)
			text.SetText("Trim")
			r.until("the first text", has("note Trim"))
			text.SetText("Trim the wick")
			core.FindByID(view, "note-file").(*inputs.Button).TriggerClick()
			leave(r)
			if name == "the dialog is closed" {
				free() // the wiki is still there, and keeps the order
			}
			r.until("the last text", has("note Trim the wick"))
			r.until("what was pressed", has("file"))
		})
	}
}

// A host may put the wiki away and show it again. Its pages of the plugin work then.
func TestServedPages_ShownAgain(t *testing.T) {
	r := open(t, servedProblems(problemsPage))
	r.showing("/_index.md")
	core.FireUnmount(r.p)
	r.frame()
	r.p.OpenProblems()
	r.until("the answer", func() bool { return r.servedOpen() && r.servedNote() == "One in <>" })
}
