package pages

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"example.com/garnish/app/designs"
	"example.com/garnish/app/heldedits"
	"github.com/ricochet2200/glimmer/render"
)

// "Send for a round" and "Start design" save as Save does: they merge what somebody else
// wrote, and send nothing when the person has to choose first.
func sendThatClashes(t *testing.T, w *web) {
	fc := &fakeLinkClient{rows: []designs.FileDesign{{ID: "d-1", Name: "Home", State: "review"}}}
	sc := &fakeSendClient{bundle: designs.Bundle{TicketID: "d-1", Name: "Home", State: "review"}}
	w.d.linkClient, w.d.sendClient = fc, sc
	defer func() { w.d.linkClient, w.d.sendClient = nil, nil }()
	until := func(what string, cond func() bool) {
		t.Helper()
		w.until(what, func() bool { w.d.drainUI(); return cond() }) // the Designer may not be the page in front
	}
	w.openLab()
	w.Layout(render.Rect{W: 1280, H: 800})
	c := w.tab()
	files := w.server.dialog("server-files-dialog")
	disk := func() string {
		b, _ := os.ReadFile(c.Path)
		return string(b)
	}
	other := func(node, text string) {
		was := c.Doc().FindByID(node).Props["text"].(string)
		w.d.tabs.step(func() error { return os.WriteFile(c.Path, []byte(strings.Replace(disk(), was, text, 1)), 0o644) })
	}
	sent := func() int {
		sc.mu.Lock()
		defer sc.mu.Unlock()
		return sc.calls
	}
	inReview := func() bool { fn := w.d.activeFileNotes(); return fn != nil && fn.IsReview() }
	until("the design", inReview)
	fc.mu.Lock()
	if fc.repo != "lab" || fc.file != "pages/main_widget.glimmer.go" {
		t.Errorf("looked for the design of %q in %q", fc.file, fc.repo)
	}
	fc.mu.Unlock()

	other(homeLabel, "Theirs")
	w.edit(homeLabel, "Mine")
	w.d.sendForRound()
	if !files.IsOpen() || !c.IsDirty() || !strings.Contains(disk(), `"Theirs"`) || !strings.Contains(w.notes(), "saving the file failed") {
		t.Errorf("send: dialog open %v, dirty %v, notes %q\n%s", files.IsOpen(), c.IsDirty(), w.notes(), disk())
	}
	w.server.settle(true)
	if sent() != 0 {
		t.Error("the round was sent although the save was refused")
	}

	other(settingsLabel, "Theirs too")
	w.edit(homeLabel, "Mine too")
	until("the design", inReview)
	w.d.sendForRound()
	until("the round", func() bool { return sent() == 1 })
	if !strings.Contains(sc.source, `"Mine too"`) || !strings.Contains(sc.source, `"Theirs too"`) || c.IsDirty() || files.IsOpen() {
		t.Errorf("dirty %v, dialog open %v, sent:\n%s", c.IsDirty(), files.IsOpen(), sc.source)
	}
	// The tab comes from what was sent, so the next save is about nobody else's work.
	w.edit(homeLabel, "Mine later")
	if w.save(); files.IsOpen() || c.IsDirty() || !strings.Contains(disk(), `"Theirs too"`) {
		t.Errorf("the next save: dialog open %v, dirty %v", files.IsOpen(), c.IsDirty())
	}

	start := func() {
		w.d.showStartDesignDialog("lab", "pages/main_widget.glimmer.go")
		w.d.confirmStartDesign()
	}
	filed := func() []designs.FileRequest {
		fc.mu.Lock()
		defer fc.mu.Unlock()
		return fc.files
	}
	other(homeLabel, "Theirs at last")
	w.edit(homeLabel, "Mine at last")
	start()
	if !files.IsOpen() || w.d.linkStartDialog.IsOpen() || !c.IsDirty() || !strings.Contains(disk(), `"Theirs at last"`) {
		t.Errorf("start: question %v, own dialog %v, dirty %v", files.IsOpen(), w.d.linkStartDialog.IsOpen(), c.IsDirty())
	}
	w.server.settle(true)
	if len(filed()) != 0 {
		t.Error("the design was filed although the save was refused")
	}
	w.edit(homeLabel, "Mine again")
	start()
	until("the design to be filed", func() bool { return len(filed()) == 1 })
	if r := filed()[0]; r.Repo != "lab" || r.Project != "lab" || !strings.Contains(r.Source, `"Mine again"`) || c.IsDirty() {
		t.Errorf("filed as %q of %q, dirty %v", r.Repo, r.Project, c.IsDirty())
	}
	until("its dialog to close", func() bool { return !w.d.linkStartDialog.IsOpen() })
}

func TestLinkRepo(t *testing.T) {
	d := &Designer{}
	if got := d.linkRepo("/home/x/Orders"); got != "orders" {
		t.Errorf("on the desktop %q", got)
	}
	folder := ""
	d.tabs = newTabFiles(nil, nil)
	d.tabs.folder = func() string { return folder }
	for of, want := range map[string]string{"": ".", "a/orders": "a/orders", "b/Orders": "b/orders"} {
		folder = of
		if got := d.linkRepo("/repo/0a1b2c/lab"); got != want {
			t.Errorf("for the folder %q it is %q", of, got)
		}
	}
}

// A project that is the whole repository is known by its name, as its checkout is.
func TestLinkRepo_WholeRepository(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, projectMarkerName), []byte(`{"version":1,"name":"Garnish"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	d := &Designer{tabs: newTabFiles(nil, nil)}
	if got := d.linkRepo(dir); got != "garnish" {
		t.Errorf("linkRepo = %q", got)
	}
}

// Edits that were held, came back and were edited on are held once when the sign-in ends:
// a page that is closed right then does not bring back the older ones.
func TestServerProject_OlderEditsGoAtOnce(t *testing.T) {
	overlays(t)
	w := newWeb(t, "ann")
	w.signIn("ann")
	w.openLab()
	w.edit(homeLabel, "Older")
	w.noSignIn()
	w.signIn("ann")
	w.until("the edits", func() bool { return w.entry() != nil && w.entry().IsDirty() })
	w.edit(homeLabel, "Newer")
	w.key("")
	w.Update()
	held := heldedits.Of(&w.store, "id of ann")
	if w.gone || len(held) != 1 || !strings.Contains(string(held[0].Mine[held[0].Page]), `"Newer"`) {
		t.Errorf("gone %v, held %d", w.gone, len(held))
	}
	w.until("the page to go", func() bool { return w.gone })
	if n := len(heldedits.Of(&w.store, "id of ann")); n != 1 {
		t.Errorf("held then %d", n)
	}
}

// A server that does not answer does not keep the page of an ended sign-in there.
func TestServerProject_EndsWhileSigningIn(t *testing.T) {
	overlays(t)
	w := newWeb(t, "ann")
	var asked atomic.Bool
	w.server.seam.who = func(ctx context.Context, _ string) (string, error) {
		asked.Store(true)
		<-ctx.Done()
		return "", ctx.Err()
	}
	w.until("the sign-in", asked.Load)
	w.key("bea")
	w.until("the page to go", func() bool { return w.gone })
	if notes := w.notes(); strings.Contains(notes, "Could not open") {
		t.Errorf("notes %q", notes)
	}
}

// Changes are held, and a tab has an edit that is not saved when the sign-in ends. The page
// must not send them to find out which draft the edit is of: they wait for the person, and so
// does the edit.
func TestServerProject_EndsWithHeldChanges(t *testing.T) {
	for name, hold := range map[string]func(*testing.T, *web){
		"the draft is gone": func(t *testing.T, w *web) {
			w.edit(settingsLabel, "Saved")
			w.save()
			w.bar("Saved to draft")
			w.omni.Discard(w.draft())
			w.server.host.Focused()
			w.bar("The draft is gone")
		},
		"nobody can tell": func(t *testing.T, w *web) { w.nobodyCanTell("lab/copied.json") },
	} {
		t.Run(name, func(t *testing.T) {
			overlays(t)
			w := newWeb(t, "ann")
			w.signIn("ann")
			w.openLab()
			hold(t, w)
			w.edit(homeLabel, "Mine")
			w.noSignIn()
			if ds := w.omni.Drafts(); len(ds) > 0 || w.server.left.Kept.Changes != 1 {
				t.Fatalf("drafts %v, kept %+v", ds, w.server.left.Kept)
			}
			w.signIn("ann")
			w.until("the edit", func() bool { return w.entry() != nil && w.entry().IsDirty() })
			if got := w.text(w.entry(), homeLabel); got != "Mine" || len(w.omni.Drafts()) > 0 {
				t.Errorf("the edit is %q, drafts %v", got, w.omni.Drafts())
			}
		})
	}
}
