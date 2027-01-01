package wikifs

import (
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"example.com/garnish/internal/testwait"
	"github.com/ricochet2200/glimmer/files"
)

func doc(title, body string) string { return "---\ntitle: " + title + "\n---\n" + body }

func site() map[string]string {
	return map[string]string{
		"_index.md":           doc("Home", "h"),
		"a.md":                doc("Alpha", "a"),
		"secret.md":           "---\ntitle: Secret\nhidden: true\n---\ns",
		"guides/_index.md":    doc("The Guides", "g"),
		"guides/setup.md":     doc("Setup", "s"),
		"guides/deep/more.md": doc("More", "m"),
		"Ünï/café ☕.md":       doc("Café", "c"),
	}
}

// open returns a WikiFS on a fresh fake with draft d1 current.
func open(t *testing.T) (*fake, *WikiFS) {
	t.Helper()
	f := newFake(t, site())
	w := New(f.url+"/query", "tok")
	w.SetDraft("d1")
	return f, w
}

func write(t *testing.T, w *WikiFS, p, data string) error {
	t.Helper()
	return errOf(t, w, func(done func(error)) { w.WriteFile(p, []byte(data), done) })
}

func rename(t *testing.T, w *WikiFS, a, b string) error {
	t.Helper()
	return errOf(t, w, func(done func(error)) { w.Rename(a, b, done) })
}

func remove(t *testing.T, w *WikiFS, p string) error {
	t.Helper()
	return errOf(t, w, func(done func(error)) { w.Remove(p, done) })
}

func TestReadDirListsThePluginsTree(t *testing.T) {
	f, w := open(t)
	if !w.Ordered("/") {
		t.Fatal("not ordered")
	}
	got, err := readDir(t, w, "/", "")
	if err != nil {
		t.Fatal(err)
	}
	if want := "a.md|Alpha, guides/|The Guides, Ünï/|Ünï"; rows(got) != want {
		t.Errorf("root = %s, want %s", rows(got), want)
	}
	sub, _ := readDir(t, w, "/guides", "")
	if want := "setup.md|Setup, deep/|deep"; rows(sub) != want {
		t.Errorf("guides = %s, want %s", rows(sub), want)
	}
	uni, _ := readDir(t, w, "/Ünï", "")
	if len(uni) != 1 || uni[0].Path != "/Ünï/café ☕.md" {
		t.Errorf("unicode = %v", uni)
	}
	if p, ok := w.FolderPage("/guides"); !ok || p != "/guides/_index.md" {
		t.Errorf("FolderPage = %q %v", p, ok)
	}
	if p, ok := w.FolderPage("/"); !ok || p != "/_index.md" {
		t.Errorf("root page = %q %v", p, ok)
	}
	if _, ok := w.FolderPage("/guides/deep"); ok {
		t.Error("a folder with no page reported one")
	}
	if _, err := readDir(t, w, "/nope", ""); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing dir err = %v", err)
	}
	if n := len(f.requests("tree")); n != 1 {
		t.Errorf("tree fetched %d times", n)
	}
	if f.requests("tree")[0]["include_hidden"] != true {
		t.Error("hidden pages not asked for")
	}
	pages, ok := w.CachedPages("")
	if !ok || len(pages) != 7 || pages[0].URL != "/" {
		t.Errorf("pages = %+v", pages)
	}
	if p, ok := PageForHref("/guides/#x", pages); !ok || p.Path != "/guides/_index.md" {
		t.Errorf("PageForHref folder = %+v", p)
	}
	if p, ok := PageForHref("/%C3%9Cn%C3%AF/caf%C3%A9%20%E2%98%95/", pages); !ok || p.Title != "Café" {
		t.Errorf("PageForHref unicode = %+v", p)
	}
}

// A folder says when it lists nothing: in the published pages also when all it has is
// hidden, and in a draft not while a new folder is in it.
func TestAFolderSaysThatItIsEmpty(t *testing.T) {
	pages := site()
	pages["bell/_index.md"] = doc("Bell", "")
	pages["lamp/_index.md"] = doc("Lamp", "")
	pages["lamp/old.md"] = "---\ntitle: Old\nhidden: true\n---\n"
	w := New(newFake(t, pages).url+"/query", "tok")
	empty := func(ref files.Ref) (out []string) {
		es, err := readDir(t, w, "/", ref)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range es {
			if e.Empty {
				out = append(out, e.Name)
			}
		}
		return out
	}
	if got := empty(""); !slices.Equal(got, []string{"bell", "lamp"}) {
		t.Errorf("published, %q are empty, want bell and lamp", got)
	}
	if got := empty("d1"); !slices.Equal(got, []string{"bell"}) {
		t.Errorf("in a draft %q are empty, want bell", got)
	}
	w.mkdir("d1", "/bell/new", func(error) {})
	if got := empty("d1"); len(got) != 0 {
		t.Errorf("with a new folder in it %q are empty", got)
	}
}

// The published listing is wiki.tree's without include_hidden: no hidden page, no
// folder whose own page is hidden, no folder left with nothing. A draft lists them
// all, and a hidden page opens by its address either way.
func TestHiddenPagesAreForDraftsAndLinks(t *testing.T) {
	f, w := open(t)
	hide := func(title string) string { return "---\ntitle: " + title + "\nhidden: true\n---\nx" }
	files := map[string]string{"a.md": "---\ntitle: Alpha\n---\nx", "secret.md": hide("Secret"),
		"quiet/_index.md": hide("Quiet"), "quiet/in.md": "---\ntitle: In\n---\nx", "bare/only.md": hide("Only")}
	f.mu.Lock()
	f.branches[""], f.branches["d1"] = maps.Clone(files), maps.Clone(files)
	f.mu.Unlock()
	pub, err := readDir(t, w, "/", "")
	if err != nil {
		t.Fatal(err)
	}
	if got := rows(pub); got != "a.md|Alpha" {
		t.Errorf("published = %s", got)
	}
	draft, _ := readDir(t, w, "/", "d1")
	if got := rows(draft); !strings.Contains(got, "secret.md|Secret~") || !strings.Contains(got, "quiet/") || !strings.Contains(got, "bare/") {
		t.Errorf("draft = %s", got)
	}
	if pages, _ := w.CachedPages(""); !slices.ContainsFunc(pages, func(p Page) bool { return p.Path == "/secret.md" && p.Hidden }) {
		t.Error("a link to a hidden page finds nothing")
	}
}

func TestConcurrentReadDirsShareOneFetch(t *testing.T) {
	f, w := open(t)
	reached, release := f.gate(t, "tree", nil)
	var a, b result[[]files.FileEntry]
	w.ReadDir("/", "", a.set)
	w.ReadDir("/guides", "", b.set)
	<-reached
	release()
	a.wait(t, w)
	b.wait(t, w)
	if n := len(f.requests("tree")); n != 1 {
		t.Errorf("tree fetched %d times", n)
	}
}

func TestASlowOldTreeNeverReplacesANewerOne(t *testing.T) {
	f, w := open(t)
	reached, release := f.gate(t, "tree", nil)
	var r result[[]files.FileEntry]
	w.ReadDir("/", "", r.set)
	<-reached // the old answer is computed, not sent
	f.set("", "new.md", doc("New", "n"))
	w.Refresh()
	got, err := r.wait(t, w)
	if err != nil || !strings.Contains(rows(got), "new.md") {
		t.Fatalf("after refresh = %s, %v", rows(got), err)
	}
	release()
	testwait.StaysDo(t, 50*time.Millisecond, "old answer ignored", w.Poll, func() bool {
		p, _ := w.CachedPages("")
		return len(p) == 8 && r.n == 1
	})
}

func TestAServerSwitchAsksTheNewServer(t *testing.T) {
	f, w := open(t)
	other := newFake(t, map[string]string{"other.md": doc("Other", "o")})
	treeReached, release := f.gate(t, "tree", nil)
	var dir result[[]files.FileEntry]
	var page result[[]byte]
	w.ReadDir("/", "", dir.set)
	<-treeReached
	w.ReadFile("/a.md", "", page.set)
	w.SetServer(other.url, "tok")
	release()
	got, err := dir.wait(t, w)
	if err != nil || rows(got) != "other.md|Other" {
		t.Errorf("listing = %s %v", rows(got), err)
	}
	if _, err := page.wait(t, w); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("read of a page the new server lacks: %v", err)
	}
	if w.Draft() != "" {
		t.Error("draft survived the switch")
	}
}

func TestReadFileGivesTheSourceExactlyAndRemembersItsVersion(t *testing.T) {
	f, w := open(t)
	src := "\ufeff---\r\ntitle: Win\r\n---\r\n<b>&amp;</b> \u2028 line\r\nno final newline"
	f.set("d1", "win.md", src)
	got, err := readFile(t, w, "/win.md", "d1")
	if err != nil || got != src {
		t.Fatalf("read = %q %v", got, err)
	}
	if v, ok := w.BaseVersion("/win.md", "d1"); !ok || v != version(src) || w.Head("/win.md", "d1") != "head-d1" {
		t.Errorf("base = %q %v head %q", v, ok, w.Head("/win.md", "d1"))
	}
	if err := write(t, w, "/win.md", src+"\r\nmore\r\n"); err != nil {
		t.Fatal(err)
	}
	if got := f.branch("d1")["win.md"]; got != src+"\r\nmore\r\n" {
		t.Errorf("stored %q", got)
	}
	if err := write(t, w, "/win.md", "\xff"); !errors.Is(err, ErrNotUTF8) {
		t.Errorf("non UTF-8: %v", err)
	}
	if err := write(t, w, "/pic.png", "x"); !errors.Is(err, ErrNotPage) {
		t.Errorf("non page: %v", err)
	}
	if _, err := readFile(t, w, "/none.md", "d1"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing: %v", err)
	}
}

func TestNoDraftSendsNothing(t *testing.T) {
	f, w := open(t)
	w.SetDraft("")
	var seen []error
	w.SubscribeError(func(err error) { seen = append(seen, err) })
	for _, err := range []error{
		write(t, w, "/a.md", "x"), remove(t, w, "/a.md"), rename(t, w, "/a.md", "/b.md"),
		batch(t, w, files.BatchOp{Kind: files.BatchWrite, Path: "/a.md"}).Err,
		errOf(t, w, func(done func(error)) { w.Mkdir("/new", done) }),
	} {
		if !errors.Is(err, ErrNoDraft) {
			t.Errorf("err = %v", err)
		}
	}
	f.with(func() {
		if len(f.log) != 0 {
			t.Errorf("sent %v", f.log)
		}
	})
	if len(seen) != 5 {
		t.Errorf("%d errors published", len(seen))
	}
}

func TestWritesUseRememberedVersionsAndPublish(t *testing.T) {
	f, w := open(t)
	var changes []files.FSChange
	w.Changes().Subscribe(func(c files.FSChange) { changes = append(changes, c) })
	var saved []SaveResult
	w.SubscribeSaved(func(s SaveResult) { saved = append(saved, s) })

	// Never read: a create, so an existing page is refused.
	err := write(t, w, "/a.md", doc("Alpha", "blind"))
	var stale *StaleError
	if !errors.As(err, &stale) || !errors.Is(err, ErrStale) || !errors.Is(err, fs.ErrExist) ||
		stale.Files[0].Path != "/a.md" || stale.Files[0].CurrentVersion != version(site()["a.md"]) {
		t.Fatalf("blind write: %v", err)
	}
	if len(changes) != 0 {
		t.Error("a refused save published a change")
	}
	readDir(t, w, "/", "d1")
	if _, err := readFile(t, w, "/a.md", "d1"); err != nil {
		t.Fatal(err)
	}
	// Two saves without waiting: the second is based on the first.
	var one, two result[struct{}]
	w.WriteFile("/a.md", []byte(doc("Alpha", "1")), func(err error) { one.set(struct{}{}, err) })
	w.WriteFile("/a.md", []byte(doc("Alpha", "2")), func(err error) { two.set(struct{}{}, err) })
	if _, err := two.wait(t, w); err != nil || one.err != nil {
		t.Fatalf("back to back: %v, %v", one.err, err)
	}
	if v, _ := w.BaseVersion("/a.md", "d1"); v != version(doc("Alpha", "2")) {
		t.Errorf("base not updated: %s", v)
	}
	w.Poll()
	if len(changes) != 2 || changes[0] != (files.FSChange{Kind: files.FSChangeWrite, Path: "/a.md"}) {
		t.Errorf("changes = %v", changes)
	}
	if len(saved) != 2 || saved[0].Diagnostics[0].Findings[0].Path != "/a.md" || w.LastSave().Counts.Warnings != 1 ||
		saved[0].Versions["/a.md"] == "" || !saved[0].Pushed {
		t.Errorf("saved = %+v", saved)
	}
	if f.branch("")["a.md"] != site()["a.md"] {
		t.Error("trunk was written")
	}
	if msg := f.requests("save_many")[1]["message"]; msg != "Update a.md" {
		t.Errorf("message = %v", msg)
	}
	w.SetMessage(func(ops []files.BatchOp) string { return "mine " + ops[0].Path })
	if err := write(t, w, "/fresh.md", doc("F", "f")); err != nil {
		t.Fatal(err)
	}
	if msg := f.requests("save_many")[3]["message"]; msg != "mine /fresh.md" {
		t.Errorf("message = %v", msg)
	}
}

func TestAnOldReadNeverMovesTheBaseBack(t *testing.T) {
	f, w := open(t)
	reached, release := f.gate(t, "page", nil)
	var old result[[]byte]
	w.ReadFile("/a.md", "d1", old.set)
	<-reached
	f.set("d1", "a.md", doc("Alpha", "newer"))
	got, _ := readFile(t, w, "/a.md", "d1")
	release()
	b, err := old.wait(t, w)
	if err != nil || string(b) != got {
		t.Errorf("old read got %q, newer %q (%v)", b, got, err)
	}
	if v, _ := w.BaseVersion("/a.md", "d1"); v != version(got) {
		t.Error("base moved back")
	}
}

func TestRemove(t *testing.T) {
	f, w := open(t)
	// Never read: its version is read first.
	if err := remove(t, w, "/a.md"); err != nil {
		t.Fatal(err)
	}
	if _, ok := f.branch("d1")["a.md"]; ok {
		t.Error("not removed")
	}
	if len(f.requests("page")) != 1 {
		t.Errorf("reads = %v", f.requests("page"))
	}
	// Read, then changed by someone else: refused.
	readFile(t, w, "/guides/setup.md", "d1")
	f.set("d1", "guides/setup.md", doc("Setup", "theirs"))
	if err := remove(t, w, "/guides/setup.md"); !errors.Is(err, ErrStale) {
		t.Errorf("stale remove: %v", err)
	}
	if err := remove(t, w, "/nope.md"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing: %v", err)
	}
	if err := remove(t, w, "/nope"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing folder: %v", err)
	}
	// A folder goes whole, its page included, in one call.
	readFile(t, w, "/guides/setup.md", "d1")
	before := len(f.requests("save_many"))
	if err := remove(t, w, "/guides"); err != nil {
		t.Fatal(err)
	}
	for p := range f.branch("d1") {
		if strings.HasPrefix(p, "guides/") {
			t.Errorf("left %s", p)
		}
	}
	if len(f.requests("save_many")) != before+1 {
		t.Error("more than one call")
	}
}

func TestRenameAPage(t *testing.T) {
	f, w := open(t)
	if err := rename(t, w, "/a.md", "/guides/b.md"); err != nil {
		t.Fatal(err)
	}
	d := f.branch("d1")
	if d["guides/b.md"] != site()["a.md"] || d["a.md"] != "" {
		t.Errorf("draft = %v", d)
	}
	// Never read by the host, so a save of the new path is still blind.
	if _, ok := w.BaseVersion("/guides/b.md", "d1"); ok {
		t.Error("remembered a page the host never read")
	}
	if err := rename(t, w, "/guides/b.md", "/guides/setup.md"); !errors.Is(err, fs.ErrExist) {
		t.Errorf("onto a page: %v", err)
	}
	// Read and unchanged: the new path is writable.
	readFile(t, w, "/guides/b.md", "d1")
	if err := rename(t, w, "/guides/b.md", "/c.md"); err != nil {
		t.Fatal(err)
	}
	if err := write(t, w, "/c.md", doc("Alpha", "edited")); err != nil {
		t.Errorf("write after rename: %v", err)
	}
	// The host's copy is older than what moved: saving it is refused.
	readFile(t, w, "/c.md", "d1")
	f.set("d1", "c.md", doc("Alpha", "theirs"))
	if err := rename(t, w, "/c.md", "/e.md"); err != nil {
		t.Fatal(err)
	}
	if f.branch("d1")["e.md"] != doc("Alpha", "theirs") {
		t.Error("moved an old copy")
	}
	if err := write(t, w, "/e.md", doc("Alpha", "mine")); !errors.Is(err, ErrStale) {
		t.Errorf("save of the old copy: %v", err)
	}
}

func TestRenameAFolder(t *testing.T) {
	f, w := open(t)
	f.set("d1", "guides/index.md", doc("Second page", "i")) // the tree shows only one of the two
	if err := rename(t, w, "/guides", "/help/guides"); err != nil {
		t.Fatal(err)
	}
	got := slices.Sorted(maps.Keys(f.branch("d1")))
	want := []string{"_index.md", "a.md", "help/guides/_index.md", "help/guides/deep/more.md", "help/guides/index.md",
		"help/guides/setup.md", "secret.md", "Ünï/café ☕.md"}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("draft = %v", got)
	}
	if len(f.requests("save_many")) != 1 {
		t.Error("more than one call")
	}
	if err := rename(t, w, "/Ünï", "/help"); !errors.Is(err, fs.ErrExist) {
		t.Errorf("onto a folder: %v", err)
	}
	if err := rename(t, w, "/help", "/help/inner"); !errors.Is(err, fs.ErrInvalid) {
		t.Errorf("into itself: %v", err)
	}
}

func TestAMoveThatWouldBreakImagesIsRefused(t *testing.T) {
	f, w := open(t)
	for i, body := range []string{`![x](setup.assets/x.png)`, `<img width="3" src='x.png'>`, "![x][r]\n\n[r]: ../x.png"} {
		f.set("d1", "guides/setup.md", doc("Setup", body))
		res := batch(t, w, files.BatchOp{Kind: files.BatchRename, Path: "/guides", NewPath: "/x/y"})
		if !errors.Is(res.Err, ErrImagesNotMoved) || res.PathErrs["/guides"] == nil {
			t.Errorf("case %d: %v %v", i, res.Err, res.PathErrs)
		}
	}
	if len(f.requests("save_many")) != 0 {
		t.Fatal("sent a breaking move")
	}
	// Addresses that do not depend on the folder, and code, do not block.
	f.set("d1", "guides/setup.md", doc("Setup", "![a](/images/a.png) ![b](https://h/b.png) ![c](icon:home)\n```\n![d](d.png)\n```\n`![e](e.png)`"))
	if err := rename(t, w, "/guides/setup.md", "/setup.md"); err != nil {
		t.Errorf("harmless: %v", err)
	}
	// Same folder: relative addresses keep working.
	f.set("d1", "setup.md", doc("Setup", "![x](x.png)"))
	if err := rename(t, w, "/setup.md", "/setup2.md"); err != nil {
		t.Errorf("same folder: %v", err)
	}
}

func TestInvalidMovedAndPerPathErrors(t *testing.T) {
	f, w := open(t)
	f.with(func() {
		f.answer = func(op string, _ map[string]any) (int, any, bool) {
			if op != "save_many" {
				return 0, nil, false
			}
			finding := map[string]any{"path": "new.md", "severity": "error", "message": "no such page", "code": "broken_link",
				"anchor": map[string]any{"kind": "link", "target": "/zz/", "occurrence": 1}, "fixes": nil, "new": true, "line": 4, "column": 1}
			return 200, map[string]any{"status": "invalid", "draft": "d1", "head": "h", "new_errors": []any{finding},
				"diagnostics": []any{map[string]any{"path": "new.md", "findings": []any{finding}}},
				"counts":      map[string]int{"errors": 1, "warnings": 0, "new_errors": 1}}, true
		}
	})
	res := batch(t, w, files.BatchOp{Kind: files.BatchWrite, Path: "/ok.md", Data: []byte("x")},
		files.BatchOp{Kind: files.BatchWrite, Path: "new.md", Data: []byte("x")})
	var invalid *InvalidError
	if !errors.As(res.Err, &invalid) || !errors.Is(res.Err, ErrInvalid) || errors.Is(res.Err, ErrImagesNotMoved) {
		t.Fatalf("err = %v", res.Err)
	}
	if e := invalid.NewErrors[0]; e.Path != "/new.md" || e.Anchor.Target != "/zz/" || e.Line != 4 || invalid.Counts.NewErrors != 1 {
		t.Errorf("finding = %+v", e)
	}
	if len(res.PathErrs) != 1 || res.PathErrs["new.md"] == nil {
		t.Errorf("PathErrs keyed as given: %v", res.PathErrs)
	}
	if _, ok := w.BaseVersion("/ok.md", "d1"); ok {
		t.Error("a refused batch remembered a version")
	}

	f.with(func() {
		f.answer = func(op string, _ map[string]any) (int, any, bool) {
			return 200, map[string]any{"status": "moved", "draft": "d1", "head": "h2"}, op == "save_many"
		}
	})
	var moved *MovedError
	if err := write(t, w, "/new.md", "x"); !errors.As(err, &moved) || !errors.Is(err, ErrMoved) || moved.Head != "h2" {
		t.Errorf("moved: %v", err)
	}

	// Stale on some paths only names those.
	f.with(func() { f.answer = nil })
	res = batch(t, w, files.BatchOp{Kind: files.BatchWrite, Path: "/ok.md", Data: []byte("x")},
		files.BatchOp{Kind: files.BatchWrite, Path: "/a.md", Data: []byte("x")})
	if len(res.PathErrs) != 1 || !errors.Is(res.PathErrs["/a.md"], ErrStale) || f.branch("d1")["ok.md"] != "" {
		t.Errorf("partial: %v", res.PathErrs)
	}
}

func TestABatchSeesItsOwnOps(t *testing.T) {
	f, w := open(t)
	w1 := files.BatchOp{Kind: files.BatchWrite, Path: "/n/x.md", Data: []byte("x")}
	res := batch(t, w, w1, files.BatchOp{Kind: files.BatchRename, Path: "/n", NewPath: "/m"})
	if res.Err != nil || f.branch("d1")["m/x.md"] != "x" || f.branch("d1")["n/x.md"] != "" {
		t.Errorf("write then rename: %v %v", res.Err, f.branch("d1"))
	}
	// A blind write cannot be laundered through a later op.
	for _, then := range []files.BatchOp{
		{Kind: files.BatchRemove, Path: "/a.md"}, {Kind: files.BatchRename, Path: "/a.md", NewPath: "/z.md"},
	} {
		res = batch(t, w, files.BatchOp{Kind: files.BatchWrite, Path: "/a.md", Data: []byte("x")}, then)
		if !errors.Is(res.Err, ErrStale) || f.branch("d1")["a.md"] != site()["a.md"] {
			t.Errorf("blind write then %v: %v", then.Kind, res.Err)
		}
	}
}

func TestMkdirHoldsAFolderUntilAPageIsWritten(t *testing.T) {
	f, w := open(t)
	mkdir := func(p string) error { return errOf(t, w, func(done func(error)) { w.Mkdir(p, done) }) }
	readDir(t, w, "/", "d1")
	if err := mkdir("/new/inner"); err != nil {
		t.Fatal(err)
	}
	if err := mkdir("/guides"); !errors.Is(err, fs.ErrExist) {
		t.Errorf("existing: %v", err)
	}
	root, _ := readDir(t, w, "/", "d1")
	if !strings.HasSuffix(rows(root), "new/") {
		t.Errorf("root = %s", rows(root))
	}
	if sub, err := readDir(t, w, "/new", "d1"); err != nil || rows(sub) != "inner/" {
		t.Errorf("new = %s %v", rows(sub), err)
	}
	if trunk, _ := readDir(t, w, "/", ""); strings.Contains(rows(trunk), "new/") {
		t.Error("pending folder shown on trunk")
	}
	if err := rename(t, w, "/new", "/moved"); err != nil {
		t.Fatal(err)
	}
	if len(f.requests("save_many")) != 0 {
		t.Error("an empty folder was sent")
	}
	if err := write(t, w, "/moved/inner/p.md", doc("P", "p")); err != nil {
		t.Fatal(err)
	}
	got, _ := readDir(t, w, "/moved/inner", "d1")
	if rows(got) != "p.md|P" {
		t.Errorf("after write = %s", rows(got))
	}
	// git drops the folder with its last page.
	if err := remove(t, w, "/moved/inner/p.md"); err != nil {
		t.Fatal(err)
	}
	if _, err := readDir(t, w, "/moved", "d1"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("folder remained: %v", err)
	}
	if err := mkdir("/tmp"); err != nil {
		t.Fatal(err)
	}
	if err := remove(t, w, "/tmp"); err != nil {
		t.Fatal(err)
	}
	if _, err := readDir(t, w, "/tmp", "d1"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("removed pending: %v", err)
	}
}

func TestRefs(t *testing.T) {
	f, w := open(t)
	var r result[[]files.Ref]
	w.Refs("", r.set)
	refs, err := r.wait(t, w)
	if err != nil || !slices.Equal(refs, []files.Ref{"", "d1"}) || w.RefName("d1") != "My draft" {
		t.Errorf("refs = %v %v %q", refs, err, w.RefName("d1"))
	}
	// Somebody published or discarded it.
	f.mu.Lock()
	f.answer = func(op string, _ map[string]any) (int, any, bool) {
		return 200, map[string]any{"drafts": []any{}}, op == "drafts.list"
	}
	f.mu.Unlock()
	r = result[[]files.Ref]{}
	w.Refs("", r.set)
	if refs, err := r.wait(t, w); err != nil || !slices.Equal(refs, []files.Ref{""}) || w.RefName("d1") != "My draft" {
		t.Errorf("then refs = %v %v %q", refs, err, w.RefName("d1"))
	}
}

func TestAFailureIsReportedAndARetryLosesNothing(t *testing.T) {
	f, w := open(t)
	var seen []error
	w.SubscribeError(func(err error) { seen = append(seen, err) })
	readFile(t, w, "/a.md", "d1")
	errOf(t, w, func(done func(error)) { w.Mkdir("/pending", done) })

	// Offline: a loopback server that drops each connection without replying,
	// so every request fails at once with a transport error. A closed port
	// can hang instead of being refused in a sandbox, so no 127.0.0.1:1.
	offline := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if hj, ok := w.(http.Hijacker); ok {
			if conn, _, err := hj.Hijack(); err == nil {
				_ = conn.Close()
				return
			}
		}
	}))
	t.Cleanup(offline.Close)
	w.mu.Lock()
	w.conn.base = offline.URL
	w.mu.Unlock()
	if _, err := readDir(t, w, "/", "d1"); err == nil {
		t.Error("listing succeeded offline")
	}
	if err := write(t, w, "/a.md", doc("Alpha", "offline")); err == nil {
		t.Error("write succeeded offline")
	}
	if len(seen) != 2 {
		t.Errorf("errors = %v", seen)
	}
	w.mu.Lock()
	w.conn.base = f.url
	w.mu.Unlock()
	if err := write(t, w, "/a.md", doc("Alpha", "offline")); err != nil {
		t.Errorf("retry: %v", err)
	}
	root, err := readDir(t, w, "/", "d1")
	if err != nil || !strings.Contains(rows(root), "pending/") {
		t.Errorf("after retry = %s %v", rows(root), err)
	}

	f.with(func() { f.token = "rotated" })
	var pe *PluginError
	if _, err := readFile(t, w, "/a.md", "d1"); !errors.As(err, &pe) || pe.Status != http.StatusForbidden || !errors.Is(err, fs.ErrPermission) {
		t.Errorf("forbidden: %v", err)
	}
}

func TestServerChangedReloadsThatRef(t *testing.T) {
	f, w := open(t)
	readDir(t, w, "/", "")
	readDir(t, w, "/", "d1")
	f.set("", "new.md", doc("New", "n"))
	var all, trunk, draft int
	w.Changes().Subscribe(func(files.FSChange) { all++ })
	w.At("").Changes().Subscribe(func(files.FSChange) { trunk++ })
	w.At("d1").Changes().Subscribe(func(files.FSChange) { draft++ })

	ev, ok := DecodeChange(json.RawMessage(`{"data":{"events":{"eventType":"wiki.changed","payload":{"draft":"","head":"abc","paths":["new.md"]}}}}`))
	if !ok || ev.Draft != "" || ev.Head != "abc" || !slices.Equal(ev.Paths, []string{"/new.md"}) {
		t.Fatalf("DecodeChange = %+v, %v", ev, ok)
	}
	w.ServerChanged(ev)
	w.Poll()
	if all != 1 || trunk != 1 || draft != 0 {
		t.Errorf("changes heard: all %d, trunk %d, draft %d; want 1, 1, 0", all, trunk, draft)
	}
	got, _ := readDir(t, w, "/", "")
	if !strings.Contains(rows(got), "new.md") {
		t.Errorf("root = %s", rows(got))
	}
	readDir(t, w, "/", "d1")
	if n := len(f.requests("tree")); n != 3 {
		t.Errorf("%d tree requests, want the draft's kept", n)
	}
	if len(f.requests("refresh")) != 0 {
		t.Error("asked the plugin to reload")
	}
	// Refresh, for a reconnect, is every ref.
	w.Refresh()
	w.Poll()
	if trunk != 2 || draft != 1 {
		t.Errorf("after Refresh: trunk %d, draft %d", trunk, draft)
	}
	for _, bad := range []string{
		`{}`, `nope`, `{"data":{"events":{"eventType":"git.changed","payload":{"draft":""}}}}`,
		`{"data":{"events":{"eventType":"wiki.changed","payload":null}}}`,
		`{"data":{"events":{"eventType":"wiki.changed","payload":{}}}}`,
	} {
		if _, ok := DecodeChange(json.RawMessage(bad)); ok {
			t.Errorf("decoded %s", bad)
		}
	}
}

// The tree names every folder page, so nothing is probed; an older plugin's
// does not, and gives the same result through probes.
func TestFolderPagesWithAndWithoutTheTreeNamingThem(t *testing.T) {
	for _, old := range []bool{false, true} {
		f, w := open(t)
		f.with(func() { f.old = old })
		f.set("d1", "guides/index.md", doc("Second page", "i"))
		for dir, want := range map[string]string{"/": "/_index.md", "/guides": "/guides/_index.md"} {
			readDir(t, w, "/", "d1")
			if got, ok := w.FolderPageAt(dir, "d1"); !ok || got != want {
				t.Errorf("old=%v: page of %s = %q, want %q", old, dir, got, want)
			}
		}
		if n := len(f.requests("page")); (n == 0) == old {
			t.Errorf("old=%v: %d pages probed", old, n)
		}
		if err := errOf(t, w, func(done func(error)) { w.At("d1").Rename("/guides", "/help", done) }); err != nil {
			t.Fatal(err)
		}
		if f.branch("d1")["help/index.md"] == "" {
			t.Errorf("old=%v: the second folder page did not move", old)
		}
		if _, err := readFile(t, w, "/none.md", "d1"); errors.Is(err, fs.ErrNotExist) == old {
			t.Errorf("old=%v: missing page = %v", old, err)
		}
	}
}

// A modern wiki with no folder page anywhere is probed once, not on each load.
func TestNoFolderPages(t *testing.T) {
	f := newFake(t, map[string]string{"_index.md": doc("Home", "h"), "a.md": doc("A", "a")})
	w := New(f.url, f.token)
	readDir(t, w, "/", "")
	f.with(func() { delete(f.branches[""], "_index.md") })
	w.Refresh()
	readDir(t, w, "/", "")
	if _, ok := w.FolderPageAt("/", ""); ok || len(f.requests("page")) != 0 {
		t.Errorf("root page %v, %d probes", ok, len(f.requests("page")))
	}
}

func TestAViewStaysAtItsRef(t *testing.T) {
	f, w := open(t)
	w.SetDraft("")
	f.set("d1", "a.md", doc("A", "draft text"))
	trunk, draft := w.At(""), w.At("d1")
	if w.At("d1") != draft || draft.Ref() != "d1" {
		t.Error("At does not answer the same view")
	}
	var r result[[]byte]
	draft.ReadFile("/a.md", "", r.set) // the ref a page passes when it knows none
	if b, err := r.wait(t, w); err != nil || !strings.Contains(string(b), "draft text") {
		t.Errorf("read %q, %v", b, err)
	}
	if err := errOf(t, w, func(done func(error)) { draft.WriteFile("/a.md", []byte(doc("A", "saved")), done) }); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(f.branch("d1")["a.md"], "saved") || strings.Contains(f.branch("")["a.md"], "saved") {
		t.Error("the write did not land in the draft alone")
	}
	for what, call := range map[string]func(func(error)){
		"write": func(done func(error)) { trunk.WriteFile("/a.md", []byte("x"), done) },
		"mkdir": func(done func(error)) { trunk.Mkdir("/n", done) },
		"rm":    func(done func(error)) { trunk.Remove("/a.md", done) },
	} {
		if err := errOf(t, w, call); !errors.Is(err, ErrNoDraft) {
			t.Errorf("%s on the published pages: %v", what, err)
		}
	}
}

func TestImagesOfAPage(t *testing.T) {
	f, w := open(t)
	f.with(func() {
		f.images = map[string][]byte{"guides/images/x.png": []byte("X"), "static/images/s.png": []byte("S")}
	})
	got := make(chan map[string][]byte, 2)
	w.At("d1").FetchDocRelativeAsync(t.Context(), "/guides/setup.md",
		[]string{"images/x.png", "/images/s.png", "images/none.png", "icon:home", "data:image/png;base64,AA", "https://h/x.png"},
		func(m map[string][]byte) { got <- m })
	m := <-got
	if len(m) != 2 || string(m["images/x.png"]) != "X" || string(m["/images/s.png"]) != "S" {
		t.Errorf("images = %q", m)
	}
	reqs := f.requests("image.read")
	if len(reqs) != 3 {
		t.Fatalf("%d images asked for, want the three paths", len(reqs))
	}
	for _, r := range reqs {
		if r["slug"] != "guides/setup" || r["draft"] != "d1" {
			t.Errorf("request = %v", r)
		}
	}
}

// Concurrent use under -race.
func TestConcurrentUse(t *testing.T) {
	_, w := open(t)
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		tick := time.NewTicker(time.Millisecond)
		defer tick.Stop()
		for range 20 {
			<-tick.C
			w.Refresh()
			w.CachedPages("d1")
			w.FolderPage("/guides")
		}
	}()
	n := 0
	for range 20 {
		w.ReadDir("/guides", "d1", func([]files.FileEntry, error) { n++ })
		w.ReadFile("/a.md", "d1", func([]byte, error) { n++ })
		w.WriteFile("/w.md", []byte("x"), func(error) { n++ })
		w.Poll()
	}
	<-finished
	pump(t, w, "all done", func() bool { return n == 60 })
}

func TestDependencies(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", ".").CombinedOutput()
	if err != nil {
		t.Fatalf("go list: %v\n%s", err, out)
	}
	for dep := range strings.Lines(string(out)) {
		dep = strings.TrimSpace(dep)
		for _, bad := range []string{"/pages", "/cards", "/widgets", "/designer", "/app/models", "/app/catalog"} {
			if strings.HasPrefix(dep, "example.com/garnish") && strings.Contains(dep, bad) {
				t.Errorf("depends on %s", dep)
			}
		}
	}
}

func TestBuildsForTheBrowser(t *testing.T) {
	if testing.Short() {
		t.Skip("cross-compiles; TestDependencies holds the closure under -short")
	}
	cmd := exec.Command("go", "build", ".")
	cmd.Env = append(os.Environ(), "GOOS=js", "GOARCH=wasm", "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("js/wasm build: %v\n%s", err, out)
	}
}
