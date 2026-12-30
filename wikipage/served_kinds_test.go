package wikipage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"example.com/garnish/app/servedpage"
	"github.com/ricochet2200/glimmer/core"
)

// pluginPages are the kinds of the plugin's pages that the Page shows.
var pluginPages = []string{"problems", "page_history", "draft_list", "draft_publish", "search", "languages", "guides", "print_choice", "sync_questions",
	"draft_changes", "rename_draft", "assign_draft", "answer_sheet"}

// pluginPage is the source of a page of omni's wiki plugin.
func pluginPage(t testing.TB, kind string) string {
	t.Helper()
	src, err := os.ReadFile(filepath.Join("..", "..", "omni", "plugins", "wiki", "pages", kind+".glimmer.go"))
	if os.IsNotExist(err) {
		t.Skip("no omni beside garnish")
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(src)
}

// Every page of the plugin shows whole: the Page has each widget, property, signal, command
// and slot in it.
func TestThePluginsPages(t *testing.T) {
	r := open(t, setup{})
	commands := r.p.servedCommands()
	for _, name := range []string{"searched", "answers"} { // of SearchView
		commands[name] = func(servedpage.Args) {}
	}
	for _, kind := range pluginPages {
		v, err := servedpage.New(kind, pluginPage(t, kind), servedpage.Options{Owner: wikiPlugin, Words: words(), Commands: commands, Slots: r.p.servedSlots(),
			Call:      func(string, map[string]any, func(json.RawMessage, error)) {},
			PickFile:  func([]string, func(string, []byte, error)) {},
			Confirm:   func(servedpage.Question, func()) {},
			Subscribe: func(string, func()) func() { return func() {} }})
		if err != nil {
			t.Fatal(err)
		}
		if gaps := v.Gaps(); len(gaps) > 0 {
			t.Errorf("%s: %q", kind, gaps)
		}
		core.FireUnmount(v)
	}
}

// A server without the plugin's pages: each says so where it would be, with a way back.
func TestServedPages_NoneOfThem(t *testing.T) {
	r := open(t, setup{srv: threeLanguages})
	r.showing("/en/_index.md")
	r.until("the languages", r.p.HasLanguages)
	r.until("the drafts", func() bool { return r.p.draftsIn && r.p.accessIn })
	for kind, show := range map[string]func(){
		"problems": r.p.OpenProblems, "page_history": r.p.openHistory, "guides": r.p.openGuides,
		"rename_draft": func() { r.p.openRename("d1") }, "assign_draft": func() { r.p.openAssign("d1") },
		"print_choice":   func() { r.p.openServed("print_choice") },
		"sync_questions": func() { r.p.openServed("sync_questions") }, "draft_changes": func() { r.p.openServed("draft_changes") },
		"draft_publish": func() { r.p.openServed("draft_publish") },
	} {
		show()
		r.until(kind+", which is not there", func() bool { return r.servedOpen() && r.p.servedPage.view != nil && r.p.servedPage.view.Missing() })
		r.press("served-missing-close")
		if r.servedOpen() {
			t.Errorf("%s does not close", kind)
		}
	}
	for kind, pane := range map[string]struct {
		show func()
		view func() *servedpage.View
	}{
		"draft_list": {r.p.OpenDrafts, func() *servedpage.View { return r.p.servedList.view }},
		"languages":  {r.p.OpenLanguages, func() *servedpage.View { return r.p.tongues.served.view }},
		"search":     {func() { r.p.OpenSearch("") }, func() *servedpage.View { return r.p.search.served.view }},
	} {
		pane.show()
		r.until(kind+", which is not there", func() bool { v := pane.view(); return v != nil && v.Missing() })
		r.frame()
		b := core.FindByID(pane.view(), "served-missing-close").Bounds()
		r.clickAt(b.X+b.W/2, b.Y+b.H/2)
		if r.p.pane != "" || !r.p.docs.IsVisible() {
			t.Errorf("%s does not lead back to the pages", kind)
		}
	}
}
