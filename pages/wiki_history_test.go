package pages

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
)

// testHistoryDoc mirrors omni's history panel ids: a message label
// plus a diff editor in a push-only record scope. If the plugin renames a
// target, the detail silently stops filling — this fixture pins the
// contract on the garnish side.
func testHistoryDoc() string {
	return `package views

//go:build ignore

import (
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
)

func (h *History) Build() {
	root := inputs.NewContainer("wiki-history-root")
	heading := inputs.NewLabel("wiki-history-heading", "History")
	root.AddChild(heading)
	detail := inputs.NewContainer("wiki-history-detail")
	message := inputs.NewLabel("wiki-history-message", "")
	detail.AddChild(message)
	diff := editors.NewEditor("wiki-history-diff", nil)
	detail.AddChild(diff)
	root.AddChild(detail)
	h.AddChild(root)
}

const HistoryBindings = ` + "`" + `{
	"Records":[{"Target":"wiki-history-detail","Table":"","Fields":[
		{"Target":"wiki-history-message","Column":"message"},
		{"Target":"wiki-history-diff","Column":"diff"}]}]}` + "`" + `
`
}

// TestHistory_SelectPushesDiff proves the loop: the log lists newest-first,
// selecting a commit fills the served message label and diff editor.
func TestHistory_SelectPushesDiff(t *testing.T) {
	m := &draftsMock{views: map[string]string{"history": testHistoryDoc()}}
	w := testWikiWithMock(t, m)
	w.curSlug = "a"
	h := w.historyState()

	h.refresh()
	waitWiki(t, w, "history rows", func() bool { return len(h.nodeSha) == 2 })
	waitWiki(t, w, "history detail mount", func() bool {
		return core.FindByID(h.view, "wiki-history-message") != nil
	})
	n := h.nodeFor("abc1234")
	if n == nil {
		t.Fatalf("commit abc1234 missing from list")
	}
	h.tree.Select(n)
	waitWiki(t, w, "commit row push", func() bool {
		return labelText(h.view, "wiki-history-message") == "Revise\n2026-09-16"
	})

	raw := core.FindByID(h.view, "wiki-history-diff")
	ed, ok := raw.(*editors.Editor)
	if !ok || ed == nil {
		t.Fatalf("history diff is %T, want *editors.Editor (served Editor must materialize)", raw)
	}
	if got := ed.Source(); got != "+revised\n" {
		t.Errorf("diff source = %q, want the commit diff", got)
	}
}

// TestHistory_EmptyLogIsSilent proves a page with no commits renders an
// empty list instead of crashing.
func TestHistory_EmptyLogIsSilent(t *testing.T) {
	m := &draftsMock{historyBody: `{"history":[]}`, served: make(chan string, 16)}
	w := testWikiWithMock(t, m)
	w.curSlug = "a"
	h := w.historyState()
	h.refresh()
	// Pump past the fetch; the only assertion is survival with nothing
	// selected and no rows.
	awaitServed(t, m, "/plugin/wiki.history")
	pumpPastFetch(w)
	if len(h.commits) != 0 {
		t.Errorf("commits = %d, want 0", len(h.commits))
	}
}

// TestHistory_NeedsOpenPage proves the guard: no open page, no dialog,
// just a status line.
func TestHistory_NeedsOpenPage(t *testing.T) {
	m := &draftsMock{}
	w := testWikiWithMock(t, m)
	w.ensureWikiPDFToolbar()
	w.curSlug = ""
	w.openHistory()
	if w.historyDlg != nil {
		t.Error("history dialog built with no open page")
	}
	if got := wikiStatusText(w); got != "Open a page first." {
		t.Errorf("status = %q", got)
	}
}
