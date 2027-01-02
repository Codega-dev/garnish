package wikifs

import (
	"cmp"
	"errors"
	"io/fs"
	"net/http"
	"testing"

	"example.com/garnish/wikipage/wikifake"
	"github.com/ricochet2200/glimmer/files"
)

func TestIsAttachment(t *testing.T) {
	for p, want := range map[string]bool{
		"/a/chart.pdf": true, "/a/PIER.PNG": true, "/a/x.docx": true,
		"/a/x.json": false, "/a/x.md": false, "/a/x.ss": false, "/a/.pdf": false, "/a/pdf": false, "/a.pdf/x": false, "/a/x.exe": false,
	} {
		if IsAttachment(p) != want {
			t.Errorf("IsAttachment(%q) = %v", p, !want)
		}
	}
	if !IsAttachmentLink("chart%201.pdf#page=2") || IsAttachmentLink("/a/about-the.pdf/") {
		t.Error("a link is read as another kind")
	}
}

func TestIsDataFile(t *testing.T) {
	for p, want := range map[string]bool{"/a.json": true, "/g/a.YAML": true, "x.yml": true, "/a.csv": true, "/a.txt": true,
		"/a.md": false, "/.json": false, "/a.json/": false, "/a.png": false, "/a": false, "": false} {
		if IsDataFile(p) != want {
			t.Errorf("IsDataFile(%q) = %v", p, !want)
		}
	}
	if !IsDataLink("../x.csv?a=1#b") || IsDataLink("/x/#a.csv") {
		t.Error("a link's query or heading counts as its name")
	}
}

// withData is a wiki with data files, in the draft d1 and published alike.
func withData(t *testing.T, set func(*wikifake.Server)) (*wikifake.Server, *WikiFS) {
	return linked(t, func(s *wikifake.Server) {
		for _, d := range []string{"", "d1"} {
			s.Pages[d]["guides/tides.md"] = doc("Tides", "[levels](levels.json)")
			s.Pages[d]["guides/levels.json"] = `{"a": 1}`
			s.Pages[d]["tables/deep/set.yaml"] = "---\nsigned: x\n---\n"
			s.Pages[d]["words.txt"] = "one\n"
		}
		if set != nil {
			set(s)
		}
	})
}

func TestDataFilesAreRowsOfADraft(t *testing.T) {
	_, w := withData(t, nil)
	list := func(p string, ref files.Ref) string {
		t.Helper()
		got, err := readDir(t, w, p, ref)
		if err != nil {
			t.Fatal(err)
		}
		out := ""
		for _, e := range got {
			out += e.Path + " "
		}
		return out
	}
	if got := list("/guides", "d1"); got != "/guides/setup.md /guides/tides.md /guides/levels.json " {
		t.Errorf("/guides: %s", got)
	}
	if got := list("/tables", "d1") + list("/tables/deep", "d1"); got != "/tables/deep /tables/deep/set.yaml " {
		t.Errorf("a folder of data files: %s", got)
	}
	if got := list("/guides", ""); got != "/guides/setup.md /guides/tides.md " {
		t.Errorf("published: %s", got)
	}
	if pages, _ := w.CachedPages("d1"); len(pages) == 0 {
		t.Error("no pages")
	} else {
		for _, p := range pages {
			if IsDataFile(p.Path) {
				t.Errorf("%s is among the pages", p.Path)
			}
		}
	}
}

func TestDataFilesInAWikiWithLanguages(t *testing.T) {
	_, w := linked(t, func(s *wikifake.Server) {
		s.Languages = []string{"en", "de"}
		s.Pages["d1"] = map[string]string{"en/_index.md": doc("Home", "x"), "en/a.md": doc("A", "x"), "de/a.md": doc("A", "x"),
			"en/x.json": "{}", "de/y.json": "{}", "en/sub/z.csv": "1", "all.txt": "x"}
	})
	got, err := readDir(t, w, "/", "d1")
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, e := range got {
		paths = append(paths, e.Path)
	}
	want := map[string]bool{"/en/a.md": true, "/en/x.json": true, "/en/sub": true, "/all.txt": true}
	if len(paths) != len(want) {
		t.Errorf("rows %q", paths)
	}
	for _, p := range paths {
		if !want[p] {
			t.Errorf("rows %q", paths)
		}
	}
	if sub, err := readDir(t, w, "/en/sub", "d1"); err != nil || len(sub) != 1 {
		t.Errorf("/en/sub: %v, %v", sub, err)
	}
}

func TestAnOlderPluginHasNoDataFiles(t *testing.T) {
	_, w := withData(t, func(s *wikifake.Server) { s.NoData = true })
	if got, err := readDir(t, w, "/guides", "d1"); err != nil || len(got) != 2 {
		t.Errorf("rows %v, %v", got, err)
	}
	var err error
	done := false
	w.At("").DataFile("/guides/tides.md", "levels.json", func(_ string, _ []byte, e error) { err, done = e, true })
	pump(t, w, "the answer", func() bool { return done })
	if !errors.Is(err, ErrNoDataFiles) {
		t.Errorf("err = %v", err)
	}
}

func TestDownloadingADataFile(t *testing.T) {
	srv, w := withData(t, nil)
	get := func(from, href string) (name, data string, err error) {
		t.Helper()
		done := false
		w.At("").DataFile(from, href, func(n string, b []byte, e error) { name, data, err, done = n, string(b), e, true })
		pump(t, w, "the file", func() bool { return done })
		return name, data, err
	}
	for from, href := range map[string]string{"/guides/tides.md": "levels.json#x", "/": "/guides/levels.json"} {
		if name, data, err := get(from, href); err != nil || name != "levels.json" || data != `{"a": 1}` {
			t.Errorf("%s: %q %q %v", href, name, data, err)
		}
	}
	if _, _, err := get("/", "/none.json"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a missing file: %v", err)
	}
	srv.With(func() { srv.DeadLinks = 1 })
	if _, data, err := get("/", "/words.txt"); err != nil || data != "one\n" {
		t.Errorf("after a link that was over: %q %v", data, err)
	}
}

// A large file gets more time than a call or an image: the client's covers all of its bytes.
func TestALargeFileHasTime(t *testing.T) {
	_, w := withData(t, nil)
	calls := w.http.Transport
	w.http.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		if r.Method == http.MethodGet {
			return nil, errors.New("read with the client for calls")
		}
		return cmp.Or(calls, http.DefaultTransport).RoundTrip(r)
	})
	var r result[string]
	w.At("").DataFile("/", "/guides/levels.json", func(_ string, b []byte, err error) { r.set(string(b), err) })
	if pump(t, w, "the file", func() bool { return r.n > 0 }); r.err != nil || r.v != `{"a": 1}` {
		t.Errorf("read %q, %v", r.v, r.err)
	}
	if w.patient.Timeout <= w.http.Timeout {
		t.Errorf("%v is no more than %v", w.patient.Timeout, w.http.Timeout)
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestSavingDataFiles(t *testing.T) {
	srv, w := withData(t, nil)
	w.SetDraft("d1")
	if got, err := readFile(t, w, "/guides/levels.json", "d1"); err != nil || got != `{"a": 1}` {
		t.Fatalf("%q %v", got, err)
	}
	if err := write(t, w, "/guides/levels.json", "[1]"); err != nil {
		t.Fatal(err)
	}
	if err := write(t, w, "/empty.txt", ""); err != nil {
		t.Errorf("an empty file: %v", err)
	}
	var invalid *InvalidError
	if err := write(t, w, "/guides/levels.json", "[1"); !errors.As(err, &invalid) || invalid.NewErrors[0].Code != "invalid_json" {
		t.Errorf("no JSON: %v", err)
	}
	for _, to := range []string{"/guides/levels.md", "/guides/levels"} {
		if err := rename(t, w, "/guides/levels.json", to); !errors.Is(err, ErrNotPage) {
			t.Errorf("to %s: %v", to, err)
		}
	}
	if err := rename(t, w, "/guides/tides.md", "/guides/tides.txt"); !errors.Is(err, ErrNotPage) {
		t.Errorf("a page to a data file: %v", err)
	}
	if err := rename(t, w, "/words.txt", "/list.csv"); err != nil {
		t.Fatal(err)
	}
	// A folder goes with its data files, whatever is written in them.
	if err := rename(t, w, "/tables", "/sets"); err != nil {
		t.Fatal(err)
	}
	if err := remove(t, w, "/empty.txt"); err != nil {
		t.Fatal(err)
	}
	for p, want := range map[string]bool{"guides/levels.json": true, "list.csv": true, "words.txt": false, "sets/deep/set.yaml": true, "tables/deep/set.yaml": false, "empty.txt": false} {
		if _, ok := srv.Page("d1", p); ok != want {
			t.Errorf("%s is there: %v", p, ok)
		}
	}
	if err := remove(t, w, "/sets"); err != nil {
		t.Error(err)
	}
	if got := w.LinkTo("/a.md", "/tables/my set.json"); got != "/tables/my%20set.json" {
		t.Errorf("link %q", got)
	}
}
