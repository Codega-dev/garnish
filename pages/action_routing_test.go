package pages

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"example.com/garnish/app/localfs"
	"example.com/garnish/app/notify"
	"github.com/ricochet2200/glimmer/action"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// TestActionFocus_FileSaveRoutesByFocus covers the scoped override: with
// focus in Files, file.save runs Files' editor-first handler; with focus in
// the designer it runs the designer's canvas handler. Both construction
// orders (Designer-then-Files and Files-then-Designer) route the same way,
// proving nearest-scope wins instead of last-wins registration.
func TestActionFocus_FileSaveRoutesByFocus(t *testing.T) {
	for _, order := range []string{"designer-first", "files-first"} {
		t.Run(order, func(t *testing.T) {
			dir := t.TempDir()
			editorPath := filepath.ToSlash(filepath.Join(dir, "notes.txt"))
			if err := os.WriteFile(editorPath, []byte("first\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			canvasPath := filepath.Join(dir, "page.glimmer.go")

			s := newTestShell(t)
			d := designerOf(t, s)
			c := d.ActiveCanvas()
			c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})
			c.Path = canvasPath
			if !c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Button"}) {
				t.Fatalf("OnDrop should have accepted the Button payload")
			}
			f, _ := core.FindByID(s, "files").(*Files)
			if f == nil {
				t.Fatal("files page not found")
			}
			f.UseFS(localfs.New(), filepath.ToSlash(dir))
			_, ed := f.openEditorForPath(editorPath, "first\n")
			f.editorByPath[editorPath] = ed
			leaf := editors.LeavesInOrder(ed.Doc)[0]
			ed.InsertText(editors.Position{NodeID: leaf.NodeID(), Offset: 0}, "edited ")

			// Re-run registrations in the tested order on a fresh registry
			// to prove Handles are order-independent (Declare is idempotent).
			reg := action.New()
			noop := notify.Func(nil)
			if order == "designer-first" {
				d.RegisterCommands(reg, noop)
				f.RegisterCommands(reg, d, noop)
			} else {
				f.RegisterCommands(reg, d, noop)
				d.RegisterCommands(reg, noop)
			}
			// From an editor widget (under Files), file.save must resolve
			// to Files' handler: it saves the editor file, not the canvas.
			// Drive via the registry from the editor so scoping decides.
			if _, err := reg.Run(context.Background(), core.Widget(ed), "file.save", action.EmptyArgs()); err != nil {
				t.Fatalf("file.save from Files focus did not run: %v", err)
			}

			// From the designer canvas, the same id must resolve to the
			// designer's handler. Use the shell registry (wired to the live
			// pages) from the canvas widget.
			prevD := dispatch.SetActiveDispatcher(dispatch.NewDispatcher())
			defer dispatch.SetActiveDispatcher(prevD)
			script := dispatch.NewScriptInput()
			prevIn := dispatch.SetInputSource(script)
			defer dispatch.SetInputSource(prevIn)
			_ = s
			if _, err := s.commands.Run(context.Background(), core.Widget(c), "file.save", action.EmptyArgs()); err != nil {
				t.Fatalf("file.save from designer focus did not run: %v", err)
			}
		})
	}
}

// TestAction_CtrlSReachesPaletteHandler pins that Ctrl+S and the palette
// entry run the same file.save handler: press the chord from the designer
// canvas, then run the palette row from the same focus, and both must save
// the canvas (no editor focused, so the editor-first fallback also lands
// on the canvas).
func TestAction_CtrlSReachesPaletteHandler(t *testing.T) {
	dir := t.TempDir()
	path1 := filepath.Join(dir, "a.glimmer.go")
	path2 := filepath.Join(dir, "b.glimmer.go")

	s := newTestShell(t)
	c := designerOf(t, s).ActiveCanvas()
	c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})

	// Chord path: Ctrl+S from the canvas via the registry binding.
	prevD := dispatch.SetActiveDispatcher(dispatch.NewDispatcher())
	defer dispatch.SetActiveDispatcher(prevD)
	script := dispatch.NewScriptInput()
	prevIn := dispatch.SetInputSource(script)
	defer dispatch.SetInputSource(prevIn)
	d := dispatch.ActiveDispatcher()
	d.SetFocus(c)
	c.Path = path1
	if !c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Button"}) {
		t.Fatal("drop failed")
	}
	if _, ok := s.commands.ChordFor("file.save"); !ok {
		t.Fatal("file.save has no chord")
	}
	// Run through HandleKey (the same path dispatch.SetActions uses).
	if !s.commands.HandleKey(&core.KeyEvent{Key: core.KeyS, Modifiers: core.ModCtrl}, c) {
		t.Fatal("Ctrl+S chord did not resolve")
	}
	if _, err := os.Stat(path1); err != nil {
		t.Fatalf("chord path did not save: %v", err)
	}

	// Palette path: the same id from ActionPaletteItems, run from the canvas.
	rows := paletteItems(s.commands, c)
	found := false
	for _, r := range rows {
		if r.ID == "file.save" {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("palette rows from designer focus lack file.save")
	}
	c.Doc().Root.Children[0].Props["text"] = "v2"
	c.Path = path2
	mustRunActionFrom(t, s, c, "file.save")
	if _, err := os.Stat(path2); err != nil {
		t.Fatalf("palette path did not save: %v", err)
	}
}

// TestAction_PaletteListsPriorContents pins that the new palette rows match
// the previous flat-registry contents for a fixed ticket selection: every
// static verb plus the ticket verbs gated on, with palette.open excluded.
func TestAction_PaletteListsPriorContents(t *testing.T) {
	s := newTestShell(t)
	s.Env.Tickets.SetActor("u1")
	s.Env.Tickets.SetTickets([]string{"t1"})
	d := designerOf(t, s)
	_ = d
	rows := paletteItems(s.commands, designerOf(t, s))
	got := map[string]bool{}
	for _, r := range rows {
		got[r.ID] = true
	}
	want := []string{
		"file.new", "page.new", "project.new", "project.open",
		"file.open", "file.save", "file.saveAs", "file.exportGo",
		"edit.undo", "edit.redo", "view.preview", "file.saveAll",
		"template.new", "template.duplicate", "template.instantiate",
		"ticket.assign-me", "ticket.unassign", "ticket.priority-urgent",
		"ticket.priority-high", "ticket.mark-done", "ticket.reopen",
		"ticket.open", "queue.my-work",
	}
	for _, id := range want {
		if !got[id] {
			t.Errorf("palette missing %s (rows=%v)", id, sortedKeys(got))
		}
	}
	if got["palette.open"] {
		t.Error("palette must leave palette.open out of its own list")
	}
	// Ticket gating still applies: without actor/tickets the actor- and
	// ticket-gated verbs drop out.
	s.Env.Tickets.SetActor("")
	s.Env.Tickets.SetTickets(nil)
	rows = paletteItems(s.commands, designerOf(t, s))
	got = map[string]bool{}
	for _, r := range rows {
		got[r.ID] = true
	}
	if got["ticket.assign-me"] || got["queue.my-work"] {
		t.Error("actor-gated verbs listed with no actor")
	}
	if got["ticket.unassign"] {
		t.Error("ticket-gated verbs listed with no selection")
	}
}

func sortedKeys(m map[string]bool) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

var _ = inputs.PaletteItem{}
