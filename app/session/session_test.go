package session

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"example.com/garnish/internal/testconfig"
)

// redirectConfig points the config dir at a temp dir and turns persistence on
// for the test.
func redirectConfig(t *testing.T) {
	t.Helper()
	testconfig.Redirect(t)
	enabled = true
	t.Cleanup(func() { enabled = false })
}

// Persistence is opt-in precisely so the pages tests, which build the whole
// shell, can't read or clobber a developer's real session file.
func TestDisabled_TouchesNothing(t *testing.T) {
	testconfig.Redirect(t)

	if err := Save(State{Tab: 2, Document: "x.go"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(Path()); !os.IsNotExist(err) {
		t.Fatalf("Save wrote %s with persistence off", Path())
	}
	if got := Load(); !reflect.DeepEqual(got, State{}) {
		t.Fatalf("Load returned %+v with persistence off", got)
	}
}

func TestLoadSave_RoundTrip(t *testing.T) {
	redirectConfig(t)
	if got := Load(); got.Tab != 0 || got.Document != "" {
		t.Fatalf("a missing file must load as a zero State, got %+v", got)
	}

	want := State{Tab: 3, Document: `C:\proj\page.glimmer.go`, Project: `C:\proj`}
	if err := Save(want); err != nil {
		t.Fatal(err)
	}
	if got := Load(); !reflect.DeepEqual(got, want) {
		t.Fatalf("round trip lost data: got %+v want %+v", got, want)
	}
}

// Files written before the project field existed must load as
// project-less rather than failing to open.
func TestLoad_OldFileWithoutProject(t *testing.T) {
	redirectConfig(t)
	p := Path()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(`{"tab":2,"document":"x.go"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	got := Load()
	if got.Tab != 2 || got.Document != "x.go" || got.Project != "" {
		t.Fatalf("old file must load project-less, got %+v", got)
	}
	if got.ProjectRestorable() {
		t.Fatal("empty project must not restore")
	}
}

func TestLoad_SurvivesACorruptFile(t *testing.T) {
	redirectConfig(t)
	p := Path()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := Load(); got.Tab != 0 || got.Document != "" {
		t.Fatalf("a corrupt file must load as a zero State, got %+v", got)
	}
}

func TestLoad_ClampsANegativeTab(t *testing.T) {
	redirectConfig(t)
	if err := Save(State{Tab: -4}); err != nil {
		t.Fatal(err)
	}
	if got := Load(); got.Tab != 0 {
		t.Fatalf("a negative tab must clamp to the first destination, got %d", got.Tab)
	}
}

// Per-project entries keep rail indices from leaking across projects.
func TestSaveProject_MergesPerProject(t *testing.T) {
	redirectConfig(t)
	if err := SaveProject(`C:\a`, 2, `C:\a\one.go`); err != nil {
		t.Fatal(err)
	}
	if err := SaveProject(`C:\b`, 5, `C:\b\two.go`); err != nil {
		t.Fatal(err)
	}
	got := Load()
	if a := got.ForProject(`C:\a`); !reflect.DeepEqual(a, ProjectState{Tab: 2, Document: `C:\a\one.go`}) {
		t.Errorf("project A lost: %+v", a)
	}
	if b := got.ForProject(`C:\b`); !reflect.DeepEqual(b, ProjectState{Tab: 5, Document: `C:\b\two.go`}) {
		t.Errorf("project B lost: %+v", b)
	}
	// Top level mirrors the latest project for older builds.
	if got.Tab != 5 || got.Document != `C:\b\two.go` || got.Project != `C:\b` {
		t.Errorf("top level does not mirror latest: %+v", got)
	}
}

// Each person has a voice chat of their own in a project, and a tab change keeps them all.
func TestSetVoiceChat_PerPerson(t *testing.T) {
	redirectConfig(t)
	if err := SaveProject("/lab", 1, "/lab/a.go"); err != nil {
		t.Fatal(err)
	}
	for person, ticket := range map[string]string{"ann": "t-ann", "bea": "t-bea"} {
		if err := SetVoiceChat("/lab", person, ticket); err != nil {
			t.Fatal(err)
		}
	}
	if err := SaveProject("/lab", 2, "/lab/b.go"); err != nil {
		t.Fatal(err)
	}
	want := ProjectState{Tab: 2, Document: "/lab/b.go", VoiceChats: map[string]string{"ann": "t-ann", "bea": "t-bea"}}
	if got := Load().ForProject("/lab"); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if got := Load().ForProject("/other").VoiceChats["ann"]; got != "" {
		t.Errorf("another project has %q", got)
	}
}

// In the browser everybody's projects are in the same folders, one person at a time.
func TestSetPerson_KeepsPlacesApart(t *testing.T) {
	redirectConfig(t)
	t.Cleanup(func() { SetPerson("", "") })
	const lab, doc = "/repo/lab", "/repo/lab/pages/secret.go"
	at := func(person string) ProjectState {
		SetPerson("/repo", person)
		return Load().ForProject(lab)
	}
	save := func(project string, tab int, doc string) {
		t.Helper()
		if err := SaveProject(project, tab, doc); err != nil {
			t.Fatal(err)
		}
	}
	save(lab, 7, doc) // by an older version, which does not say whose it is
	for _, person := range []string{"", "ann", "bea"} {
		if got := at(person); !reflect.DeepEqual(got, ProjectState{}) {
			t.Errorf("%q gets %+v", person, got)
		}
	}
	at("ann")
	save(lab, 2, doc)
	if err := SetVoiceChat(lab, "ann", "t-ann"); err != nil {
		t.Fatal(err)
	}
	save("", 1, doc) // before the tab is closed with its project
	at("")
	save(lab, 5, doc)
	if err := SetVoiceChat(lab, "ann", "t-nobody"); err != nil {
		t.Fatal(err)
	}
	if got := at("bea"); !reflect.DeepEqual(got, ProjectState{}) {
		t.Errorf("bea gets %+v", got)
	}
	if s := Load(); s.Document != "" || s.Project != "" || s.ForProject("").Document != "" {
		t.Errorf("anybody gets %+v", s)
	}
	save(lab, 3, "")
	want := ProjectState{Tab: 2, Document: doc, VoiceChats: map[string]string{"ann": "t-ann"}}
	if got := at("ann"); !reflect.DeepEqual(got, want) {
		t.Errorf("ann gets %+v, want %+v", got, want)
	}
	save("/repository/lab", 4, "/repository/lab/a.go") // another folder
	if got := Load().ForProject("/repository/lab"); got.Tab != 4 || got.Document == "" || Load().Project != "/repository/lab" {
		t.Errorf("elsewhere: %+v", got)
	}
}

// Files written before per-project state fall back to the top level.
func TestForProject_LegacyFallback(t *testing.T) {
	s := State{Tab: 1, Document: "x.go"}
	if got := s.ForProject(`C:\new`); !reflect.DeepEqual(got, ProjectState{Tab: 1, Document: "x.go"}) {
		t.Fatalf("legacy fallback: got %+v", got)
	}
	if got := (State{}).ForProject(""); !reflect.DeepEqual(got, ProjectState{}) {
		t.Fatalf("zero state: got %+v", got)
	}
	// In a file that has entries, the top level is another project's.
	s.Projects = map[string]ProjectState{`C:\a`: {Tab: 1, Document: "x.go"}}
	if got := s.ForProject(`C:\new`); !reflect.DeepEqual(got, ProjectState{}) {
		t.Fatalf("a project that was never open: got %+v", got)
	}
}

// A project root that vanished between runs must restore as "none".
func TestProjectRestorable(t *testing.T) {
	dir := t.TempDir()

	cases := []struct {
		name string
		dir  string
		want bool
	}{
		{"an existing directory", dir, true},
		{"no project", "", false},
		{"a deleted directory", filepath.Join(dir, "gone"), false},
	}
	for _, c := range cases {
		if got := (State{Project: c.dir}).ProjectRestorable(); got != c.want {
			t.Errorf("%s: ProjectRestorable() = %v, want %v", c.name, got, c.want)
		}
	}
	if got := (State{Project: filepath.Join(dir, "page.glimmer.go")}).ProjectRestorable(); got {
		t.Error("a file is not a project root")
	}
}

// A document that vanished between runs must restore as "none" — otherwise
// every launch after a rename opens with a failure.
func TestRestorable(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "page.glimmer.go")
	if err := os.WriteFile(file, []byte("package p\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name string
		doc  string
		want bool
	}{
		{"an existing file", file, true},
		{"no document", "", false},
		{"a deleted file", filepath.Join(dir, "gone.go"), false},
		{"a directory", dir, false},
	}
	for _, c := range cases {
		if got := (State{Document: c.doc}).Restorable(); got != c.want {
			t.Errorf("%s: Restorable() = %v, want %v", c.name, got, c.want)
		}
	}
}
