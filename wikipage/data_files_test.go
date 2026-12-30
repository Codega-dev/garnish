package wikipage

import (
	"slices"
	"strings"
	"testing"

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
