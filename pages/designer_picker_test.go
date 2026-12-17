package pages

import (
	"testing"

	"example.com/garnish/app/notify"
	"example.com/garnish/app/server/gql"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
)

// TestDesigner_PromptOpenProjectUsesPickerSeam pins the Open Project flow
// to the pickDir seam: the picker is asked for "Open Project" seeded at the
// active document, a pick opens that project, and a cancel changes nothing.
func TestDesigner_PromptOpenProjectUsesPickerSeam(t *testing.T) {
	gql.SetProjectDir("")
	t.Cleanup(func() { gql.SetProjectDir("") })
	d := newTestDesigner(t)
	if chat, ok := core.FindByID(d, "Chat1").(*cards.ChatTabsPanel); ok {
		chat.SetSessionStore(chatTabFakeStore{})
	}
	d.OpenCanvasTab(seedCanvasFile(t, t.TempDir(), "seed"))
	seed := d.ActivePath()
	if seed == "" {
		t.Fatalf("seed canvas did not become active")
	}

	dir := t.TempDir()
	if err := WriteProjectMarker(dir, "picked", "pages/main_widget.glimmer.go"); err != nil {
		t.Fatal(err)
	}

	var gotTitle, gotSeed string
	calls := 0
	d.pickDir = func(title, activePath string, onPick func(path string)) {
		calls++
		gotTitle, gotSeed = title, activePath
		onPick(dir)
	}
	var notes []notify.Note
	status := notify.Func(func(n notify.Note) { notes = append(notes, n) })
	d.PromptOpenProject(status)

	if calls != 1 {
		t.Fatalf("pickDir called %d times, want 1", calls)
	}
	if gotTitle != "Open Project" {
		t.Errorf("picker title = %q, want Open Project", gotTitle)
	}
	if gotSeed != seed {
		t.Errorf("picker seed = %q, want ActivePath %q", gotSeed, seed)
	}
	if got := d.ProjectRoot(); got != dir {
		t.Fatalf("ProjectRoot after pick = %q, want %q (notes %v)", got, dir, notes)
	}

	// Cancel: the seam answers "" and the open project stays put.
	d.pickDir = func(title, _ string, onPick func(path string)) {
		calls++
		onPick("")
	}
	before := len(notes)
	d.PromptOpenProject(status)
	if calls != 2 {
		t.Fatalf("pickDir called %d times after cancel, want 2", calls)
	}
	if got := d.ProjectRoot(); got != dir {
		t.Errorf("ProjectRoot after cancel = %q, want unchanged %q", got, dir)
	}
	if len(notes) != before {
		t.Errorf("cancel reported note %v, want none", notes[before:])
	}
}
