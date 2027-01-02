package docpage

import (
	"context"
	"errors"
	"image"
	"io/fs"
	"strings"
	"testing"

	"example.com/garnish/app/collab"
	"example.com/garnish/app/notify"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// memPage is a wired page over an in-memory backend holding contents, with
// every note collected.
func memPage(t *testing.T, contents map[string]string, opts Options) (*Page, *files.MemFS, *[]notify.Note) {
	t.Helper()
	mem := files.NewMemFS()
	if err := mem.Seed(contents); err != nil {
		t.Fatal(err)
	}
	p, notes := pageOver(t, mem, opts)
	return p, mem, notes
}

func pageOver(t *testing.T, backend files.FS, opts Options) (*Page, *[]notify.Note) {
	t.Helper()
	p := unmountAtEnd(t, New())
	p.Options = opts
	p.UseFS(backend, "/")
	var notes []notify.Note
	p.Wire(func(n notify.Note) { notes = append(notes, n) })
	p.Layout(render.Rect{X: 0, Y: 0, W: 1000, H: 700})
	t.Cleanup(p.CloseAllEditors)
	return p, &notes
}

func typeInto(t *testing.T, ed *editors.Editor, text string) {
	t.Helper()
	ed.InsertText(editors.FirstPosition(ed.Doc), text)
	if !ed.IsDirty() {
		t.Fatalf("typing %q left the editor clean", text)
	}
}

func read(t *testing.T, fsys files.FS, path string) string {
	t.Helper()
	var out string
	fsys.ReadFile(path, "", func(b []byte, err error) {
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		out = string(b)
	})
	return out
}

func noteOn(notes []notify.Note, topic string) (notify.Note, bool) {
	for i := len(notes) - 1; i >= 0; i-- {
		if notes[i].Topic == topic {
			return notes[i], true
		}
	}
	return notify.Note{}, false
}

// Wire without a backend opens on an empty in-memory one.
func TestWireWithoutABackendIsAnEmptyPage(t *testing.T) {
	p := unmountAtEnd(t, New())
	p.Wire(nil)
	p.OpenPath("/nope.md")
	if !p.alert.Open || len(p.OpenPaths()) != 0 {
		t.Errorf("alert open = %v, tabs = %v; want the read failure and no tab", p.alert.Open, p.OpenPaths())
	}
}

func TestCollabChannel(t *testing.T) {
	channels := func(name func(string) string) []string {
		p := unmountAtEnd(t, New())
		p.Options.CollabChannel = name
		mem := files.NewMemFS()
		if err := mem.Seed(map[string]string{"/a.md": "hello"}); err != nil {
			t.Fatal(err)
		}
		p.UseFS(mem, "/")
		p.UseCollab(&fakeCollabRelay{subs: map[string][]func(collab.Event){}}, stubCollabExec{})
		p.Wire(nil)
		p.OpenPath("/a.md")
		defer p.CloseAllEditors()
		var out []string
		for _, s := range p.collabSessions {
			out = append(out, s.Channel())
		}
		return out
	}
	for _, tc := range []struct {
		name string
		hook func(string) string
		want string
	}{
		{"default", nil, "doc./a.md"},
		{"host", func(path string) string { return "draft7." + path }, "draft7./a.md"},
		{"empty answer", func(string) string { return "" }, "doc./a.md"},
	} {
		if got := channels(tc.hook); len(got) != 1 || got[0] != collab.ChannelName(tc.want) {
			t.Errorf("%s: channels = %q, want [%s]", tc.name, got, tc.want)
		}
	}
}

func TestExtraRoots(t *testing.T) {
	plain, _, _ := memPage(t, nil, Options{})
	if got := plain.explorerRoots(); len(got) != 1 || got[0].Path != "/" {
		t.Errorf("default roots = %+v, want the backend's own", got)
	}
	var asked []string
	p, _, _ := memPage(t, nil, Options{ExtraRoots: func(root string) []files.Root {
		asked = append(asked, root)
		return []files.Root{{Path: "/shared", Label: "Shared"}}
	}})
	if got := p.explorerRoots(); len(got) != 2 || got[1].Label != "Shared" {
		t.Errorf("roots = %+v, want the extra one second", got)
	}
	p.Rebind(files.NewMemFS(), "/other")
	if last := asked[len(asked)-1]; last != "/other" {
		t.Errorf("after Rebind the hook was asked about %q", last)
	}
}

func TestOpeners(t *testing.T) {
	contents := map[string]string{"/a.go": "package a\n"}
	plain, _, _ := memPage(t, contents, Options{})
	plain.OpenPath("/a.go")
	if kind := plain.EditorAt("/a.go").Flavor.Name(); kind != (editors.PlainTextFlavor{}).Name() {
		t.Errorf("default .go flavor = %q, want plain text", kind)
	}
	var gotID string
	p, mem, _ := memPage(t, contents, Options{Openers: map[string]Opener{
		".go": func(p *Page, id, path, src string) (core.Widget, *editors.Editor) {
			gotID = id
			pane := NewEditorTabPane(id)
			ed := pane.Editor()
			ed.SetFlavor(editors.RichTextFlavor{})
			ed.Reload(src)
			p.Adopt(path, ed, pane.Toolbar())
			return pane, ed
		},
	}})
	p.OpenPath("/a.go")
	ed := p.EditorAt("/a.go")
	if gotID != "editor-/a.go" || ed == nil || ed.Path != "/a.go" {
		t.Fatalf("opener got id %q, editor %+v", gotID, ed)
	}
	// An adopted editor saves through the page's backend.
	typeInto(t, ed, "// x ")
	ed.OnSave(ed.Path, ed.Source())
	if got := read(t, mem, "/a.go"); !strings.HasPrefix(got, "// x ") {
		t.Errorf("saved %q, want the edit", got)
	}
	// A panicking opener is an open error.
	p.Options.Openers[".go"] = func(*Page, string, string, string) (core.Widget, *editors.Editor) { panic("boom") }
	p.CloseAllEditors()
	p.OpenPath("/a.go")
	if !p.alert.Open || !strings.Contains(p.alert.BodyText(), "boom") {
		t.Errorf("alert = %q, want the panic", p.alert.BodyText())
	}
}

type fixedLinks struct{}

func (fixedLinks) SuggestLinks(string, int) []editors.LinkSuggestion { return nil }

func TestConfigureMarkdown(t *testing.T) {
	const src = "---\ntitle: Hi\n---\n\nbody"
	contents := map[string]string{"/a.md": src, "/b.txt": "x"}

	plain, _, _ := memPage(t, contents, Options{})
	plain.OpenPath("/a.md")
	ed := plain.EditorAt("/a.md")
	fl := ed.Flavor.(editors.MarkdownFlavor)
	if fl.Links != nil || fl.FrontMatter || !fl.StrikeCompletedTasks || fl.OnLoadImage == nil || len(ed.Validators) != 0 {
		t.Errorf("default flavor = %+v with %d validators, want the page's own defaults", fl, len(ed.Validators))
	}
	if pane := core.FindByID(plain, "editor-/a.md").(*ProseTabPane); pane.Meta().IsVisible() {
		t.Error("the front-matter panel shows without a host asking for it")
	}

	var paths []string
	stored := false
	p, _, _ := memPage(t, contents, Options{ConfigureMarkdown: func(m MarkdownSetup) {
		paths = append(paths, m.Path)
		m.Flavor.Links = fixedLinks{}
		m.Flavor.FrontMatter = true
		m.Editor.AddValidator(func(context.Context, editors.Node) []editors.Diagnostic { return nil })
		m.Editor.OnInsertImage = func([]byte, string) (string, error) { stored = true; return "x.png", nil }
		m.Meta.SetVisible(true)
	}})
	p.OpenPath("/a.md")
	p.OpenPath("/b.txt")
	if len(paths) != 1 || paths[0] != "/a.md" {
		t.Fatalf("hook ran for %q, want the markdown file alone", paths)
	}
	ed = p.EditorAt("/a.md")
	fl = ed.Flavor.(editors.MarkdownFlavor)
	if fl.Links == nil || !fl.FrontMatter || len(ed.Validators) != 1 {
		t.Errorf("the hook's settings did not reach the editor: %+v, %d validators", fl, len(ed.Validators))
	}
	// The settings were there when the text was parsed.
	if editors.MetaOf(ed.Doc) == nil {
		t.Error("front matter was not parsed")
	}
	if _, err := ed.OnInsertImage(nil, "png"); err != nil || !stored {
		t.Error("the page replaced the host's image store")
	}
	pane := core.FindByID(p, "editor-/a.md").(*ProseTabPane)
	if pane.Meta().ReadOnly() {
		t.Error("the front-matter panel is not bound to the editor")
	}
	if got := ed.Source(); got != src {
		t.Errorf("Source() = %q, want the file unchanged", got)
	}
}

func TestActivePathAndOpenPath(t *testing.T) {
	contents := map[string]string{"/a.txt": "a", "/b.txt": "b"}
	var seen []string
	p, _, _ := memPage(t, contents, Options{OnActivePath: func(path string) { seen = append(seen, path) }})
	if p.ActivePath() != "" {
		t.Errorf("ActivePath = %q before any open", p.ActivePath())
	}
	p.OpenPath("/a.txt")
	p.OpenPath("/b.txt")
	p.OpenPath("/a.txt") // already open: its tab comes to the front
	if got := p.OpenPaths(); !equalStrings(got, []string{"/a.txt", "/b.txt"}) {
		t.Errorf("open = %q, want one tab a file", got)
	}
	p.closeEditorTab(0)
	p.closeEditorTab(0)
	want := []string{"/a.txt", "/b.txt", "/a.txt", "/b.txt", ""}
	if !equalStrings(seen, want) {
		t.Errorf("host heard %q, want %q", seen, want)
	}

	// Default: no hook, and the getter still answers.
	plain, _, _ := memPage(t, contents, Options{})
	plain.OpenPath("/b.txt")
	if plain.ActivePath() != "/b.txt" {
		t.Errorf("ActivePath = %q", plain.ActivePath())
	}
}

// A deep link can arrive before the page is wired.
func TestOpenPathBeforeWire(t *testing.T) {
	mem := files.NewMemFS()
	if err := mem.Seed(map[string]string{"/a.txt": "a"}); err != nil {
		t.Fatal(err)
	}
	p := unmountAtEnd(t, New())
	p.UseFS(mem, "/")
	p.OpenPath("/a.txt")
	p.Wire(nil)
	if p.ActivePath() != "/a.txt" {
		t.Errorf("ActivePath = %q, want the waiting path", p.ActivePath())
	}
}

// slowFS holds each read until the test releases it.
type slowFS struct {
	*files.MemFS
	reads []func()
}

func (s *slowFS) ReadFile(p string, ref files.Ref, done func([]byte, error)) {
	s.reads = append(s.reads, func() { s.MemFS.ReadFile(p, ref, done) })
}

func TestOpenPathTwiceBeforeTheReadIsOneTab(t *testing.T) {
	slow := &slowFS{MemFS: files.NewMemFS()}
	if err := slow.Seed(map[string]string{"/a.txt": "a"}); err != nil {
		t.Fatal(err)
	}
	p, _ := pageOver(t, slow, Options{})
	p.OpenPath("/a.txt")
	p.OpenPath("/a.txt")
	for _, r := range slow.reads {
		r()
	}
	if n := p.editorsTabs.Stack().Count(); n != 1 {
		t.Errorf("%d tabs, want 1", n)
	}
}

func TestHeader(t *testing.T) {
	p, _, _ := memPage(t, nil, Options{})
	h := p.Header()
	if h.IsVisible() || len(h.Children()) != 0 {
		t.Fatal("the header starts empty and hidden")
	}
	before := p.editorsTabs.Bounds()
	bar := inputs.NewLabel("draft-bar", "Draft 7")
	h.SetContent(bar)
	h.SetVisible(true)
	p.Layout(render.Rect{X: 0, Y: 0, W: 1000, H: 700})
	if bar.Bounds().H == 0 || bar.Bounds().Y >= p.editorsTabs.Bounds().Y {
		t.Errorf("bar at %+v, tabs at %+v; want the bar above", bar.Bounds(), p.editorsTabs.Bounds())
	}
	if p.editorsTabs.Bounds() == before {
		t.Error("the tabs did not move down for the bar")
	}
}

// batchFS is a Batcher that can refuse a batch.
type batchFS struct {
	*files.MemFS
	batches [][]files.BatchOp
	singles int
	result  files.BatchResult
	hold    bool
	done    func(files.BatchResult)
}

func (b *batchFS) WriteFile(p string, data []byte, done func(error)) {
	b.singles++
	b.MemFS.WriteFile(p, data, done)
}

func (b *batchFS) WriteBatch(ops []files.BatchOp, done func(files.BatchResult)) {
	b.batches = append(b.batches, ops)
	if b.hold {
		b.done = done
		return
	}
	done(b.result)
}

func openAndEdit(t *testing.T, p *Page, paths ...string) {
	t.Helper()
	for _, path := range paths {
		p.OpenPath(path)
		typeInto(t, p.EditorAt(path), "new ")
	}
}

func TestSaveAllInOneBatch(t *testing.T) {
	b := &batchFS{MemFS: files.NewMemFS()}
	if err := b.Seed(map[string]string{"/a.txt": "a", "/b.md": "b", "/c.txt": "c"}); err != nil {
		t.Fatal(err)
	}
	b.singles = 0
	p, notes := pageOver(t, b, Options{})
	openAndEdit(t, p, "/a.txt", "/b.md")
	p.OpenPath("/c.txt") // clean

	if ok, failed := p.SaveAll(); ok != 2 || failed != 0 {
		t.Errorf("SaveAll = %d, %d; want 2 saved", ok, failed)
	}
	if len(b.batches) != 1 || b.singles != 0 {
		t.Fatalf("%d batches and %d single writes, want one batch", len(b.batches), b.singles)
	}
	ops := b.batches[0]
	if len(ops) != 2 || ops[0].Path != "/a.txt" || string(ops[0].Data) != "new a" || ops[1].Path != "/b.md" {
		t.Errorf("ops = %+v", ops)
	}
	if n, _ := noteOn(*notes, "save:/a.txt"); n.Kind != notify.Success {
		t.Errorf("note = %+v, want Success", n)
	}
	// Nothing dirty: no empty batch.
	p.SaveAll()
	if len(b.batches) != 1 {
		t.Error("a clean page sent a batch")
	}
}

// A refused batch leaves every tab dirty; the file at fault shows its own
// error, the others say that nothing was saved.
func TestSaveAllRefusedBatchReachesEachTab(t *testing.T) {
	b := &batchFS{MemFS: files.NewMemFS(), result: files.BatchResult{
		Err:      errors.New("invalid"),
		PathErrs: map[string]error{"/a.txt": errors.New("no title")},
	}}
	if err := b.Seed(map[string]string{"/a.txt": "a", "/b.txt": "b"}); err != nil {
		t.Fatal(err)
	}
	p, notes := pageOver(t, b, Options{})
	openAndEdit(t, p, "/a.txt", "/b.txt")
	if ok, failed := p.SaveAll(); ok != 0 || failed != 2 {
		t.Errorf("SaveAll = %d, %d; want both failed", ok, failed)
	}
	if !p.EditorAt("/a.txt").IsDirty() || !p.EditorAt("/b.txt").IsDirty() {
		t.Error("a refused batch marked a tab saved")
	}
	a, _ := noteOn(*notes, "save:/a.txt")
	other, _ := noteOn(*notes, "save:/b.txt")
	if a.Kind != notify.Error || !strings.Contains(a.Text, "no title") {
		t.Errorf("a.txt note = %+v, want its own error", a)
	}
	if other.Kind != notify.Error || !strings.Contains(other.Text, "no file was saved") {
		t.Errorf("b.txt note = %+v, want the batch's", other)
	}
}

// An edit typed while the batch is out is not part of what was saved.
func TestSaveAllKeepsAnEditTypedMeanwhile(t *testing.T) {
	b := &batchFS{MemFS: files.NewMemFS(), hold: true}
	if err := b.Seed(map[string]string{"/a.txt": "a"}); err != nil {
		t.Fatal(err)
	}
	p, _ := pageOver(t, b, Options{})
	openAndEdit(t, p, "/a.txt")
	if ok, failed := p.SaveAll(); ok != 0 || failed != 0 {
		t.Errorf("SaveAll = %d, %d while the batch is out; want it neither saved nor failed", ok, failed)
	}
	ended := false
	p.WhenSaved(func() { ended = true })
	if ended {
		t.Error("the saves have ended while the batch is out")
	}
	typeInto(t, p.EditorAt("/a.txt"), "more ")
	b.done(files.BatchResult{})
	if !ended {
		t.Error("nobody is told that the saves have ended")
	}
	if !p.EditorAt("/a.txt").IsDirty() {
		t.Error("the later edit was marked saved")
	}
}

// refusingFS fails writes to one path. It embeds the interface, not the MemFS,
// which is a Batcher itself.
type refusingFS struct {
	files.FS
	bad string
}

func (r *refusingFS) WriteFile(p string, data []byte, done func(error)) {
	if p == r.bad {
		done(&fs.PathError{Op: "write", Path: p, Err: fs.ErrPermission})
		return
	}
	r.FS.WriteFile(p, data, done)
}

// Default: without a Batcher each tab saves on its own, and one failure does
// not stop the others.
func TestSaveAllWithoutABatcherSavesEachTab(t *testing.T) {
	mem := files.NewMemFS()
	if err := mem.Seed(map[string]string{"/a.txt": "a", "/b.txt": "b", "/c.txt": "c"}); err != nil {
		t.Fatal(err)
	}
	r := &refusingFS{FS: mem, bad: "/b.txt"}
	p, notes := pageOver(t, r, Options{})
	openAndEdit(t, p, "/a.txt", "/b.txt", "/c.txt")
	if ok, failed := p.SaveAll(); ok != 2 || failed != 1 {
		t.Errorf("SaveAll = %d, %d; want 2 saved and 1 failed", ok, failed)
	}
	if read(t, r, "/a.txt") != "new a" || read(t, r, "/c.txt") != "new c" {
		t.Error("the failure stopped another file")
	}
	if n, _ := noteOn(*notes, "save:/b.txt"); n.Kind != notify.Error {
		t.Errorf("b.txt note = %+v, want Error", n)
	}
}

// fetchFS answers a document's images itself, when the test says so.
type fetchFS struct {
	*files.MemFS
	blobs   map[string][]byte
	asked   [][]string
	deliver func()
}

func (f *fetchFS) FetchDocRelativeAsync(_ context.Context, _ string, refs []string, done func(map[string][]byte)) {
	f.asked = append(f.asked, refs)
	f.deliver = func() { done(f.blobs) }
}

// Default: a backend that cannot fetch images leaves them to the local disk.
func TestImageLoaderWithoutAFetcher(t *testing.T) {
	p, _, _ := memPage(t, map[string]string{"/a.md": "![x](x.png)"}, Options{})
	load, prefetch := p.ImageLoader("/a.md")
	var none image.Image
	if got := load("no-such.png"); got != none {
		t.Error("a missing local image resolved")
	}
	ed := editors.NewEditorFromSource("e", "x", editors.MarkdownFlavor{})
	defer ed.Close()
	prefetch(ed, "![x](x.png)") // does nothing
}

func TestOnLink(t *testing.T) {
	var got []string
	p, _, _ := memPage(t, map[string]string{"/a.md": "[b](b.md)"}, Options{OnLink: func(path string, l core.LinkTarget) {
		got = append(got, path+" "+l.Href)
	}})
	p.OpenPath("/a.md")
	pane := core.FindByID(p, "editor-/a.md").(*ProseTabPane)
	pane.followLink(core.ClassifyLink("b.md"))
	if len(got) != 1 || got[0] != "/a.md b.md" {
		t.Errorf("the host heard %q", got)
	}
}
