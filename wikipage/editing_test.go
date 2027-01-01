package wikipage

import (
	"bytes"
	"fmt"
	"image"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"example.com/garnish/app/notify"
	"example.com/garnish/app/wikifs"
	"example.com/garnish/wikipage/wikifake"
	"github.com/ricochet2200/glimmer/browser"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/overlay"
	"github.com/ricochet2200/glimmer/render"
)

// Findings of the server appear as you type, with a fix that works, and an
// answer about older text never lands.
func TestChecksAsYouType(t *testing.T) {
	r := open(t, setup{})
	r.draft("d1")
	r.page("/about.md")
	ed := r.ed()
	ed.SetSource(doc("About us", "See [tools](/guides/tols/)."))
	r.until("the finding", func() bool { return r.p.bar.pill.Errors() == 1 })
	req := r.srv.Requests("validate")
	last := req[len(req)-1].Body
	sent := last["files"].([]any)[0].(map[string]any)
	if last["draft"] != "d1" || sent["path"] != "about.md" || !strings.Contains(sent["source"].(string), "/guides/tols/") || !strings.Contains(sent["source"].(string), "title: About us") {
		t.Errorf("checked %v", last)
	}
	d := ed.Diagnostics[0]
	if d.WholeFile || len(d.Fixes) != 1 {
		t.Fatalf("finding = %+v, want it on the link with a fix", d)
	}
	d.Fixes[0].Apply(ed)
	contains(t, "fixed", ed.Source(), "](/guides/tools/)")
	r.until("no finding", func() bool { return r.p.bar.pill.Errors() == 0 })

	// A slow answer about a text that has changed since is dropped.
	reached, release := make(chan struct{}, 9), make(chan struct{})
	r.srv.With(func() {
		r.srv.Hold = func(op string, body map[string]any) {
			if op == "validate" && strings.Contains(body["files"].([]any)[0].(map[string]any)["source"].(string), "/old/") {
				reached <- struct{}{}
				<-release
			}
		}
	})
	ed.SetSource(doc("About us", "[a](/old/)"))
	r.typeText("x ") // setting a source asks for no check; typing does
	r.until("the slow check", func() bool { return len(reached) > 0 })
	ed.SetSource(doc("About us", "[a](/new1/) [b](/new2/)"))
	r.typeText("y ")
	r.until("the newer findings", func() bool { return r.p.bar.pill.Errors() == 2 })
	close(release)
	r.quiet(150 * time.Millisecond)
	if r.p.bar.pill.Errors() != 2 {
		t.Error("the old answer replaced the new one")
	}
}

// ValidateNow runs on the UI goroutine, after a quick fix: it must not wait for
// the server.
func TestChecksNeverBlockTheWindow(t *testing.T) {
	r := open(t, setup{})
	r.draft("d1")
	start, before := time.Now(), len(r.srv.Requests("validate"))
	r.ed().ValidateNow()
	if d := time.Since(start); d > 300*time.Millisecond || len(r.srv.Requests("validate")) != before {
		t.Errorf("ValidateNow took %s", d)
	}
}

func TestNothingIsCheckedWhileReading(t *testing.T) {
	r := open(t, setup{srv: func(s *wikifake.Server) { s.Pages[""]["about.md"] = doc("About us", "[x](/none/)") }})
	r.page("/about.md")
	r.quiet(1300 * time.Millisecond)
	if n := len(r.srv.Requests("validate")); n != 0 {
		t.Errorf("%d checks of a published page", n)
	}
}

func TestAFailedCheckIsNoError(t *testing.T) {
	r := open(t, setup{})
	r.draft("d1")
	stop := r.refuse("validate", http.StatusBadGateway, "", "resting")
	defer stop()
	r.typeText("x ")
	r.until("the word about it", func() bool {
		return slices.ContainsFunc(r.ed().Diagnostics, func(d editors.Diagnostic) bool { return strings.Contains(d.Message, "resting") })
	})
	if r.p.bar.pill.Errors()+r.p.bar.pill.Warnings() != 0 {
		t.Error("it counts as a problem of the page")
	}
}

func metaPanel(r *rig, path string) *editors.MetaPanel {
	return core.FindByID(r.p, "editor-"+path+"-meta").(*editors.MetaPanel)
}

// The settings form comes from the server's schema: folder fields on folder
// pages only, and what the schema does not know stays byte for byte.
func TestPageSettings(t *testing.T) {
	const src = "---\ntitle: About us   # our name\nlayout: {wide: yes}\nweight: 3\n---\n\nWho we are.\n"
	r := open(t, setup{srv: func(s *wikifake.Server) { s.Pages["d1"]["about.md"] = src }})
	r.draft("d1")
	r.until("the schema", func() bool { return r.p.schema != nil })
	r.page("/about.md")
	page := metaPanel(r, "/about.md")
	page.SetExpanded(true)
	r.frame()
	if page.FieldWidget("bookCollapseSection") != nil || page.FieldWidget("owner") == nil || page.FieldWidget("version") != nil {
		t.Error("the form of a page has the wrong fields")
	}
	r.page("/guides/_index.md")
	folder := metaPanel(r, "/guides/_index.md")
	folder.SetExpanded(true)
	r.frame()
	if folder.FieldWidget("bookCollapseSection") == nil {
		t.Error("the form of a folder lacks its own field")
	}
	if n := len(r.srv.Requests("meta_schema")); n != 1 {
		t.Errorf("the schema was read %d times", n)
	}
	// Opening changed nothing.
	if ed := r.p.docs.EditorAt("/about.md"); ed.IsDirty() || !strings.HasPrefix(ed.Source(), src[:strings.Index(src, "\n\n")]) {
		t.Errorf("opened as %q", ed.Source())
	}
	ed := r.p.docs.EditorAt("/about.md")
	ed.SetMetaValue("weight", editors.MetaValue{Kind: editors.MetaNumber, Num: 4})
	r.p.SaveAll()
	r.until("the save", func() bool { return !r.p.HasUnsavedChanges() })
	saved, _ := r.srv.Page("d1", "about.md")
	contains(t, "saved", saved, "title: About us   # our name\nlayout: {wide: yes}\nweight: 4\n")
}

func TestLinkSuggestionsAndChecks(t *testing.T) {
	r := open(t, setup{})
	r.draft("d1")
	r.page("/guides/tools.md")
	l := linker{r.p, "/guides/tools.md"}
	targets := func(q string) string {
		var out []string
		for _, s := range l.SuggestLinks(q, 20) {
			out = append(out, s.Target)
		}
		return strings.Join(out, " ")
	}
	for q, want := range map[string]string{
		"":          "/ /about/ /guides/ /guides/setup/ /guides/tools/",
		"/guides/s": "/guides/setup/",
		"US":        "/about/",
		"setup":     "/guides/setup/",
		"nothing":   "",
	} {
		if got := targets(q); got != want {
			t.Errorf("suggest %q = %q, want %q", q, got, want)
		}
	}
	if got := l.SuggestLinks("", 2); len(got) != 2 {
		t.Errorf("limit ignored: %d", len(got))
	}
	// The headings of a page that is not open are read once, and then offered.
	r.until("the headings", func() bool { return targets("/guides/setup/#") == "/guides/setup/#next-steps" })
	for target, want := range map[string]string{
		"/about/": "", "about": "", "../about.md": "", "/": "", "setup/": "", "#/tickets/1": "", "https://x.example": "", "mailto:a@b": "",
		"mailto:ab": "That email address has no @.", "/guides/setup/#next-steps": "", "files/x.zip": "",
		"/guides/setup/#none": "No heading #none on that page.",
	} {
		if got := l.CheckLink(target); got != want {
			t.Errorf("CheckLink(%q) = %q, want %q", target, got, want)
		}
	}
	r.until("the server's word on a page that is not listed", func() bool { return l.CheckLink("/nope/") == "No page at /nope/." })
	if fl := r.ed().Flavor.(editors.MarkdownFlavor); fl.Links == nil {
		t.Error("the editor has no link source")
	}
}

func TestHeadingFragments(t *testing.T) {
	d := editors.MarkdownFlavor{}.Parse("# Notes\n\n## Q & A: now\n\n# Notes\n\n> # Größe\n")
	var got []string
	for _, h := range headingsIn(d) {
		got = append(got, h.slug)
	}
	want := []string{"notes", "q--a-now", "notes-1", "größe"}
	if !slices.Equal(got, want) {
		t.Errorf("fragments = %q, want %q", got, want)
	}
	// They are the ones the editor scrolls to.
	ed := editors.NewEditorFromSource("e", "# Notes\n\n## Q & A: now\n\n# Notes\n\n> # Größe\n", editors.MarkdownFlavor{})
	defer ed.Close()
	for _, s := range got {
		if !ed.ScrollToAnchor(s) {
			t.Errorf("the editor knows no heading %q", s)
		}
	}
}

// A link opens its page in a tab, at its heading; other links go to the
// browser.
func TestFollowingLinks(t *testing.T) {
	var opened []string
	browser.SetOpener(func(u string) error { opened = append(opened, u); return nil })
	defer browser.SetOpener(nil)
	r := open(t, setup{srv: func(s *wikifake.Server) {
		s.Pages[""]["guides/setup.md"] = doc("Setup guide", strings.Repeat("Text.\n\n", 80)+"## Next steps\n\nEnd.\n\n"+strings.Repeat("More.\n\n", 80))
	}})
	r.page("/guides/tools.md")
	r.p.followLink("/guides/tools.md", core.ClassifyLink("/guides/setup/#next-steps"))
	r.showing("/guides/setup.md")
	r.until("the heading", func() bool { return r.ed().ScrollOffset() > 200 })
	if got := r.p.docs.OpenPaths(); len(got) < 2 {
		t.Errorf("tabs = %q, want a new one", got)
	}
	r.p.followLink("/guides/setup.md", core.ClassifyLink("tools.md"))
	r.showing("/guides/tools.md")
	r.p.followLink("/guides/tools.md", core.ClassifyLink("../about/"))
	r.showing("/about.md")
	r.p.followLink("/about.md", core.ClassifyLink("https://example.com/x"))
	if !slices.Equal(opened, []string{"https://example.com/x"}) {
		t.Errorf("opened %q", opened)
	}
	r.p.followLink("/about.md", core.ClassifyLink("/gone/"))
	r.until("the notice", func() bool { return strings.Contains(r.notice(), "no page at /gone/") })
	// In a chat answer: from the root, before or after the page is shown.
	r.p.OpenHref("/guides/setup#next-steps")
	r.showing("/guides/setup.md")
}

func TestClickingInTheExplorer(t *testing.T) {
	r := open(t, setup{})
	r.showing("/_index.md")
	fe := r.p.docs.Explorer()
	r.until("the rows", func() bool { return len(fe.VisibleNodes()) == 3 })
	r.row(fe.Tree, "Guides")
	r.showing("/guides/_index.md")
	r.until("the folder to open", func() bool { return len(fe.VisibleNodes()) == 5 })
	r.row(fe.Tree, "Tools")
	r.showing("/guides/tools.md")
	r.row(fe.Tree, "Home")
	r.showing("/_index.md")
}

func TestImagesShow(t *testing.T) {
	data := pngOf(t, 1)
	r := open(t, setup{srv: func(s *wikifake.Server) {
		s.Pages[""]["about.md"] = doc("About us", "![a](images/a.png)\n\n![b](images/none.png)")
		s.Images["images/a.png"] = data
	}})
	r.page("/about.md")
	load := func(ref string) image.Image { return r.ed().Flavor.(editors.MarkdownFlavor).OnLoadImage(ref) }
	r.until("the image", func() bool { return load("images/a.png") != nil })
	r.until("the missing one", func() bool { return imageHost{r.p, "/about.md"}.ImageMissing("images/none.png") })
}

func TestNewPages(t *testing.T) {
	r := open(t, setup{})
	r.draft("d1")
	r.page("/guides/setup.md")
	r.menu("New page…")
	contains(t, "where", r.text("wiki-new-where"), "Guides")
	r.press("wiki-new-ok")
	contains(t, "error", r.text("wiki-new-error"), "title")
	r.p.input("wiki-new-title").SetText("Q: what now?")
	stop := r.refuse("save_many", http.StatusBadGateway, "", "disk full")
	r.press("wiki-new-ok")
	r.until("the failure", func() bool { return strings.Contains(r.text("wiki-new-error"), "disk full") })
	stop()
	r.press("wiki-new-ok")
	r.showing("/guides/q-what-now.md")
	src, _ := r.srv.Page("d1", "guides/q-what-now.md")
	if src != "---\ntitle: \"Q: what now?\"\n---\n\n" {
		t.Errorf("created %q", src)
	}
	if !r.ed().Editable() || r.isOpen("wiki-new-dialog") {
		t.Error("the new page is not open for writing")
	}
	// A folder comes with its page. The explorer's button asks the same way.
	fe := r.p.docs.Explorer()
	if fe.OnNewFolder != nil || !fe.OnNewFileRequested("/guides") {
		t.Fatal("the explorer makes files of its own")
	}
	r.p.input("wiki-new-title").SetText("How to")
	r.press("wiki-new-folder")
	r.press("wiki-new-ok")
	r.showing("/guides/how-to/_index.md")
}

// Somebody can name the file themselves, and with it folders, each of which gets a page in
// the same save.
func TestNewPageWithAFileName(t *testing.T) {
	r := open(t, setup{})
	r.draft("d1")
	r.page("/guides/setup.md")
	create := func(title, name string) {
		r.menu("New page…")
		if got := r.p.input("wiki-new-file").Text(); got != "" {
			t.Errorf("the dialog opens with the name %q", got)
		}
		r.p.input("wiki-new-title").SetText(title)
		r.p.input("wiki-new-file").SetText(name)
		r.press("wiki-new-ok")
	}
	create("Bowline and other knots", "knots.md")
	r.showing("/guides/knots.md")
	if src, _ := r.srv.Page("d1", "guides/knots.md"); src != "---\ntitle: Bowline and other knots\n---\n\n" {
		t.Errorf("created %q", src)
	}
	saves := len(r.srv.Requests("save_many"))
	create("Splices", "rope-work/old/splices")
	r.showing("/guides/rope-work/old/splices.md")
	for file, title := range map[string]string{"guides/rope-work/_index.md": "Rope work", "guides/rope-work/old/_index.md": "Old"} {
		if src, _ := r.srv.Page("d1", file); src != "---\ntitle: "+title+"\n---\n\n" {
			t.Errorf("%s is %q", file, src)
		}
	}
	if n := len(r.srv.Requests("save_many")) - saves; n != 1 {
		t.Errorf("%d saves", n)
	}
	r.page("/guides/setup.md")
	for name, want := range map[string]string{"../x": "no name for a page", "SETUP": "a page at this address"} {
		create("Other", name)
		r.until("the reason for "+name, func() bool { return strings.Contains(r.text("wiki-new-error"), want) })
		r.press("wiki-new-cancel")
	}
	if n := len(r.srv.Requests("save_many")) - saves; n != 1 {
		t.Error("a refused name was saved")
	}
}

func TestNewFile(t *testing.T) {
	var pages []wikifs.Page
	for _, file := range []string{"/_index.md", "/guides/setup.md", "/guides/talk.ss", "/guides/yard/_index.md", "/guides/loft/sails.md"} {
		pages = append(pages, wikifs.Page{Path: file, Slug: wikifs.Slug(file)})
	}
	for _, c := range []struct {
		folder, name string
		asFolder     bool
		deck         bool
		want         string // a path, or a part of the reason
	}{
		{folder: "/guides", name: "knots", want: "/guides/knots.md"},
		{folder: "/guides", name: "Knots.MD", want: "/guides/Knots.md"},
		{folder: "/guides", name: "knots.ss", want: "/guides/knots.md"},
		{folder: "/guides", name: "knots.md", deck: true, want: "/guides/knots.ss"},
		{folder: "/guides", name: "v1.2 – été", want: "/guides/v1.2 – été.md"},
		{folder: "/guides", name: "knots", asFolder: true, want: "/guides/knots/_index.md"},
		{folder: "/guides", name: "knots/_index", asFolder: true, want: "/guides/knots/_index.md"},
		{folder: "/", name: "GUIDES/Yard/crane", want: "/guides/yard/crane.md"},
		{folder: "/guides", name: "loft", asFolder: true, want: "/guides/loft/_index.md"},
		{folder: "/guides", name: "Loft", want: "there is a folder of this name"},
		{folder: "/guides", name: "yard", want: "a page at this address"},
		{folder: "/guides", name: "yard", asFolder: true, want: "a page at this address"},
		{folder: "/guides", name: "yard/index", want: "a page at this address"},
		{folder: "/guides", name: "Setup", want: "a page at this address"},
		{folder: "/guides", name: "setup", asFolder: true, want: "a page at this address"},
		{folder: "/guides", name: "talk", want: "a page at this address"},
		{folder: "/", name: "Static/x", want: "is not for pages"},
		{folder: "/", name: "static", want: "/static.md"},
		{folder: "/guides", name: "static/x", want: "/guides/static/x.md"},
	} {
		got, err := newFile(c.folder, c.name, c.asFolder, c.deck, pages)
		if err != nil {
			got = err.Error()
		}
		if got != c.want && (err == nil || !strings.Contains(got, c.want)) {
			t.Errorf("%q in %s: %s, want %s", c.name, c.folder, got, c.want)
		}
	}
	for _, name := range []string{".md", "../x", "a/../b", "..", ".x", "a//b", "/a", "a/", `a\b`, "C:x", "a?", "a#b", "50%", "con", "aux.txt", "x.", " a/b", "setup.md/x", "a/TALK.SS/x", "a\x00", "a\nb", strings.Repeat("a", 300)} {
		if got, err := newFile("/guides", name, false, false, pages); err == nil {
			t.Errorf("%q makes %q", name, got)
		}
	}
}

func TestNewFolders(t *testing.T) {
	pages := []wikifs.Page{{Path: "/en/_index.md", Slug: "en/_index"}, {Path: "/en/yard/crane.md", Slug: "en/yard/crane"}}
	for file, want := range map[string]string{
		"/en/a.md": "", "/en/yard/b.md": "", "/en/yard/x/y/z.md": "/en/yard/x/y /en/yard/x",
		"/en/yard/x/_index.md": "", "/en/yard/crane/hook.md": "", "/en/yard/x/y/_index.md": "/en/yard/x",
	} {
		if got := strings.Join(newFolders("/en", file, pages), " "); got != want {
			t.Errorf("%s: %q, want %q", file, got, want)
		}
	}
	if got := newFolders("/", "/p/q.md", nil); !slices.Equal(got, []string{"/p"}) {
		t.Errorf("without languages: %q", got)
	}
}

func TestYAMLText(t *testing.T) {
	for in, want := range map[string]string{
		"Setup guide": "Setup guide", "Größe (neu)": "Größe (neu)", "1.10": `"1.10"`, "yes": `"yes"`, "a: b": `"a: b"`,
		"- x": `"- x"`, `say "hi"`: `"say \"hi\""`, "a #b": `"a #b"`, "R&D <x>": `"R&D <x>"`, "x ": `"x "`,
	} {
		if got := yamlText(in); got != want {
			t.Errorf("yamlText(%q) = %s, want %s", in, got, want)
		}
	}
}

func entry(path, label string, dir bool) files.FileEntry {
	return files.FileEntry{Path: path, Name: path[strings.LastIndex(path, "/")+1:], Label: label, IsDir: dir}
}

// Renaming a page changes the links to it in the same save, and nothing else on
// the pages that hold them.
func TestRenameChangesTheLinks(t *testing.T) {
	r := open(t, setup{})
	r.draft("d1")
	r.page("/guides/setup.md")
	_ = r.p.renameEntry(entry("/guides/setup.md", "Setup guide", false), "start")
	r.until("the question", func() bool { return r.isOpen("wiki-ask-dialog") })
	contains(t, "question", r.text("wiki-ask-body"), "“setup” on Welcome", "“setup guide” on Tools", "“here” on Tools")
	r.press("wiki-ask-ok")
	r.showing("/guides/start.md")
	tools, _ := r.srv.Page("d1", "guides/tools.md")
	if tools != doc("Tools", "See the [setup guide](/guides/start/#next-steps) and again [here](/guides/start/).") {
		t.Errorf("tools.md = %q", tools)
	}
	if _, still := r.srv.Page("d1", "guides/setup.md"); still || len(r.srv.Requests("save_many")) != 1 {
		t.Errorf("old page %v, %d saves", still, len(r.srv.Requests("save_many")))
	}
	if slices.Contains(r.p.docs.OpenPaths(), "/guides/setup.md") {
		t.Error("the old page's tab is open")
	}
	r.until("the open page with the new link", func() bool { return strings.Contains(r.p.docs.EditorAt("/_index.md").Source(), "/guides/start/") })
}

func TestDeleteTakesTheLinksOut(t *testing.T) {
	r := open(t, setup{})
	r.draft("d1")
	_ = r.p.deleteEntries([]files.FileEntry{entry("/guides/setup.md", "Setup guide", false)})
	r.until("the question", func() bool { return r.isOpen("wiki-ask-dialog") })
	r.press("wiki-ask-cancel")
	r.quiet(50 * time.Millisecond)
	if len(r.srv.Requests("save_many")) != 0 {
		t.Fatal("Cancel deleted")
	}
	_ = r.p.deleteEntries([]files.FileEntry{entry("/guides/setup.md", "Setup guide", false)})
	r.until("the question", func() bool { return r.isOpen("wiki-ask-dialog") })
	r.press("wiki-ask-ok")
	r.until("it to go", func() bool { return r.note(moveTopic).Kind == notify.Success })
	tools, _ := r.srv.Page("d1", "guides/tools.md")
	if tools != doc("Tools", "See the setup guide and again here.") {
		t.Errorf("tools.md = %q", tools)
	}
}

// The place of a page that was open when it was deleted has it back, and so does its
// address later on. One that was never published is just gone.
func TestADeletedPageCanBeRestored(t *testing.T) {
	r := open(t, setup{})
	r.draft("d1")
	r.page("/about.md")
	text, _ := r.srv.Page("", "about.md") // as it is published
	_ = r.p.deleteEntries([]files.FileEntry{entry("/about.md", "About us", false)})
	r.until("the question", func() bool { return r.isOpen("wiki-ask-dialog") })
	r.press("wiki-ask-ok")
	deleted := func() bool {
		return strings.HasSuffix(r.notice(), " is deleted in this draft. Readers have it until the draft is published.")
	}
	r.until("the offer where the page was", deleted)
	r.page("/guides/tools.md")
	r.p.OpenHref("/about/")
	r.until("the offer at its address", deleted)
	r.action("Restore")
	r.until("the page", func() bool { return r.p.active == "/about.md" && r.ed() != nil && r.notice() == "" })
	if got, _ := r.srv.Page("d1", "about.md"); got != text || r.ed().Source() != strings.TrimSuffix(text, "\n") {
		t.Errorf("came back as %q", got)
	}

	// Somebody else can be faster.
	_ = r.p.deleteEntries([]files.FileEntry{entry("/about.md", "About us", false)})
	r.until("the question", func() bool { return r.isOpen("wiki-ask-dialog") || deleted() })
	if r.isOpen("wiki-ask-dialog") {
		r.press("wiki-ask-ok")
	}
	r.until("the offer again", deleted)
	n := len(r.srv.Requests("draft.revert"))
	r.srv.Put("d1", "about.md", text)
	r.until("it in the list", func() bool {
		return slices.ContainsFunc(r.p.pages(), func(pg wikifs.Page) bool { return pg.Path == "/about.md" })
	})
	r.action("Restore")
	r.showing("/about.md")
	if got := len(r.srv.Requests("draft.revert")); got != n {
		t.Error("it was restored twice")
	}

	_ = r.p.renameEntry(entry("/about.md", "About us", false), "us")
	r.until("the new name or a question", func() bool { return r.isOpen("wiki-ask-dialog") || r.has("d1", "us.md") })
	if r.isOpen("wiki-ask-dialog") {
		r.press("wiki-ask-ok")
	}
	r.showing("/us.md")
	r.page("/guides/tools.md")
	r.p.OpenHref("/about/")
	r.until("where it moved", func() bool { return strings.HasPrefix(r.notice(), "“About us” has moved in this draft.") })
	r.action("Open it")
	r.showing("/us.md")

	r.srv.Put("d1", "new.md", doc("New", "x"))
	r.page("/new.md")
	_ = r.p.deleteEntries([]files.FileEntry{entry("/new.md", "New", false)})
	r.until("it to go", func() bool { return !r.has("d1", "new.md") && r.p.active != "/new.md" })
	r.quiet(100 * time.Millisecond)
	if r.notice() != "" {
		t.Errorf("says %q", r.notice())
	}
}

// The question before a delete says that it cannot be undone only where that is so.
func TestTheQuestionBeforeADelete(t *testing.T) {
	r := open(t, setup{srv: func(s *wikifake.Server) { s.Put("d1", "new.md", doc("New", "x")) }})
	r.draft("d1")
	r.page("/guides/setup.md")
	fe := r.p.docs.Explorer()
	about, added, folder := entry("/about.md", "About us", false), entry("/new.md", "New", false), entry("/guides", "Guides", true)
	asks := func(rows ...files.FileEntry) string {
		return strings.Join(append([]string{fe.DeleteQuestion(rows)}, fe.DeleteWarnings(rows)...), " ")
	}
	const can = "? Only what is published can be restored."
	for _, c := range []struct {
		name string
		rows []files.FileEntry
		want string
	}{
		{"a published page", []files.FileEntry{about}, "Delete 1 item" + can},
		{"a page of the draft", []files.FileEntry{added}, ""},
		{"both", []files.FileEntry{about, added}, "Delete 2 items" + can},
		{"a folder", []files.FileEntry{folder}, "Delete 1 item" + can},
		{"a file that is no page", []files.FileEntry{entry("/prices.csv", "prices.csv", false)}, "Delete 1 item" + can},
	} {
		if got := asks(c.rows...); got != c.want {
			t.Errorf("%s: asks %q, want %q", c.name, got, c.want)
		}
	}

	// A page that moved has its published text back at its old address.
	_ = r.p.renameEntry(entry("/guides/tools.md", "Tools", false), "kit")
	r.until("the move", func() bool { rows := r.rowsOf("Tools"); return len(rows) == 1 && rows[0].Path == "/guides/kit.md" })
	if got := asks(r.rowsOf("Tools")...); got != "Delete 1 item"+can {
		t.Errorf("of a page that moved it asks %q", got)
	}

	r.p.wiki.SetLanguage("de") // the lists are out of date from now on
	if got := asks(added); got != "Delete 1 item"+can {
		t.Errorf("not knowing what is published it asks %q", got)
	}
}

// The whole question is read on the narrowest phone.
func TestTheQuestionBeforeADelete_OnAPhone(t *testing.T) {
	r := open(t, setup{})
	r.draft("d1")
	r.w, r.h = 320, 640
	r.until("the narrow bar", func() bool { return r.visible("wiki-show-pages") })
	r.press("wiki-show-pages")
	fe := r.p.docs.Explorer()
	r.until("the pages", func() bool { return len(r.rowsOf("About us")) == 1 })
	r.p.focus(fe)
	for _, n := range fe.VisibleNodes() {
		if n.Label == "About us" {
			fe.Tree.Select(n)
		}
	}
	r.key(core.KeyDelete)
	r.frame()
	for _, part := range []string{"Head", "Warn0"} {
		var l *inputs.Label
		for _, w := range overlay.Widgets() {
			if at, ok := core.FindByID(w, fe.ID()+".delete"+part).(*inputs.Label); ok {
				l = at
			}
		}
		if l == nil {
			t.Fatalf("there is no %s", part)
		}
		if need := l.Measure(render.Constraints{MaxW: 2000, MaxH: 100}).W; l.Bounds().W < need || l.Bounds().Right() > r.w {
			t.Errorf("%q is at %v and needs %d points", l.Text, l.Bounds(), need)
		}
	}
}

// In a wiki with languages a link names a page without the language's folder, and finds the
// one that the draft deletes too.
func TestADeletedPageOfALanguage(t *testing.T) {
	pages := map[string]string{"en/_index.md": doc("Home", "x"), "en/a.md": doc("A", "x"), "en/b.md": doc("B", "x"), "de/_index.md": doc("Start", "x")}
	r := open(t, setup{pages: pages, srv: func(s *wikifake.Server) { s.Languages = []string{"en", "de"} }})
	r.draft("d1")
	r.page("/en/a.md")
	_ = r.p.deleteEntries([]files.FileEntry{entry("/en/b.md", "B", false)})
	r.until("it to go", func() bool { return !r.has("d1", "en/b.md") })
	r.p.followLink("/en/a.md", core.ClassifyLink("/b/"))
	r.until("the offer", func() bool { return strings.HasPrefix(r.notice(), "“B” is deleted in this draft.") })
	r.action("Restore")
	r.showing("/en/b.md")
}

func TestMovesThatCannotBe(t *testing.T) {
	r := open(t, setup{srv: func(s *wikifake.Server) {
		s.Pages["d1"]["signed.md"] = "---\ntitle: Signed\nsigned:\n  - email: a@b\n---\n\nx\n"
		s.Pages["d1"]["pic.md"] = doc("Pic", "![x](images/x.png)")
	}})
	r.draft("d1")
	r.p.moveEntries([]files.FileEntry{entry("/signed.md", "Signed", false)}, "/guides")
	r.until("the reason", func() bool { return strings.Contains(r.note(moveTopic).Text, "signed") })
	r.p.moveEntries([]files.FileEntry{entry("/pic.md", "Pic", false)}, "/guides")
	r.until("the reason", func() bool { return strings.Contains(r.note(moveTopic).Text, "images cannot move") })
	if len(r.srv.Requests("save_many")) != 0 {
		t.Error("something was sent")
	}
	r.page("/about.md")
	r.typeText("mine ")
	r.p.moveEntries([]files.FileEntry{entry("/about.md", "About us", false)}, "/guides")
	r.until("the reason", func() bool { return strings.Contains(r.note(moveTopic).Text, "Save or discard") })
	contains(t, "text", r.ed().Source(), "mine ")
}

func TestMovingAFolder(t *testing.T) {
	r := open(t, setup{})
	r.draft("d1")
	_ = r.p.renameEntry(entry("/guides", "Guides", true), "help")
	r.until("the question", func() bool { return r.isOpen("wiki-ask-dialog") })
	r.press("wiki-ask-ok")
	r.until("the answer", func() bool { return r.note(moveTopic).Text != "" })
	// tools.md links to setup.md by its old address; both moved, so the server
	// refuses, and the person hears which page has to change first.
	if n := r.note(moveTopic); n.Kind != notify.Error || !strings.Contains(n.Text, "/help/tools.md") {
		t.Errorf("note = %+v", n)
	}
}

func TestRewriteLinks(t *testing.T) {
	one := func(target string, line, occ int) wikifs.InboundLink {
		return wikifs.InboundLink{Target: target, Line: line, Occurrence: occ}
	}
	to := func(wikifs.InboundLink) string { return "/new/" }
	gone := func(wikifs.InboundLink) string { return "" }
	for _, c := range []struct {
		name, src string
		links     []wikifs.InboundLink
		to        func(wikifs.InboundLink) string
		want      string
	}{
		{"plain", "a [x](/old/) b", []wikifs.InboundLink{one("/old/", 1, 0)}, to, "a [x](/new/) b"},
		{"second of two", "[x](/old/) [y](/old/)", []wikifs.InboundLink{one("/old/", 1, 0), one("/old/", 1, 1)}, to, "[x](/new/) [y](/new/)"},
		{"not a longer address", "[x](/old/er/) [y](/old/)", []wikifs.InboundLink{one("/old/", 1, 0)}, to, "[x](/old/er/) [y](/new/)"},
		{"title and brackets", `[a [b] c](</old/> "T")`, []wikifs.InboundLink{one("/old/", 1, 0)}, to, `[a [b] c](</new/> "T")`},
		{"image beside it", "![p](/old/) [y](/old/)", []wikifs.InboundLink{one("/old/", 1, 0)}, to, "![p](/old/) [y](/new/)"},
		{"definition", "[x][r]\n\n[r]: /old/\n", []wikifs.InboundLink{one("/old/", 3, 0)}, to, "[x][r]\n\n[r]: /new/\n"},
		{"unlink", "see [**the** old](/old/ \"T\").", []wikifs.InboundLink{one("/old/", 1, 0)}, gone, "see **the** old."},
		{"other text untouched", "/old/ `[x](/old/x)`\r\n[y](/old/)\r\n", []wikifs.InboundLink{one("/old/", 2, 0)}, to, "/old/ `[x](/old/x)`\r\n[y](/new/)\r\n"},
	} {
		got, err := rewriteLinks(c.src, c.links, c.to)
		if err != nil || got != c.want {
			t.Errorf("%s: %q, %v; want %q", c.name, got, err, c.want)
		}
	}
	for _, c := range []struct {
		src  string
		link wikifs.InboundLink
		to   func(wikifs.InboundLink) string
	}{
		{"no link", one("/old/", 1, 0), to}, {"[x](/old/)", one("/old/", 9, 0), to}, {"[r]: /old/", one("/old/", 1, 0), gone},
	} {
		if got, err := rewriteLinks(c.src, []wikifs.InboundLink{c.link}, c.to); err == nil {
			t.Errorf("%q gave %q, want an error", c.src, got)
		}
	}
}

func TestFindingAPage(t *testing.T) {
	r := open(t, setup{})
	r.until("the pages", func() bool { return len(r.p.pages()) == 5 })
	r.menu("Find a page…")
	r.p.input("wiki-find-query").SetText("guid")
	r.p.findPages("guid")
	if got := r.rows("wiki-find-list"); len(got) != 3 || got[0] != "Guides  ·  /guides/" {
		t.Errorf("found %q, want titles that start with it first", got)
	}
	r.p.findPages("zzz")
	contains(t, "note", r.text("wiki-find-note"), "No page matches")
}

func TestPDF(t *testing.T) {
	var name string
	var data []byte
	save := func(n string, b []byte, done func(error)) { name, data = n, b; done(nil) }
	r := open(t, setup{opts: Options{SaveFile: save}, srv: func(s *wikifake.Server) { s.PDFBytes = []byte("%PDF server") }})
	r.draft("d1")
	r.page("/about.md")
	r.menu("Save as PDF…")
	r.until("the server's PDF", func() bool { return string(data) == "%PDF server" })
	if name != "Page.pdf" {
		t.Errorf("name = %q", name)
	}
	// Text that is not saved, or a server without PDFs: drawn here.
	r.typeText("mine ")
	data = nil
	r.menu("Save as PDF…")
	if !bytes.HasPrefix(data, []byte("%PDF-")) || name != "About us.pdf" {
		t.Errorf("drew %d bytes as %q", len(data), name)
	}
	// Its text is text: fonts embedded with their characters, and no picture of it.
	if !bytes.Contains(data, []byte("/Identity-H")) || !bytes.Contains(data, []byte("ToUnicode")) || bytes.Contains(data, []byte("/DCTDecode")) {
		t.Error("the text in the PDF cannot be selected")
	}
	r.srv.With(func() { r.srv.PDFBytes = nil })
	r.p.openPath("/guides/setup.md", "")
	r.showing("/guides/setup.md")
	data = nil
	r.menu("Save as PDF…")
	r.until("the PDF drawn here", func() bool { return bytes.HasPrefix(data, []byte("%PDF-")) })
}

func TestAskTheWiki(t *testing.T) {
	built := 0
	r := open(t, setup{opts: Options{ChatPanel: func() core.Widget { built++; return inputs.NewLabel("the-chat", "Ask me") }}})
	r.showing("/_index.md")
	if built != 0 {
		t.Fatal("the chat was built before anybody asked")
	}
	r.press("wiki-ask")
	r.press("wiki-ask")
	r.press("wiki-ask")
	r.quiet(400 * time.Millisecond)
	if built != 1 || r.widget("the-chat").Bounds().W == 0 {
		t.Errorf("built %d times, bounds %+v", built, r.widget("the-chat").Bounds())
	}
	plain := open(t, setup{})
	if plain.visible("wiki-ask") {
		t.Error("the button shows without a panel")
	}
}

// What a person asked goes with them, and so does the panel when the host takes the
// offer back.
func TestTheChatGoesWithThePerson(t *testing.T) {
	built, gone := 0, 0
	r := open(t, setup{})
	r.showing("/_index.md")
	r.p.OfferChat(func() core.Widget {
		built++
		w := inputs.NewLabel("the-chat", "Ask me")
		w.AddUnmountCancel(func() { gone++ })
		return w
	})
	there := func() bool { return core.FindByID(r.p, "the-chat") != nil }
	r.press("wiki-ask")
	r.until("the chat", there)
	same := r.p.bind
	same.Token = "a new key"
	r.p.Retarget(same)
	if gone != 0 || !there() {
		t.Error("the chat went with a new key for the same person")
	}
	other := r.p.bind
	other.Token, other.Viewer = "another's", Viewer{ID: "somebody else"}
	r.p.Retarget(other)
	if gone != 1 || there() || !r.visible("wiki-ask") {
		t.Errorf("another person: gone %d, still there %v, button %v", gone, there(), r.visible("wiki-ask"))
	}
	r.press("wiki-ask")
	r.until("their own chat", there)
	r.p.OfferChat(nil)
	if built != 2 || gone != 2 || there() || r.visible("wiki-ask") {
		t.Errorf("offer taken back: built %d, gone %d, still there %v, button %v", built, gone, there(), r.visible("wiki-ask"))
	}
}

// The row of the page in front is the one selected in the explorer, however the
// page came there.
func TestTheExplorerFollowsThePage(t *testing.T) {
	r := open(t, setup{})
	r.showing("/_index.md")
	fe := r.p.docs.Explorer()
	r.until("the rows", func() bool { return len(fe.VisibleNodes()) == 3 })
	marked := func() string {
		out := ""
		for _, n := range fe.SelectedNodes() {
			out += n.Label
		}
		return out
	}
	r.page("/guides/tools.md")
	r.until("its row, in a folder that opens for it", func() bool { return marked() == "Tools" })
	r.page("/about.md")
	r.until("the other's row", func() bool { return marked() == "About us" })
	r.draft("d1")
	r.until("the row in the draft", func() bool { return marked() == "About us" })
}

// The list gets shorter as a click closes a folder at its end, so another row comes
// under the pointer. The click is for the one that was pressed.
func TestAClickOpensThePageOfTheRowThatWasPressed(t *testing.T) {
	pages := site()
	for i := range 60 {
		pages[fmt.Sprintf("berth-%02d.md", i)] = doc(fmt.Sprintf("Berth %02d", i), "Free.")
	}
	r := open(t, setup{pages: pages})
	r.showing("/_index.md")
	r.expand("Guides")
	fe := r.p.docs.Explorer()
	r.until("the folder's pages", func() bool { return strings.HasSuffix(r.listed(), "Guides/ Setup guide Tools") })
	fe.SetScrollOffset(0, 1<<20)
	r.row(fe.Tree, "Guides")
	r.showing("/guides/_index.md")
}
