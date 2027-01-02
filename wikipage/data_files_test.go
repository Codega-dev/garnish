package wikipage

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"example.com/garnish/app/notify"
	"example.com/garnish/app/wikifs"
	"example.com/garnish/wikipage/wikifake"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
)

// withData is site with data files beside its pages.
func withData() map[string]string {
	pages := site()
	pages["guides/tools.md"] = doc("Tools", "See the [levels](levels.json).")
	pages["guides/levels.json"] = "{\"b\": 1.50,\n\"a\": [1e3]}\n"
	pages["guides/set.yaml"] = "---\ntitle: no page\n---\n"
	return pages
}

func (r *rig) labels() []string {
	var out []string
	for _, n := range r.p.docs.Explorer().VisibleNodes() {
		out = append(out, n.Label)
	}
	return out
}

func TestDataFilesAreInTheListOfADraft(t *testing.T) {
	r := open(t, setup{pages: withData()})
	r.rowsOf("Tools")
	if got := r.labels(); slices.Contains(got, "levels.json") {
		t.Errorf("who reads has %q", got)
	}
	r.draft("d1")
	r.rowsOf("levels.json")
	got := r.labels()
	if tools, at := slices.Index(got, "Tools"), slices.Index(got, "levels.json"); tools < 0 || at < tools {
		t.Errorf("rows %q, want data files after the pages", got)
	}
	r.row(r.p.docs.Explorer().Tree, "set.yaml")
	r.showing("/guides/set.yaml")
	if got := r.ed().Source(); got != "---\ntitle: no page\n---\n" {
		t.Errorf("text %q", got)
	}
	if _, ok := r.ed().Flavor.(editors.PlainTextFlavor); !ok {
		t.Errorf("opened as %T", r.ed().Flavor)
	}
	if got := r.p.PageTitle("/guides/set.yaml"); got != "set.yaml" {
		t.Errorf("titled %q", got)
	}
	for _, it := range r.p.menuItems() {
		if it.Label == "Save as PDF…" {
			t.Error("a data file can be saved as a PDF")
		}
	}
}

func TestSavingJSONIndentsIt(t *testing.T) {
	const want = "{\n  \"b\": 1.50,\n  \"a\": [\n    1e3\n  ]\n}\n"
	for name, save := range map[string]func(*rig){
		"one": func(r *rig) { r.p.docs.SavePath("/guides/levels.json") },
		"all": func(r *rig) { r.p.SaveAll() },
	} {
		t.Run(name, func(t *testing.T) {
			r := open(t, setup{pages: withData()})
			r.draft("d1")
			r.page("/guides/levels.json")
			r.typeText(" ")
			save(r)
			r.until("the save", func() bool { got, _ := r.srv.Page("d1", "guides/levels.json"); return got == want && !r.ed().IsDirty() })
			if got := r.ed().Source(); got != want {
				t.Errorf("the tab shows %q", got)
			}
			// What it is based on now is what was saved.
			r.typeText(" ")
			save(r)
			r.until("the second save", func() bool { return len(r.srv.Requests("save_many")) == 2 && !r.ed().IsDirty() })
			if r.notice() != "" {
				t.Errorf("notice %q", r.notice())
			}
		})
	}
}

func TestInvalidJSONIsShownAndNotSaved(t *testing.T) {
	r := open(t, setup{pages: withData()})
	r.draft("d1")
	r.page("/guides/levels.json")
	r.typeText("x")
	r.until("the error in the text", func() bool {
		return slices.ContainsFunc(r.ed().Diagnostics, func(d editors.Diagnostic) bool {
			return d.InBody() && d.Severity == editors.SeverityError && strings.HasPrefix(d.Message, "Invalid JSON: line 1: ")
		})
	})
	r.p.docs.SavePath("/guides/levels.json")
	r.until("the refusal", func() bool { return strings.Contains(r.notice(), "Not saved. 1 problem") })
	if got := r.rows("wiki-notice-list"); len(got) != 1 || !strings.HasPrefix(got[0], "Invalid JSON: ") {
		t.Errorf("says %q", got)
	}
	if got := r.ed().Source(); got != "x"+withData()["guides/levels.json"] {
		t.Errorf("the text became %q", got)
	}
	// An empty file is no error, and stays empty.
	r.ed().SetSource("")
	r.p.docs.SavePath("/guides/levels.json")
	r.until("the save", func() bool { got, ok := r.srv.Page("d1", "guides/levels.json"); return ok && got == "" })
}

func TestIndentJSON(t *testing.T) {
	for in, want := range map[string]string{
		`{"z":1.0,"a":12345678901234567890}`: "{\n  \"z\": 1.0,\n  \"a\": 12345678901234567890\n}",
		"[]\n":                               "[]\n",
		"":                                   "", " \n": "", "{": "", "{} x": "",
	} {
		if got, ok := indentJSON(in); got != want || ok != (want != "") {
			t.Errorf("%q: %q, %v", in, got, ok)
		}
	}
	if line, msg := jsonError("{\n\"a\": 1,\n}"); line != 3 || !strings.HasPrefix(msg, "Invalid JSON: line 3: ") {
		t.Errorf("line %d, %q", line, msg)
	}
}

// A tab with empty lines in the text, which a merge would keep, shows what was saved too.
func TestIndentingATextWithEmptyLines(t *testing.T) {
	pages := withData()
	pages["guides/levels.json"] = "{\n\n\"a\": 1\n\n\n}\n\n"
	r := open(t, setup{pages: pages})
	r.draft("d1")
	r.page("/guides/levels.json")
	r.typeText(" ")
	r.p.docs.SavePath("/guides/levels.json")
	r.until("the save", func() bool { return len(r.srv.Requests("save_many")) == 1 && !r.ed().IsDirty() })
	if got, _ := r.srv.Page("d1", "guides/levels.json"); got != r.ed().Source() || !strings.HasPrefix(got, "{\n  \"a\": 1\n}\n") {
		t.Errorf("saved %q, the tab shows %q", got, r.ed().Source())
	}
}

func TestALinkToADataFile(t *testing.T) {
	saved := map[string]string{}
	opts := Options{SaveFile: func(name string, data []byte, done func(error)) { saved[name] = string(data); done(nil) }}
	r := open(t, setup{pages: withData(), opts: opts})
	link := func(href string) { r.p.followLink("/guides/tools.md", core.ClassifyLink(href)) }
	r.page("/guides/tools.md")
	link("levels.json")
	r.until("the download", func() bool { return saved["levels.json"] == withData()["guides/levels.json"] })
	if r.p.active != "/guides/tools.md" {
		t.Errorf("%s is in front", r.p.active)
	}
	link("/none.csv")
	r.until("the notice", func() bool { return strings.Contains(r.notice(), "There is no file at /none.csv") })

	r.draft("d1")
	link("levels.json")
	r.showing("/guides/levels.json")
	if len(saved) != 1 {
		t.Errorf("downloaded %v", saved)
	}
}

// A link to a file that is no page and no text gives the reader the file, and so does its
// address; in a draft too.
func TestALinkToAnAttachment(t *testing.T) {
	saved := map[string]int{}
	opts := Options{SaveFile: func(name string, data []byte, done func(error)) { saved[name+" "+string(data)]++; done(nil) }}
	pages := withData()
	pages["guides/chart.pdf"] = "%PDF"
	pages["guides/list.pdf.md"] = doc("How we make a PDF", "x")
	r := open(t, setup{pages: pages, opts: opts})
	link := func(href string) { r.p.followLink("/guides/tools.md", core.ClassifyLink(href)) }
	r.page("/guides/tools.md")
	link("chart.pdf")
	r.until("the download", func() bool { return saved["chart.pdf %PDF"] == 1 })
	r.p.follow(parsePlace("/guides/chart.pdf", false))
	r.until("the download by its address", func() bool { return saved["chart.pdf %PDF"] == 2 })
	if r.p.active != "/guides/tools.md" || r.notice() != "" {
		t.Errorf("%s is in front and says %q", r.p.active, r.notice())
	}
	link("list.pdf") // a page
	r.showing("/guides/list.pdf.md")
	r.page("/guides/tools.md")
	link("none.pdf")
	r.until("the notice", func() bool { return strings.Contains(r.notice(), "There is no file at /guides/none.pdf") })

	r.draft("d1")
	link("chart.pdf")
	r.until("the download from the draft", func() bool { return saved["chart.pdf %PDF"] == 3 })
}

// Two clicks get one file, and the person hears that it is on its way. A large one comes too.
func TestAnAttachmentTakesAWhile(t *testing.T) {
	const size = 26 << 20
	pages, sizes, hold := withData(), []int{}, make(chan struct{})
	pages["guides/film.mp4"] = strings.Repeat("x", size)
	r := open(t, setup{pages: pages,
		opts: Options{SaveFile: func(_ string, data []byte, done func(error)) { sizes = append(sizes, len(data)); done(nil) }},
		srv: func(s *wikifake.Server) {
			s.Hold = func(op string, _ map[string]any) {
				if op == "data.read" {
					<-hold
				}
			}
		}})
	r.page("/guides/tools.md")
	link := core.ClassifyLink("film.mp4")
	r.p.followLink("/guides/tools.md", link)
	r.p.followLink("/guides/tools.md", link)
	if n := r.note(dataTopic + "/guides/film.mp4"); n.Kind != notify.Progress || !strings.Contains(n.Text, "film.mp4") {
		t.Errorf("while it comes: %+v", n)
	}
	close(hold)
	r.until("the file", func() bool { return len(sizes) > 0 })
	r.quiet(100 * time.Millisecond)
	if !slices.Equal(sizes, []int{size}) || len(r.srv.Requests("data.read")) != 1 {
		t.Errorf("files of %v bytes from %d requests", sizes, len(r.srv.Requests("data.read")))
	}
	if n := r.note(dataTopic + "/guides/film.mp4"); n.Kind != notify.Success {
		t.Errorf("after it came: %+v", n)
	}
}

// The address of a file opens the front page under it when nothing is open, also when the
// file cannot be had, and Back does not lead to the file again and again.
func TestTheAddressOfAnAttachment(t *testing.T) {
	h := history(t, "#/guides/chart.pdf")
	n, o := 0, solo()
	o.SaveFile = func(_ string, _ []byte, done func(error)) { n++; done(nil) }
	pages := withData()
	pages["guides/chart.pdf"] = "%PDF"
	r := open(t, setup{pages: pages, opts: o})
	r.showing("/_index.md")
	if n != 1 {
		t.Fatalf("%d files", n)
	}
	r.page("/about.md")
	r.page("/guides/tools.md")
	h.arrive("#/guides/chart.pdf")
	r.until("the file", func() bool { return n == 2 })
	if !r.p.Back() {
		t.Fatal("no Back")
	}
	r.quiet(100 * time.Millisecond)
	if n != 2 || h.url != "#/guides/tools/" || r.p.active != "/guides/tools.md" {
		t.Errorf("Back gave file %d, %s at %s", n, r.p.active, h.url)
	}

	h = history(t, "#/guides/chart.pdf")
	r = open(t, setup{pages: pages, opts: o, srv: func(s *wikifake.Server) {
		s.Answer = func(op string, _ map[string]any) (int, any, bool) {
			return http.StatusInternalServerError, map[string]any{"code": "HANDLER_ERROR", "message": "the disk is full"}, op == "data.read"
		}
	}})
	r.showing("/_index.md")
	if n := r.note(dataTopic + "/guides/chart.pdf"); n.Kind != notify.Error || !strings.Contains(n.Text, "the disk is full") {
		t.Errorf("it says %+v", n)
	}
}

func TestALinkToADataFileOnAnOlderPlugin(t *testing.T) {
	r := open(t, setup{pages: withData(), srv: func(s *wikifake.Server) { s.NoData = true }})
	r.page("/guides/tools.md")
	r.p.followLink("/guides/tools.md", core.ClassifyLink("levels.json"))
	r.until("the notice", func() bool { return strings.Contains(r.notice(), "There is no file at /guides/levels.json") })
	r.draft("d1")
	r.rowsOf("Tools")
	if slices.Contains(r.labels(), "levels.json") {
		t.Error("an older plugin's data files are listed")
	}
}

func TestMovingADataFile(t *testing.T) {
	r := open(t, setup{pages: withData()})
	r.draft("d1")
	_ = r.p.renameEntry(r.rowsOf("levels.json")[0], "heights")
	r.until("the question about the link", func() bool { return r.isOpen("wiki-ask-dialog") })
	r.press("wiki-ask-ok")
	r.until("the new name", func() bool { return r.has("d1", "guides/heights.json") && !r.has("d1", "guides/levels.json") })
	if got, _ := r.srv.Page("d1", "guides/tools.md"); !strings.Contains(got, "[levels](/guides/heights.json)") {
		t.Errorf("the link is now %q", got)
	}
	_ = r.p.moveEntries(r.rowsOf("set.yaml"), "/")
	r.until("the row in its new place", func() bool { return r.has("d1", "set.yaml") && r.rowsOf("set.yaml")[0].Path == "/set.yaml" })
	_ = r.p.deleteEntries(r.rowsOf("set.yaml"))
	r.until("the deletion", func() bool { return !r.has("d1", "set.yaml") })
}

func TestADataFileSomebodyElseSaved(t *testing.T) {
	r := open(t, setup{pages: withData(), srv: func(s *wikifake.Server) { s.Quiet = true }})
	r.draft("d1")
	r.page("/guides/set.yaml")
	r.typeText("mine")
	r.srv.Put("d1", "guides/set.yaml", "theirs\n")
	r.p.docs.SavePath("/guides/set.yaml")
	r.until("the refusal", func() bool { return strings.Contains(r.notice(), "Somebody else changed") })
	r.action("Save my text over theirs")
	r.press("wiki-ask-ok")
	r.until("the save", func() bool { got, _ := r.srv.Page("d1", "guides/set.yaml"); return strings.HasPrefix(got, "mine") })
}

func TestTheAddressOfADataFile(t *testing.T) {
	at := address("wiki", "d1", "/guides/my set.json", "")
	if at != "#/wiki/guides/my%20set.json?draft=d1" {
		t.Errorf("address %q", at)
	}
	if pl := parsePlace(strings.TrimPrefix(at, "#/wiki"), false); pl.href != "/guides/my set.json" || !wikifs.IsDataLink(pl.href) {
		t.Errorf("place %+v", pl)
	}
	if got := guessPath("/guides/tools.md", "my%20set.json"); got != "/guides/my set.json" {
		t.Errorf("guess %q", got)
	}
}
