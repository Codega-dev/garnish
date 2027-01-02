package pages

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/garnish/app/designs"
	"example.com/garnish/app/server/gql"
	"example.com/garnish/internal/testwait"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

type fakeLinkClient struct {
	mu     sync.Mutex
	rows   []designs.FileDesign
	byFile map[string][]designs.FileDesign // instead of rows
	byID   map[string]designs.FileDesign
	err    error
	calls  int
	repo   string
	file   string
	files  []designs.FileRequest
	fileFn func(designs.FileRequest) (string, error)
}

func (f *fakeLinkClient) ForFile(_ context.Context, repo, file string) ([]designs.FileDesign, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.repo, f.file = repo, file
	if f.err != nil {
		return nil, f.err
	}
	if f.byFile != nil {
		return f.byFile[file], nil
	}
	return f.rows, nil
}

func (f *fakeLinkClient) ByID(_ context.Context, id string) (designs.FileDesign, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return designs.FileDesign{}, f.err
	}
	if d, ok := f.byID[id]; ok {
		return d, nil
	}
	return designs.FileDesign{}, errors.New("no such design")
}

func (f *fakeLinkClient) File(_ context.Context, req designs.FileRequest) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.files = append(f.files, req)
	if f.fileFn != nil {
		return f.fileFn(req)
	}
	return "new-1", nil
}

func seedGlimmerFile(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("package pages\n\ntype Home struct{}\n\nfunc (h *Home) Build() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func linkDesigner(t *testing.T, dir string, fc *fakeLinkClient) *Designer {
	t.Helper()
	gql.SetProjectDir(dir)
	t.Cleanup(func() { gql.SetProjectDir("") })
	d := newTestDesigner(t)
	d.linkClient = fc
	return d
}

func waitLink(t *testing.T, d *Designer, what string, cond func() bool) {
	t.Helper()
	testwait.UntilDo(t, 2*time.Second, what, d.drainUI, func() bool {
		return d.linkShown && cond()
	})
}

func linkText(t *testing.T, d *Designer) string {
	t.Helper()
	_, lbl, _ := d.linkBar()
	if lbl == nil {
		t.Fatal("no designer-link-text")
	}
	return lbl.Text
}

func TestDesigner_LinkBarDeclaredAndHidden(t *testing.T) {
	d := newTestDesigner(t)
	row, lbl, btn := d.linkBar()
	if row == nil || lbl == nil || btn == nil {
		t.Fatal("designer-link, designer-link-text or designer-link-action missing")
	}
	slot := core.FindByID(d, "canvas-slot")
	if slot == nil {
		t.Fatal("no canvas-slot")
	}
	last := slot.Children()[len(slot.Children())-1]
	if last != core.Widget(row) {
		t.Fatalf("designer-link is not the last child of canvas-slot")
	}
	if row.IsVisible() {
		t.Fatal("link bar visible with the boot untitled tab")
	}
	// No tab open: hide every tab.
	for d.canvasTabs.Stack().Count() > 0 {
		d.removeCanvasTab(0)
	}
	if d.canvas != nil || row.IsVisible() {
		t.Fatal("link bar visible with no tab open")
	}
}

func TestDesigner_LinkBarHiddenOutsideProject(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(t.TempDir(), "x.glimmer.go")
	seedGlimmerFile(t, outside)
	fc := &fakeLinkClient{}
	d := linkDesigner(t, dir, fc)
	d.OpenCanvasTab(outside)
	if d.linkShown {
		t.Fatal("link bar shown for a file outside the project")
	}
	if fc.calls != 0 {
		t.Fatalf("lookup ran %d times for an outside file", fc.calls)
	}
}

func TestDesigner_LinkBarFileStates(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "pages", "home.glimmer.go")
	seedGlimmerFile(t, path)
	fc := &fakeLinkClient{rows: []designs.FileDesign{{ID: "d-1", Name: "Home", State: "review"}}}
	d := linkDesigner(t, dir, fc)
	d.OpenCanvasTab(path)
	waitLink(t, d, "design named", func() bool { return linkText(t, d) == "Design: Home · review" })
	if _, _, btn := d.linkBar(); btn.Text != "Open design" {
		t.Fatalf("button = %q, want Open design", btn.Text)
	}
	if fc.repo != strings.ToLower(filepath.Base(dir)) || fc.file != "pages/home.glimmer.go" {
		t.Fatalf("lookup repo/file = %q %q", fc.repo, fc.file)
	}
	// Done-only designs read as no design.
	fc.rows = []designs.FileDesign{{ID: "d-2", Name: "Old", State: "done"}}
	d.refreshLinkBar()
	waitLink(t, d, "no design", func() bool { return linkText(t, d) == "No design for this file" })
	if _, _, btn := d.linkBar(); btn.Text != "Start design" {
		t.Fatalf("button = %q, want Start design", btn.Text)
	}
	// Lookup error: label, no button.
	fc.err = errors.New("boom")
	d.refreshLinkBar()
	waitLink(t, d, "error", func() bool { return strings.HasPrefix(linkText(t, d), "Could not look up") })
	if _, _, btn := d.linkBar(); btn.IsVisible() {
		t.Fatal("button visible after a lookup error")
	}
}

func TestDesigner_LinkBarStaleResultDropped(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "pages", "a.glimmer.go")
	b := filepath.Join(dir, "pages", "b.glimmer.go")
	seedGlimmerFile(t, a)
	seedGlimmerFile(t, b)
	fc := &fakeLinkClient{rows: []designs.FileDesign{{ID: "d-1", Name: "A", State: "review"}}}
	d := linkDesigner(t, dir, fc)
	d.OpenCanvasTab(a)
	// Switch away before the lookup lands, with B's answer ready.
	fc.rows = []designs.FileDesign{{ID: "d-2", Name: "B", State: "review"}}
	d.OpenCanvasTab(b)
	// The stale A result must not name A; the bar names B's design only.
	testwait.UntilDo(t, 2*time.Second, "B named", d.drainUI, func() bool {
		return d.linkShown && linkText(t, d) == "Design: B · review"
	})
}

func TestDesigner_LinkBarPollsWhileDesigning(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "widgets", "tile.glimmer.go")
	seedGlimmerFile(t, path)
	fc := &fakeLinkClient{rows: []designs.FileDesign{{ID: "d-1", Name: "Tile", State: "designing"}}}
	d := linkDesigner(t, dir, fc)
	d.OpenCanvasTab(path)
	waitLink(t, d, "designing", func() bool { return linkText(t, d) == "Design: Tile · designing" })
	if d.linkState != "designing" {
		t.Fatalf("linkState = %q, want designing", d.linkState)
	}
	d.linkNextPoll = time.Now()
	d.pollLinkBar()
	if fc.calls < 2 {
		t.Fatalf("poll did not re-lookup (calls %d)", fc.calls)
	}
	fc.rows = []designs.FileDesign{{ID: "d-1", Name: "Tile", State: "review"}}
	d.linkNextPoll = time.Now()
	d.pollLinkBar()
	waitLink(t, d, "review", func() bool { return linkText(t, d) == "Design: Tile · review" })
	if d.linkState != "" {
		t.Fatalf("linkState = %q, want cleared in review", d.linkState)
	}
}

func TestDesigner_LinkBarDesignTab(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cards", "tile.glimmer.go")
	seedGlimmerFile(t, path)
	fc := &fakeLinkClient{byID: map[string]designs.FileDesign{
		"d-1": {ID: "d-1", Name: "Tile", Repo: strings.ToLower(filepath.Base(dir)), File: "cards/tile.glimmer.go"},
		"d-2": {ID: "d-2", Name: "Other", Repo: "other", File: "cards/tile.glimmer.go"},
		"d-3": {ID: "d-3", Name: "Missing", Repo: strings.ToLower(filepath.Base(dir)), File: "cards/nope.glimmer.go"},
		"d-4": {ID: "d-4", Name: "NoFile", Repo: strings.ToLower(filepath.Base(dir))},
	}}
	d := linkDesigner(t, dir, fc)
	open := func(id string) {
		d.OpenDesignTab(id, designTestRow(id, "Tile", "card", "review"))
		d.linkDesignID = id
		d.refreshLinkBar()
	}
	open("d-1")
	waitLink(t, d, "file named", func() bool { return linkText(t, d) == "File: cards/tile.glimmer.go" })
	if _, _, btn := d.linkBar(); btn.Text != "Open file" {
		t.Fatalf("button = %q, want Open file", btn.Text)
	}
	d.linkActionFn()
	if d.ActivePath() != path {
		t.Fatalf("Open file selected %q, want %q", d.ActivePath(), path)
	}
	open("d-2")
	testwait.UntilDo(t, 2*time.Second, "hidden for other repo", d.drainUI, func() bool { return !d.linkShown })
	open("d-3")
	testwait.UntilDo(t, 2*time.Second, "hidden for missing file", d.drainUI, func() bool { return !d.linkShown })
	open("d-4")
	testwait.UntilDo(t, 2*time.Second, "hidden for no file", d.drainUI, func() bool { return !d.linkShown })
}

func TestDesigner_StartDesignDialog(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "pages", "home.glimmer.go")
	seedGlimmerFile(t, path)
	fc := &fakeLinkClient{rows: nil}
	d := linkDesigner(t, dir, fc)
	d.OpenCanvasTab(path)
	d.showStartDesignDialog(strings.ToLower(filepath.Base(dir)), "pages/home.glimmer.go")
	name, _ := core.FindByID(d.linkStartDialog, "start-design-name").(*inputs.TextInput)
	if name == nil || name.Text() != "home" {
		t.Fatalf("prefilled name = %v, want home", name)
	}
	// Empty name: no call.
	name.SetText("   ")
	errLbl := core.FindByID(d.linkStartDialog, "start-design-error").(*inputs.Label)
	_, _, _ = errLbl, name, fc
	d.startDesign(d.linkStartDialog, strings.ToLower(filepath.Base(dir)), "pages/home.glimmer.go", name, core.FindByID(d.linkStartDialog, "start-design-brief").(*inputs.TextInput), errLbl)
	if errLbl.Text != "Name is required" || len(fc.files) != 0 {
		t.Fatalf("empty name: err=%q files=%d", errLbl.Text, len(fc.files))
	}
	// Kind mapping and success.
	for _, tc := range []struct{ file, kind string }{
		{"pages/x.glimmer.go", "page"},
		{"cards/x.glimmer.go", "card"},
		{"widgets/x.glimmer.go", "widget"},
	} {
		if got := linkKind(tc.file); got != tc.kind {
			t.Fatalf("linkKind(%q) = %q, want %q", tc.file, got, tc.kind)
		}
	}
	name.SetText("Home")
	brief := core.FindByID(d.linkStartDialog, "start-design-brief").(*inputs.TextInput)
	brief.SetText("a home")
	d.startDesign(d.linkStartDialog, strings.ToLower(filepath.Base(dir)), "pages/home.glimmer.go", name, brief, errLbl)
	testwait.UntilDo(t, 2*time.Second, "filed", d.drainUI, func() bool { return len(fc.files) == 1 })
	req := fc.files[0]
	if req.Name != "Home" || req.Brief != "a home" || req.Kind != "page" || req.File != "pages/home.glimmer.go" || req.Repo != strings.ToLower(filepath.Base(dir)) || !strings.Contains(req.Source, "package pages") {
		t.Fatalf("request = %+v", req)
	}
	testwait.UntilDo(t, 2*time.Second, "the dialog to close after success", d.drainUI, func() bool { return !d.linkStartDialog.IsOpen() })
	// A dirty canvas is saved before the call, and a failed save files
	// nothing: aim the canvas at a path saveDoc cannot write (its
	// directory does not exist) and file that path.
	fc.fileFn = nil
	before := len(fc.files)
	bad := filepath.Join(dir, "nope", "bad.glimmer.go")
	if c := d.canvas; c != nil {
		c.Path = bad
		c.FireMutate()
	}
	name3 := core.FindByID(d.linkStartDialog, "start-design-name").(*inputs.TextInput)
	brief3 := core.FindByID(d.linkStartDialog, "start-design-brief").(*inputs.TextInput)
	err3 := core.FindByID(d.linkStartDialog, "start-design-error").(*inputs.Label)
	d.startDesign(d.linkStartDialog, strings.ToLower(filepath.Base(dir)), "nope/bad.glimmer.go", name3, brief3, err3)
	if len(fc.files) != before || !strings.Contains(err3.Text, "Save failed") {
		t.Fatalf("failed save: files=%d err=%q", len(fc.files), err3.Text)
	}
	// Refusal keeps the dialog open showing the text.
	fc.fileFn = func(designs.FileRequest) (string, error) { return "", errors.New("refused: already filed") }
	d.showStartDesignDialog(strings.ToLower(filepath.Base(dir)), "pages/home.glimmer.go")
	name2 := core.FindByID(d.linkStartDialog, "start-design-name").(*inputs.TextInput)
	brief2 := core.FindByID(d.linkStartDialog, "start-design-brief").(*inputs.TextInput)
	err2 := core.FindByID(d.linkStartDialog, "start-design-error").(*inputs.Label)
	d.startDesign(d.linkStartDialog, strings.ToLower(filepath.Base(dir)), "pages/home.glimmer.go", name2, brief2, err2)
	testwait.UntilDo(t, 2*time.Second, "refusal", d.drainUI, func() bool { return err2.Text == "refused: already filed" })
	if !d.linkStartDialog.IsOpen() {
		t.Fatal("dialog closed on refusal")
	}
}

// A file without a design has nothing to annotate, but it is still the page that the
// person edits: the lookup's answer must not take it off the canvas.
func TestDesigner_FileWithoutDesignKeepsItsPage(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "pages", "home.glimmer.go")
	seedGlimmerFile(t, path)
	d := linkDesigner(t, dir, &fakeLinkClient{})
	d.OpenCanvasTab(path)
	waitLink(t, d, "no design", func() bool { return linkText(t, d) == "No design for this file" })
	if d.canvas.Overlay().Content() == nil {
		t.Fatal("the canvas lost its page when the file turned out to have no design")
	}
}
