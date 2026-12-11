package cards

import (
	"errors"
	"strings"
	"testing"

	"example.com/garnish/app/designs"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// briefMarkdown is a brief with two paragraphs, a list and a heading: the
// plain text and simple markdown a person types into the brief.
const briefMarkdown = "A threaded discussion widget for tickets.\n\n" +
	"One part tree per board, with replies nested under their parent.\n\n" +
	"## States\n\n" +
	"- empty\n" +
	"- loading\n" +
	"- one reply"

// The brief editor's variant (Glimmer Doc) keeps plain text and simple
// markdown as typed: setting the source and reading it back gives the same
// text, so what is saved is what the person typed.
func TestDesignBoardView_BriefEditorRoundTripsMarkdown(t *testing.T) {
	useLightTheme()
	v := NewDesignBoardView()
	for _, src := range []string{briefMarkdown, "A stat tile with a delta.", "*em* and **strong** `code`\n\n1. one\n2. two"} {
		v.briefEd.SetSource(src)
		if got := v.briefEd.Source(); got != src {
			t.Errorf("source round trip:\n got %q\nwant %q", got, src)
		}
	}
}

// An untouched brief is never dirty, even when the flavor normalises the
// loaded text (a trailing newline, a soft line break): the view loads the
// description through Reload, whose baseline is the parsed text.
func TestDesignBoardView_UntouchedBriefIsNeverDirty(t *testing.T) {
	useLightTheme()
	for _, desc := range []string{briefMarkdown, briefMarkdown + "\n", "line one\nline two\n", ""} {
		b := widgetBundle()
		b.Description = desc
		v, _, _ := testBoardView(t, b)
		if v.briefEd.IsDirty() || v.briefSave.Base().IsVisible() {
			t.Errorf("untouched brief %q reads as edited", desc)
		}
		v.SetBundle(b.TicketID, b)
		if v.briefEd.IsDirty() || v.briefSave.Base().IsVisible() {
			t.Errorf("refreshed untouched brief %q reads as edited", desc)
		}
	}
}

// typeBrief types text at the end of the brief, the way a person does.
func typeBrief(v *DesignBoardView, text string) {
	v.briefEd.InsertText(editors.LastPosition(v.briefEd.Doc), text)
}

// briefCalls returns the fake's SaveBrief / Revise order and saves.
func briefCalls(f *fakeDesignClient) ([]string, []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.calls...), append([]string(nil), f.saved...)
}

// Selecting Brief hides the tools and the board area and shows the brief area; a board tab reverses it. The visit
// leaves the picked board alone: returning shows its board, and Revise
// still sends its id.
func TestDesignBoardView_BriefTabSwapsAreas(t *testing.T) {
	v, fake, _ := testBoardView(t, widgetBundle())
	v.PickBoard("tile-dark")
	boardArea := map[string]interface{ IsVisible() bool }{
		"tools":      v.toolRow.Base(),
		"board area": v.liveHost.Base(),
	}
	for name, w := range boardArea {
		if !w.IsVisible() {
			t.Errorf("%s must show with a board tab open", name)
		}
	}
	if v.briefBox.Base().IsVisible() {
		t.Error("the brief area must be hidden with a board tab open")
	}

	v.tabs.Select(v.tabs.IndexOfTabKey(briefTabKey))
	if !v.BriefOpen() || v.tabs.Active() != 0 {
		t.Fatal("selecting Brief must open it")
	}
	for name, w := range boardArea {
		if w.IsVisible() {
			t.Errorf("%s must be hidden with Brief open", name)
		}
	}
	if !v.briefBox.Base().IsVisible() {
		t.Error("the brief area must show with Brief open")
	}
	// Hidden takes no space: the board area lays out to nothing.
	v.Measure(render.Constraints{MaxW: 1200, MaxH: 4000})
	v.Layout(render.Rect{W: 1200, H: 4000})
	if v.briefBox.Bounds().H == 0 {
		t.Error("the open brief area must take space")
	}
	if v.liveHost.Bounds().H != 0 || v.toolRow.Bounds().H != 0 {
		t.Errorf("hidden board area takes space: live %v tools %v",
			v.liveHost.Bounds(), v.toolRow.Bounds())
	}
	if v.Picked() != "tile-dark" {
		t.Fatalf("picked = %q after visiting Brief, want tile-dark", v.Picked())
	}

	v.tabs.Select(v.tabs.IndexOfTabKey("tile-dark"))
	if v.BriefOpen() || v.Picked() != "tile-dark" {
		t.Fatal("returning to the board tab must close the brief and keep the pick")
	}
	for name, w := range boardArea {
		if !w.IsVisible() {
			t.Errorf("%s must show again with the board tab open", name)
		}
	}
	if v.briefBox.Base().IsVisible() {
		t.Error("the brief area must hide again with a board tab open")
	}
	if img, ok := v.Overlay().Content().(*inputs.Image); !ok || img.ID() != "db-board-image-tile-dark" {
		t.Fatal("the board tab must show its board again")
	}

	// Revise after a visit to Brief, sent from the Brief tab, still sends
	// the picked board.
	v.tabs.Select(0)
	v.reviseIn.SetText("bigger number")
	v.Revise()
	waitFor(t, func() bool { fake.mu.Lock(); defer fake.mu.Unlock(); return len(fake.revised) == 1 })
	if fake.picked[0] != "tile-dark" {
		t.Fatalf("revise picked = %v, want tile-dark", fake.picked)
	}
}

// The editor shows the description; it is editable in review and not in a
// later state or while a round runs. Save brief is absent until the text
// changes.
func TestDesignBoardView_BriefEditable(t *testing.T) {
	v, _, _ := testBoardView(t, widgetBundle())
	if got := v.briefEd.Source(); got != "A stat tile with a delta." {
		t.Fatalf("brief = %q, want the description", got)
	}
	if !v.briefEd.Editable() {
		t.Error("the brief is editable in review")
	}
	if v.briefSave.Base().IsVisible() {
		t.Error("Save brief must be absent while the brief is untouched")
	}
	typeBrief(v, " It reads at a glance.")
	if !v.briefSave.Base().IsVisible() {
		t.Error("Save brief must show once the text changes")
	}

	later := widgetBundle()
	later.TicketID, later.State = "w-2", "handoff"
	v.SetBundle(later.TicketID, later)
	if v.briefEd.Editable() || v.briefSave.Base().IsVisible() {
		t.Error("the brief is read-only after review")
	}

	running := widgetBundle()
	running.TicketID = "w-3"
	running.Running = &designs.Running{State: "designing", Step: "round"}
	v.SetBundle(running.TicketID, running)
	if v.briefEd.Editable() || v.briefSave.Base().IsVisible() {
		t.Error("the brief is read-only while a round runs")
	}
}

// Editing then Save calls SaveBrief once with the ticket id and the new
// text; after it Save brief is gone and the bundle carries the text.
// Ctrl+S in the editor (OnSave) does the same.
func TestDesignBoardView_SaveBrief(t *testing.T) {
	v, fake, _ := testBoardView(t, widgetBundle())
	typeBrief(v, " Bigger.")
	want := "A stat tile with a delta. Bigger."
	if v.briefEd.Source() != want {
		t.Fatalf("typed brief = %q", v.briefEd.Source())
	}
	v.briefSave.TriggerClick()
	waitPump(t, v.update, func() bool { return !v.briefSave.Base().IsVisible() })
	_, saved := briefCalls(fake)
	if len(saved) != 1 || saved[0] != "w-1|"+want {
		t.Fatalf("saves = %v, want one w-1|%s", saved, want)
	}
	if v.Ticket().Description != want || v.briefEd.IsDirty() {
		t.Fatalf("after save: bundle description %q, dirty %v", v.Ticket().Description, v.briefEd.IsDirty())
	}

	typeBrief(v, " Again.")
	v.briefEd.OnSave(v.briefEd.Path, v.briefEd.Source())
	waitPump(t, v.update, func() bool { return !v.briefEd.IsDirty() })
	if _, saved := briefCalls(fake); len(saved) != 2 || saved[1] != "w-1|"+want+" Again." {
		t.Fatalf("Ctrl+S saves = %v", saved)
	}
}

// A failed save shows the status message and keeps the edit and the button.
func TestDesignBoardView_SaveBriefFailure(t *testing.T) {
	v, fake, _ := testBoardView(t, widgetBundle())
	fake.mu.Lock()
	fake.saveErr = errors.New("server down")
	fake.mu.Unlock()
	typeBrief(v, " Bigger.")
	v.SaveBrief()
	waitPump(t, v.update, func() bool { return v.Status() != "" })
	if got := v.Status(); got != "saving the brief failed: server down" {
		t.Fatalf("status = %q", got)
	}
	if !v.briefEd.IsDirty() || !v.briefSave.Base().IsVisible() {
		t.Fatal("a failed save keeps the edit and Save brief")
	}
	if v.Ticket().Description != "A stat tile with a delta." {
		t.Fatalf("a failed save must not change the bundle: %q", v.Ticket().Description)
	}
}

// A refresh while the editor is dirty keeps the typed text; showing
// another ticket replaces it and clears the dirty state, and a late save
// result for the old ticket is dropped.
func TestDesignBoardView_RefreshKeepsTyping(t *testing.T) {
	v, fake, _ := testBoardView(t, widgetBundle())
	typeBrief(v, " typed")
	typed := v.briefEd.Source()
	fresh := widgetBundle()
	fresh.Description = "the server's newer description"
	v.SetBundle("w-1", fresh)
	if v.briefEd.Source() != typed || !v.briefEd.IsDirty() {
		t.Fatalf("SetBundle destroyed typing: %q", v.briefEd.Source())
	}
	fake.mu.Lock()
	fake.bundle = fresh
	fake.mu.Unlock()
	refreshed := false
	v.Refresh(func() { refreshed = true })
	waitPump(t, v.update, func() bool { return refreshed })
	if v.briefEd.Source() != typed || !v.briefEd.IsDirty() {
		t.Fatalf("Refresh destroyed typing: %q", v.briefEd.Source())
	}

	other := widgetBundle()
	other.TicketID, other.Description = "w-2", "another design"
	v.SetBundle(other.TicketID, other)
	if v.briefEd.Source() != "another design" || v.briefEd.IsDirty() || v.briefSave.Base().IsVisible() {
		t.Fatalf("another ticket must replace the brief: %q dirty %v", v.briefEd.Source(), v.briefEd.IsDirty())
	}

	// A save result that lands after the view moved on is dropped.
	if v.briefSavedLocked("w-1", "stale", nil) {
		t.Fatal("a late save result for another ticket must be dropped")
	}
	if v.Ticket().Description != "another design" {
		t.Fatalf("late save changed the shown bundle: %q", v.Ticket().Description)
	}

	v.SetBundle("", designs.Bundle{})
	if v.briefEd.Source() != "" || v.briefEd.IsDirty() {
		t.Fatal("clearing must empty the brief")
	}
}

// Revise with an unsaved brief saves it first, then revises; when the save
// fails Revise is not sent and the edit stays.
func TestDesignBoardView_ReviseSavesBriefFirst(t *testing.T) {
	v, fake, _ := testBoardView(t, widgetBundle())
	typeBrief(v, " Bigger.")
	v.reviseIn.SetText("bigger number")
	v.Revise()
	waitPump(t, v.update, func() bool { calls, _ := briefCalls(fake); return len(calls) == 2 })
	calls, saved := briefCalls(fake)
	if strings.Join(calls, ",") != "save,revise" || saved[0] != "w-1|A stat tile with a delta. Bigger." {
		t.Fatalf("calls = %v saves = %v, want save then revise", calls, saved)
	}

	v2, fake2, _ := testBoardView(t, widgetBundle())
	fake2.mu.Lock()
	fake2.saveErr = errors.New("server down")
	fake2.mu.Unlock()
	typeBrief(v2, " Bigger.")
	v2.reviseIn.SetText("bigger number")
	v2.Revise()
	waitPump(t, v2.update, func() bool { return v2.Status() != "" })
	// No signal exists: the assertion is that no revise call ever follows
	// the failed save.
	settle(t, v2.update)
	if calls, _ := briefCalls(fake2); strings.Join(calls, ",") != "save" {
		t.Fatalf("calls = %v, want the save only", calls)
	}
	if v2.Running() || !v2.reviseBtn.Base().IsVisible() || !v2.briefEd.IsDirty() {
		t.Fatal("a failed brief save leaves the view in review with the edit kept")
	}
	if got := v2.Status(); got != "saving the brief failed: server down" {
		t.Fatalf("status = %q", got)
	}
}
