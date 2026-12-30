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
var pluginPages = []string{"problems", "page_history"}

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
	for _, kind := range pluginPages {
		v, err := servedpage.New(kind, pluginPage(t, kind), servedpage.Options{Owner: wikiPlugin, Words: words(), Commands: commands, Slots: r.p.servedSlots(),
			Call:      func(string, map[string]any, func(json.RawMessage, error)) {},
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
	r := open(t, setup{})
	r.showing("/_index.md")
	for kind, show := range map[string]func(){
		"problems": r.p.OpenProblems, "page_history": r.p.openHistory,
	} {
		show()
		r.until(kind+", which is not there", func() bool { return r.servedOpen() && r.p.servedPage.view != nil && r.p.servedPage.view.Missing() })
		r.press("served-missing-close")
		if r.servedOpen() {
			t.Errorf("%s does not close", kind)
		}
	}
}
