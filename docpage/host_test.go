package docpage

import (
	"context"
	"errors"
	"image"
	"image/png"
	"slices"
	"strings"
	"testing"

	"example.com/garnish/app/collab"
	"example.com/garnish/app/notify"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// heldFS holds writes until the test releases them.
type heldFS struct {
	files.FS
	writes []func(error)
}

func (h *heldFS) WriteFile(p string, data []byte, done func(error)) {
	h.writes = append(h.writes, func(err error) {
		if err != nil {
			done(err)
			return
		}
		h.FS.WriteFile(p, data, done)
	})
}

// A single-file save marks saved what it sent, not what was typed while the
// request was out.
func TestSaveKeepsAnEditTypedMeanwhile(t *testing.T) {
	mem := files.NewMemFS()
	if err := mem.Seed(map[string]string{"/a.md": "a", "/b.txt": "b"}); err != nil {
		t.Fatal(err)
	}
	held := &heldFS{FS: mem}
	p, notes := pageOver(t, held, Options{})
	for _, path := range []string{"/a.md", "/b.txt"} {
		held.writes = nil
		openAndEdit(t, p, path)
		p.SavePath(path)
		ed := p.EditorAt(path)
		typeInto(t, ed, "more ")
		held.writes[0](nil)
		if !ed.IsDirty() {
			t.Errorf("%s: the later edit was marked saved", path)
		}
		if got := read(t, mem, path); strings.Contains(got, "more") {
			t.Errorf("%s: saved %q", path, got)
		}
		p.SavePath(path)
		held.writes[1](nil)
		if ed.IsDirty() {
			t.Errorf("%s: still unsaved after the second save", path)
		}
		if n, _ := noteOn(*notes, "save:"+path); n.Kind != notify.Success {
			t.Errorf("%s: note = %+v", path, n)
		}
	}
	// A refused save marks nothing.
	held.writes = nil
	typeInto(t, p.EditorAt("/a.md"), "x ")
	p.SavePath("/a.md")
	held.writes[0](errors.New("no"))
	if !p.EditorAt("/a.md").IsDirty() {
		t.Error("a refused save marked the tab saved")
	}
}

func composer(p *Page, path string) core.Widget {
	return core.FindByID(p, "editor-"+path+"-comments.comment-composer")
}

// Comments are signed with the id the host gives, and cannot be written while
// it gives none.
func TestCommentsAreSignedByTheHostsPerson(t *testing.T) {
	who := ""
	p, _, _ := memPage(t, map[string]string{"/a.md": "hello"}, Options{Author: func() string { return who },
		AuthorName: func(id string) string { return map[string]string{"user-7": "Ada"}[id] }})
	p.OpenPath("/a.md")
	src := p.commentSrcs["editor-/a.md-comments"]
	if id := src.Add(true, "nobody"); id != "" || composer(p, "/a.md").Base().IsVisible() {
		t.Error("a comment by nobody was accepted")
	}
	who = "user-7"
	p.AuthorChanged()
	if src.Add(true, "signed") == "" || !composer(p, "/a.md").Base().IsVisible() {
		t.Fatal("a known person cannot comment")
	}
	if th := p.EditorAt("/a.md").Comments.Threads(); len(th) != 1 || th[0].Author != "user-7" {
		t.Errorf("threads = %+v, want one by user-7", th)
	}
	src.Page("", 0, 9, func(pg data.Page[inputs.Comment], _ error) {
		if len(pg.Items) != 1 || pg.Items[0].Author.Name != "Ada" {
			t.Errorf("shown = %+v, want the name", pg.Items)
		}
	})
}

func TestLabelsAndTabTitles(t *testing.T) {
	title := "First"
	p, _, _ := memPage(t, map[string]string{"/a.txt": "a", "/b.txt": "b"}, Options{
		Labels:   Labels{Explorer: "Pages", Root: "Home", Prompt: "Choose a page"},
		TabTitle: func(path string) string { return map[string]string{"/a.txt": title}[path] },
	})
	text := func(id string) string { return core.FindByID(p, id).(*inputs.Label).Text }
	if text("files-explorer-title") != "Pages" || text("files-editors-title") != "Choose a page" || p.explorerRoots()[0].Label != "Home" {
		t.Error("the host's labels are not shown")
	}
	p.OpenPath("/a.txt")
	p.OpenPath("/b.txt")
	tab := func(i int) string { return p.editorsTabs.HeaderButton(i).Label.Text }
	if tab(0) != "First" || tab(1) != "b.txt" {
		t.Errorf("tabs = %q, %q", tab(0), tab(1))
	}
	title = "Renamed"
	p.RefreshTitles()
	if tab(0) != "Renamed" {
		t.Errorf("tab = %q after the title changed", tab(0))
	}
}

func TestOpenErrorsCanGoToTheHost(t *testing.T) {
	var got []string
	handled := true
	p, _, _ := memPage(t, nil, Options{OnOpenError: func(path string, err error) bool {
		got = append(got, path)
		return handled
	}})
	p.OpenPath("/none.md")
	if len(got) != 1 || p.alert.Open {
		t.Errorf("host heard %q, alert open %v", got, p.alert.Open)
	}
	handled = false
	p.OpenPath("/none.md")
	if !p.alert.Open {
		t.Error("an error the host left alone is shown nowhere")
	}
}

// noList is a backend whose folders cannot be listed.
type noList struct{ *files.MemFS }

func (noList) ReadDir(_ string, _ files.Ref, done func([]files.FileEntry, error)) {
	done(nil, errors.New("boom"))
}

func TestExplorerErrorsCanGoToTheHost(t *testing.T) {
	for _, handled := range []bool{true, false} {
		var got []error
		p, _ := pageOver(t, noList{files.NewMemFS()}, Options{OnExplorerError: func(err error) bool {
			got = append(got, err)
			return handled
		}})
		if len(got) == 0 || got[0].Error() != "boom" || p.alert.Open == handled {
			t.Errorf("the host heard %q and shows it: %v; alert open %v", got, handled, p.alert.Open)
		}
	}
}

// A read that returns after the page moved to another backend opens nothing.
func TestALateReadOfAnotherBackendOpensNothing(t *testing.T) {
	slow := &slowFS{MemFS: files.NewMemFS()}
	if err := slow.Seed(map[string]string{"/a.txt": "a"}); err != nil {
		t.Fatal(err)
	}
	p, _ := pageOver(t, slow, Options{})
	p.OpenPath("/a.txt")
	p.Rebind(files.NewMemFS(), "/")
	slow.reads[0]()
	if len(p.OpenPaths()) != 0 {
		t.Error("a tab of the old backend opened")
	}
}

func TestConfigureExplorerRunsOnEveryBind(t *testing.T) {
	n := 0
	p, _, _ := memPage(t, nil, Options{ConfigureExplorer: func(fe *files.FileExplorer) { n++; fe.OnNewFolder = nil }})
	p.Rebind(files.NewMemFS(), "/")
	if n != 2 || p.Explorer().OnNewFolder != nil {
		t.Fatalf("ran %d times, want once a bind", n)
	}
	p.SetEditable(false)
	p.SetEditable(true)
	if p.Explorer().OnNewFolder != nil || p.Explorer().OnRename == nil {
		t.Error("turning editing off and on undid the host's hooks")
	}
}

func TestReloadAndClosePath(t *testing.T) {
	p, mem, _ := memPage(t, map[string]string{"/a.md": "one"}, Options{})
	p.OpenPath("/a.md")
	mem.WriteFile("/a.md", []byte("two"), func(error) {})
	p.Reload("/a.md")
	ed := p.EditorAt("/a.md")
	if ed.Source() != "two" || ed.IsDirty() {
		t.Errorf("after Reload: %q, dirty %v", ed.Source(), ed.IsDirty())
	}
	typeInto(t, ed, "mine ")
	mem.WriteFile("/a.md", []byte("three"), func(error) {})
	p.Reload("/a.md")
	if ed.Source() != "mine two" {
		t.Errorf("Reload dropped an unsaved edit: %q", ed.Source())
	}
	p.ClosePath("/a.md")
	p.Reload("/a.md")
	p.SavePath("/a.md")
	if len(p.OpenPaths()) != 0 {
		t.Error("ClosePath left the tab")
	}
}

// peekFS says when a peeked save became the base of the next write.
type peekFS struct {
	*files.MemFS
	peeked, adopted int
}

func (f *peekFS) PeekFile(p string, done func([]byte, func(), error)) {
	f.peeked++
	f.MemFS.ReadFile(p, "", func(b []byte, err error) { done(b, func() { f.adopted++ }, err) })
}

// A co-editor's save is read without becoming the base of the next write, and
// becomes it when the session adopts the save. Then nothing is unsaved here.
func TestACoEditorsSaveIsAdoptedOnlyWhenProven(t *testing.T) {
	relay := &fakeCollabRelay{subs: map[string][]func(collab.Event){}}
	open := func(who string, fsys files.FS) *Page {
		p := unmountAtEnd(t, New())
		p.Options.Author = func() string { return who }
		p.UseFS(fsys, "/")
		p.UseCollab(stampingRelay{relay, who}, nil) // the id is given, so nothing is asked
		p.Wire(nil)
		p.OpenPath("/a.md")
		t.Cleanup(p.CloseAllEditors)
		return p
	}
	fsys := &peekFS{MemFS: files.NewMemFS()}
	if err := fsys.Seed(map[string]string{"/a.md": "hello"}); err != nil {
		t.Fatal(err)
	}
	a, b := open("u1", fsys), open("u2", fsys)
	settle := func(what string, cond func() bool) {
		t.Helper()
		pumpEditors(t, what, []*Page{a, b}, cond)
	}
	settle("both live", func() bool {
		relay.mu.Lock()
		defer relay.mu.Unlock()
		return len(relay.subs[collab.ChannelName("doc./a.md")]) == 2
	})
	typeInto(t, a.EditorAt("/a.md"), "hi ")
	settle("the edit to travel", func() bool { return b.EditorAt("/a.md").Source() == "hi hello" })
	if !b.EditorAt("/a.md").IsDirty() {
		t.Fatal("a co-editor's unsaved text reads as saved")
	}
	a.SavePath("/a.md")
	settle("the save to be adopted", func() bool { return fsys.adopted == 1 })
	if b.EditorAt("/a.md").IsDirty() {
		t.Error("nothing is unsaved after the co-editor's save, but the tab says so")
	}
	if b.CoEditors("/a.md") != 1 {
		t.Errorf("co-editors = %d, want 1", b.CoEditors("/a.md"))
	}
}

func TestImagesOfTheHost(t *testing.T) {
	var buf strings.Builder
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	f := &fetchFS{MemFS: files.NewMemFS(), blobs: map[string][]byte{}}
	if err := f.Seed(map[string]string{"/a.md": "![x](images/none.png)"}); err != nil {
		t.Fatal(err)
	}
	p, _ := pageOver(t, f, Options{})
	p.OpenPath("/a.md")
	f.deliver()
	if !p.ImageMissing("/a.md", "images/none.png") || p.ImageMissing("/a.md", "images/other.png") {
		t.Error("only what was asked for and not found is missing")
	}
	if err := p.CacheImage("/a.md", "images/none.png", []byte(buf.String())); err != nil {
		t.Fatal(err)
	}
	fl := p.EditorAt("/a.md").Flavor.(editors.MarkdownFlavor)
	if fl.OnLoadImage("images/none.png") == nil || p.ImageMissing("/a.md", "images/none.png") {
		t.Error("a cached image does not load")
	}
	if p.CacheImage("/a.md", "x.png", []byte("no image")) == nil || p.CacheImage("/closed.md", "x.png", nil) != nil {
		t.Error("CacheImage: want an error for bad bytes and nothing for a closed page")
	}
}

// An image that comes into an open document, as a co-editor's does, is fetched and
// drawn, also while the text has unsaved edits, and asked for once.
func TestAnImageThatCameLater(t *testing.T) {
	data := tinyPNG(t)
	f := &fetchFS{MemFS: files.NewMemFS()}
	if err := f.Seed(map[string]string{"/a.md": "Text."}); err != nil {
		t.Fatal(err)
	}
	p, _ := pageOver(t, f, Options{})
	p.OpenPath("/a.md")
	p.OnUpdate()
	if f.deliver != nil {
		t.Fatal("asked for the images of a page without any")
	}
	ed := p.EditorAt("/a.md")
	load := ed.Flavor.(editors.MarkdownFlavor).OnLoadImage
	ed.InsertImageBlock("images/late.png", "")
	for _, ref := range []string{"images/late.png", "https://h/x.png", "icon:home", ""} {
		load(ref) // as drawing it does
	}
	p.OnUpdate()
	if len(f.asked) != 1 || !slices.Equal(f.asked[0], []string{"images/late.png"}) {
		t.Fatalf("asked for %q", f.asked)
	}
	f.blobs = map[string][]byte{"images/late.png": data}
	f.deliver()
	ed.Update()
	if load("images/late.png") == nil || !ed.IsDirty() {
		t.Error("the image does not show, or the edits are gone")
	}
	p.OnUpdate()
	if len(f.asked) != 1 {
		t.Errorf("asked again: %q", f.asked)
	}
}

// stampingRelay stamps each publish with its person, as the server does.
type stampingRelay struct {
	*fakeCollabRelay
	who string
}

func (r stampingRelay) Publish(_ context.Context, channel string, payload map[string]any) error {
	return r.publishAs(r.who, channel, payload)
}

// A table keeps its own editing, which goes with the page's, also for a table
// that arrives in a page already open.
func TestATableIsReadOnlyWithThePage(t *testing.T) {
	const grid = "| A |\n|---|\n| b |\n"
	p, mem, _ := memPage(t, map[string]string{"/a.md": grid}, Options{})
	p.SetEditable(false)
	p.OpenPath("/a.md")
	access := func() core.Access {
		for _, l := range editors.LeavesInOrder(p.EditorAt("/a.md").Doc) {
			if e, ok := l.(*editors.EmbedNode); ok && e.Kind() == "table" {
				return e.Renderer.(editors.InteractiveEmbed).Widget().Base().Access()
			}
		}
		t.Fatal("no table in the document")
		return 0
	}
	if access() != core.AccessRead {
		t.Error("the table can be edited on a read-only page")
	}
	p.SetEditable(true)
	if access() != core.AccessWrite {
		t.Error("the table stayed read-only")
	}
	p.SetEditable(false)
	mem.WriteFile("/a.md", []byte("New.\n\n"+grid), func(error) {})
	p.Reload("/a.md")
	p.OnUpdate()
	if access() != core.AccessRead {
		t.Error("a table that arrived later can be edited")
	}
}

// A reader's empty comment margin takes no room.
func TestAnEmptyMarginHidesWhileReading(t *testing.T) {
	p, _, _ := memPage(t, map[string]string{"/a.md": "hello"}, Options{})
	p.OpenPath("/a.md")
	margin := core.FindByID(p, "editor-/a.md-comments")
	p.SetEditable(false)
	p.OnUpdate()
	if margin.Base().IsVisible() {
		t.Error("the empty margin shows")
	}
	p.EditorAt("/a.md").Comments.Add(editors.AnchorForDoc(p.EditorAt("/a.md").Doc), "u", "hi")
	p.OnUpdate()
	if !margin.Base().IsVisible() {
		t.Error("a margin with a comment is hidden")
	}
	p.SetEditable(true)
	if !margin.Base().IsVisible() {
		t.Error("the margin stayed hidden")
	}
}

// Somebody who may comment has the whole width too until there is a comment or they
// ask for the margin, and what they have put away stays away.
func TestTheMarginOpensForACommentOrOnRequest(t *testing.T) {
	p, _, _ := memPage(t, map[string]string{"/a.md": "hello", "/b.md": "x"}, Options{})
	p.OpenPath("/a.md")
	frame := func() { p.Layout(render.Rect{W: 1200, H: 700}); p.Update() }
	shows := func(want bool, when string) {
		t.Helper()
		frame()
		frame()
		if got := visible(p, "editor-/a.md-comments"); got != want || p.CommentsShown() != want {
			t.Errorf("%s: the margin shows is %v, CommentsShown %v, want %v", when, got, p.CommentsShown(), want)
		}
	}
	press := func() { core.FindByID(p, "editor-/a.md-show-comments").(*inputs.Button).TriggerClick() }
	shows(false, "no comments")
	if w := p.EditorAt("/a.md").Bounds().W; w < 1200/4*3-60 {
		t.Errorf("the document is only %d wide", w)
	}
	press()
	shows(true, "asked for")
	press()
	shows(false, "put away")
	src := p.commentSrcs["editor-/a.md-comments"]
	src.Add(true, "one")
	shows(true, "the first comment")
	press()
	shows(false, "put away with a comment")
	src.Add(true, "two")
	shows(false, "another comment")
	if !p.HasComments() {
		t.Error("the page does not say that there are comments")
	}
	// Without the toolbar the host has the button.
	p.SetEditable(false)
	if frame(); visible(p, "editor-/a.md-bar") {
		t.Error("the button shows without the toolbar")
	}
	p.ToggleComments()
	shows(true, "asked for by the host")
}

// A step that would take away what somebody else has written since is skipped, and the
// person hears why nothing happened.
func TestARefusedUndoIsSaid(t *testing.T) {
	relay := &fakeCollabRelay{subs: map[string][]func(collab.Event){}}
	mem := files.NewMemFS()
	if err := mem.Seed(map[string]string{"/a.md": "hello"}); err != nil {
		t.Fatal(err)
	}
	var notes []notify.Note
	open := func(who string, hear func(notify.Note)) *Page {
		p := unmountAtEnd(t, New())
		p.Options.Author = func() string { return who }
		p.UseFS(mem, "/")
		p.UseCollab(stampingRelay{relay, who}, nil)
		p.Wire(hear)
		p.OpenPath("/a.md")
		t.Cleanup(p.CloseAllEditors)
		return p
	}
	a, b := open("u1", func(n notify.Note) { notes = append(notes, n) }), open("u2", nil)
	settle := func(what string, cond func() bool) {
		t.Helper()
		pumpEditors(t, what, []*Page{a, b}, cond)
	}
	settle("each to know of the other", func() bool { return a.CoEditors("/a.md") == 1 && b.CoEditors("/a.md") == 1 })
	edA, edB := a.EditorAt("/a.md"), b.EditorAt("/a.md")
	edA.SplitNode(editors.Position{NodeID: editors.LeavesInOrder(edA.Doc)[0].NodeID(), Offset: 5}) // which the other takes out again
	settle("the new paragraph to travel", func() bool { return len(edB.Doc.Children()) == 2 })
	edB.OpLog.Apply(&editors.OpRemoveNode{NodeID: edB.Doc.Children()[1].NodeID()})
	settle("its removal to travel", func() bool { return len(edA.Doc.Children()) == 1 })
	edA.Undo()
	if n, ok := noteOn(notes, "undo:/a.md"); edA.Source() != "hello" || !ok || n.Kind != notify.Info {
		t.Errorf("%q, and the person hears %+v", edA.Source(), n)
	}
}

// Two windows of one person co-edit like two people, and sign as one.
func TestOnePersonInTwoWindows(t *testing.T) {
	relay := &fakeCollabRelay{subs: map[string][]func(collab.Event){}}
	mem := files.NewMemFS()
	if err := mem.Seed(map[string]string{"/a.md": "hello"}); err != nil {
		t.Fatal(err)
	}
	open := func() *Page {
		p := unmountAtEnd(t, New())
		p.Options.Author = func() string { return "u1" }
		p.UseFS(mem, "/")
		p.UseCollab(stampingRelay{relay, "u1"}, nil)
		p.Wire(nil)
		p.OpenPath("/a.md")
		t.Cleanup(p.CloseAllEditors)
		return p
	}
	a, b := open(), open()
	settle := func(what string, cond func() bool) {
		t.Helper()
		pumpEditors(t, what, []*Page{a, b}, cond)
	}
	settle("each to know of the other", func() bool { return a.CoEditors("/a.md") == 1 && b.CoEditors("/a.md") == 1 })
	edA, edB := a.EditorAt("/a.md"), b.EditorAt("/a.md")
	typeInto(t, edA, "A ") // at the same moment
	typeInto(t, edB, "B ")
	edB.Suggesting = true
	edB.InsertText(editors.Position{NodeID: editors.LeavesInOrder(edB.Doc)[0].NodeID(), Offset: 7}, " maybe")
	settle("both to have all of it", func() bool {
		s := edA.SavePoint().Review.Suggestions // each part of a suggestion is an op of its own
		return edA.Source() == edB.Source() && len(s) == 1 && s[0].By != ""
	})
	for _, w := range []string{"A ", "B ", "hello"} {
		if strings.Count(edA.Source(), w) != 1 {
			t.Errorf("%q in %q", w, edA.Source())
		}
	}
	if s := edA.SavePoint().Review.Suggestions[0]; s.By != "u1" || edA.Author != "u1" {
		t.Errorf("the suggestion is by %q, the editor's author %q", s.By, edA.Author)
	}
	if got := a.collabSessions["/a.md"].Peers(); len(got) != 0 {
		t.Errorf("they see themselves as somebody else: %q", got)
	}
}
