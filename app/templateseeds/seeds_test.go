package templateseeds

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func validSeed() Seed {
	return Seed{
		{Key: "epic", Title: "Onboarding"},
		{Key: "step-1", Parent: "epic", Title: "First step", Owner: "ada", KB: "intro"},
		{Key: "step-2", Parent: "epic", Title: "Second step"},
		{Key: "step-1a", Parent: "step-1", Title: "Subtask"},
	}
}

func TestValidateAcceptsHierarchy(t *testing.T) {
	if err := validSeed().Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
}

func TestValidateRejects(t *testing.T) {
	cases := map[string]Seed{
		"empty":           {},
		"duplicate":       {{Key: "epic", Title: "E"}, {Key: "epic", Title: "E2"}},
		"no title":        {{Key: "epic"}},
		"two roots":       {{Key: "a", Title: "A"}, {Key: "b", Title: "B"}},
		"no root":         {{Key: "a", Parent: "b", Title: "A"}, {Key: "b", Parent: "a", Title: "B"}},
		"unknown":         {{Key: "epic", Title: "E"}, {Key: "s", Parent: "nope", Title: "S"}},
		"self parent":     {{Key: "epic", Title: "E"}, {Key: "s", Parent: "s", Title: "S"}},
		"bad key":         {{Key: "ep ic", Title: "E"}},
		"cycle":           {{Key: "epic", Title: "E"}, {Key: "a", Parent: "b", Title: "A"}, {Key: "b", Parent: "a", Title: "B"}},
		"dangling parent": {{Key: "s", Parent: "epic", Title: "S"}},
	}
	for name, s := range cases {
		if err := s.Validate(); err == nil {
			t.Errorf("%s: expected error, got nil", name)
		}
	}
}

func TestCreateOrderParentsFirst(t *testing.T) {
	// Shuffled input: children before parents.
	s := Seed{
		{Key: "step-1a", Parent: "step-1", Title: "Subtask"},
		{Key: "step-2", Parent: "epic", Title: "Second"},
		{Key: "step-1", Parent: "epic", Title: "First"},
		{Key: "epic", Title: "Onboarding"},
	}
	ordered, err := s.CreateOrder()
	if err != nil {
		t.Fatalf("CreateOrder: %v", err)
	}
	pos := map[string]int{}
	for i, st := range ordered {
		pos[st.Key] = i
	}
	for _, st := range ordered {
		if st.Parent != "" && pos[st.Parent] > pos[st.Key] {
			t.Fatalf("parent %q after child %q", st.Parent, st.Key)
		}
	}
	if ordered[0].Key != "epic" {
		t.Fatalf("epic first, got %q", ordered[0].Key)
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	dir := t.TempDir()
	if err := Save(dir, "acme", validSeed()); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := Load(dir, "acme")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(got) != 4 || got[1].Owner != "ada" || got[1].KB != "intro" {
		t.Fatalf("round trip mismatch: %+v", got)
	}
}

func TestSaveRejectsInvalid(t *testing.T) {
	dir := t.TempDir()
	if err := Save(dir, "bad", Seed{{Key: "epic"}}); err == nil {
		t.Fatalf("expected error for title-less seed")
	}
	if _, err := os.Stat(SeedPath(dir, "bad")); !os.IsNotExist(err) {
		t.Fatalf("invalid seed was persisted")
	}
}

func TestListSortedAndRejected(t *testing.T) {
	dir := t.TempDir()
	for _, slug := range []string{"zeta", "acme", "mid"} {
		if err := Save(dir, slug, validSeed()); err != nil {
			t.Fatalf("Save %s: %v", slug, err)
		}
	}
	badDir := filepath.Join(dir, DirName, "broken")
	if err := os.MkdirAll(badDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(badDir, SeedFileName), []byte("{nope"), 0o644); err != nil {
		t.Fatal(err)
	}
	slugs, rejected := List(dir)
	if len(slugs) != 3 || slugs[0] != "acme" || slugs[1] != "mid" || slugs[2] != "zeta" {
		t.Fatalf("sorted slugs, got %v", slugs)
	}
	if _, ok := rejected["broken"]; !ok {
		t.Fatalf("expected broken in rejected, got %v", rejected)
	}
}

func TestListMissingDir(t *testing.T) {
	slugs, rejected := List(t.TempDir())
	if len(slugs) != 0 || len(rejected) != 0 {
		t.Fatalf("expected empty, got %v %v", slugs, rejected)
	}
}

// TestListWithoutAFileSystem: in the browser build looking up the folder fails
// with ENOSYS, which means no templates.
func TestListWithoutAFileSystem(t *testing.T) {
	slugs, rejected := list(t.TempDir(), func(name string) (os.FileInfo, error) {
		return nil, &os.PathError{Op: "stat", Path: name, Err: syscall.ENOSYS}
	})
	if len(slugs) != 0 || len(rejected) != 0 {
		t.Errorf("no file system: got %v %v, want nothing", slugs, rejected)
	}
}

// TestListReportsAnUnreadableFolder: a template-seeds that exists but cannot
// be read as a folder is reported, not taken for "no templates".
func TestListReportsAnUnreadableFolder(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, DirName), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, rejected := List(dir); rejected[""] == "" {
		t.Errorf("an unreadable folder was not reported: %v", rejected)
	}
}
