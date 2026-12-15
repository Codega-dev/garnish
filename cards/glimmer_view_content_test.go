package cards_test

import (
	"slices"
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/views"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

func glimmerViewChildIDs(w core.Widget) []string {
	ids := make([]string, 0, len(w.Children()))
	for _, c := range w.Children() {
		ids = append(ids, c.ID())
	}
	return ids
}

// A fresh GlimmerView declares its notice, its honest empty state and its
// content Container in Build: the notice starts hidden, the empty state
// shows, the Container is hidden and empty. Mounting a doc swaps the
// alternatives through visibility and fills the Container; clearing it
// reverses the swap. The view's own children never change.
func TestGlimmerViewDeclaresNoticeNoteAndContent(t *testing.T) {
	v := cards.NewGlimmerView("gv")
	want := []string{"gv-notice", "gv-note", "gv.content"}
	if got := glimmerViewChildIDs(v); !slices.Equal(got, want) {
		t.Fatalf("children = %v, want %v", got, want)
	}
	notice, _ := core.FindByID(v, "gv-notice").(*inputs.Label)
	if notice == nil {
		t.Fatal("no notice Label on the view")
	}
	if notice.Base().IsVisible() {
		t.Error("the declared notice starts hidden")
	}
	note, _ := core.FindByID(v, "gv-note").(*inputs.EmptyState)
	if note == nil {
		t.Fatal("gv-note is not an EmptyState")
	}
	if note.Title != "No view." {
		t.Errorf("empty state title = %q, want %q", note.Title, "No view.")
	}
	if !note.Base().IsVisible() {
		t.Error("the empty state shows when no doc is mounted")
	}
	content, _ := core.FindByID(v, "gv.content").(*inputs.Container)
	if content == nil {
		t.Fatal("gv.content is not a Container")
	}
	if content.Base().IsVisible() {
		t.Error("the content Container starts hidden")
	}
	if len(content.Children()) != 0 {
		t.Errorf("content starts with %d children, want none", len(content.Children()))
	}

	v.SetViewDoc(&views.Doc{
		Root: models.NodeJSON{Type: "Label", ID: "x"},
	}, testReg(), views.NewScope(nil, v))
	if !content.Base().IsVisible() {
		t.Error("mounting a doc should show the content Container")
	}
	if got := glimmerViewChildIDs(content); !slices.Equal(got, []string{"x"}) {
		t.Errorf("content children = %v, want exactly [x]", got)
	}
	if note.Base().IsVisible() {
		t.Error("the empty state should hide once a doc mounts")
	}
	if got := glimmerViewChildIDs(v); !slices.Equal(got, want) {
		t.Errorf("children after mount = %v, want %v", got, want)
	}

	v.SetViewDoc(nil, nil, nil)
	if len(content.Children()) != 0 {
		t.Errorf("cleared content holds %d children, want none", len(content.Children()))
	}
	if content.Base().IsVisible() {
		t.Error("cleared content should hide")
	}
	if !note.Base().IsVisible() || note.Title != "No view." {
		t.Errorf("cleared view shows empty state %q visible=%v, want %q visible", note.Title, note.Base().IsVisible(), "No view.")
	}

	v.SetViewDoc(&views.Doc{
		Root: models.NodeJSON{Type: "NoSuchWidget", ID: "zz"},
	}, testReg(), views.NewScope(nil, v))
	if note.Title != "This view names no known widget." {
		t.Errorf("unknown-widget empty state = %q", note.Title)
	}

	v.SetNotice("hi")
	if !notice.Base().IsVisible() || notice.Text != "hi" {
		t.Fatalf("notice = %q visible=%v, want hi and visible", notice.Text, notice.Base().IsVisible())
	}
	v.SetViewDoc(&views.Doc{
		Root: models.NodeJSON{Type: "Container", ID: "root"},
	}, testReg(), views.NewScope(nil, v))
	if notice.Text != "hi" || !notice.Base().IsVisible() {
		t.Errorf("remount cleared the notice: %q visible=%v", notice.Text, notice.Base().IsVisible())
	}
}

// Each LiveWidget host swaps its single child through SetContent: the
// staged widget, then the note for an empty component, then nothing on a
// cleared row. The swapped-out widget is unparented, not parked.
func TestGlimmerViewLiveHostSwapsThroughSetContent(t *testing.T) {
	doc := &views.Doc{
		Root: models.NodeJSON{Type: "Container", ID: "root", Children: []models.NodeJSON{
			{Type: "Container", ID: "scope", Children: []models.NodeJSON{
				{Type: "Label", ID: "t"},
				{Type: "LiveWidget", ID: "live"},
			}},
		}},
		Records: []views.DocRecord{{
			Target: "scope",
			Fields: []views.DocField{{Target: "t", Column: "title"}},
		}},
	}
	v := cards.NewGlimmerView("view")
	v.SetViewDoc(doc, testReg(), views.NewScope(nil, v))

	v.SetRow(map[string]any{"id": "r-1", "title": "T", "component": "glimmer/inputs/button"})
	host, _ := core.FindByID(v, "live").(*inputs.Container)
	if host == nil {
		t.Fatal("no LiveWidget host in the rendered view")
	}
	first, _ := core.FindByID(host, "live-live").(*inputs.Button)
	if first == nil {
		t.Fatal("live host holds no staged Button for a widget component")
	}
	if got := glimmerViewChildIDs(host); !slices.Equal(got, []string{"live-live"}) {
		t.Fatalf("host children = %v, want exactly [live-live]", got)
	}

	v.SetRow(map[string]any{"id": "r-1", "title": "T"})
	note, _ := core.FindByID(host, "live-note").(*inputs.Label)
	if note == nil {
		t.Fatal("empty component staged no note")
	}
	if got := glimmerViewChildIDs(host); !slices.Equal(got, []string{"live-note"}) {
		t.Fatalf("host children = %v, want exactly [live-note]", got)
	}
	if first.Parent() != nil {
		t.Error("the first staged widget survived the swap — SetContent must unparent it")
	}

	v.SetRow(nil)
	if kids := host.Children(); len(kids) != 0 {
		t.Errorf("cleared host holds %d children, want none", len(kids))
	}
}
