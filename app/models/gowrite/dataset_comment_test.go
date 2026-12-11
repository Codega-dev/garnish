package gowrite

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/ops"
)

// editedBoardSource emits a Board page carrying one dataset, then hand-edits
// the emitted file the way an author would: a paragraph above the dataset var
// (beyond the generated two-line header) and a free-standing note between the
// last dataset var and the generated bindData.
func editedBoardSource(t *testing.T) []byte {
	t.Helper()
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Table", ID: "grid"})
	doc.Datasets = []models.Dataset{{
		Name:    "grid",
		Target:  "grid",
		Op:      ops.TableQuery{Field: "tickets"},
		Columns: []models.ColumnBinding{{Field: "title"}},
		Filter:  map[string]models.Ref{"title": models.RefConstant("a")},
	}}
	src, err := EmitFile(catalog.New(), doc, "pages", "Board")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	edited := strings.Replace(string(src),
		dataBindingsHeader2+"\n",
		dataBindingsHeader2+"\n//\n// Hand paragraph one.\n// Hand paragraph two.\n", 1)
	edited = strings.Replace(edited,
		"// bindData wires",
		"// Hand note — keep it on\n// regen: why.\n\n// bindData wires", 1)
	return []byte(edited)
}

// writeBoardFile writes src to <temp>/pages/board.glimmer.go and returns the
// path.
func writeBoardFile(t *testing.T, src []byte) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "pages")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	path := filepath.Join(dir, "board.glimmer.go")
	if err := os.WriteFile(path, src, 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	return path
}

// TestSave_KeepsAuthoredDatasetComment covers both kinds of authored comment
// a data-section re-emit must keep: the doc lines above a dataset var beyond
// the generated two-line header are written back above that var after a "//"
// line, and the free-standing note between the last dataset var and the
// generated bindData is written back in that place — exactly once.
func TestSave_KeepsAuthoredDatasetComment(t *testing.T) {
	edited := editedBoardSource(t)
	path := writeBoardFile(t, edited)
	parsed, err := goread.ParseSource("board.glimmer.go", edited, catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v", err)
	}
	parsed.Datasets[0].Filter["title"] = models.RefConstant("b")
	if err := Save(path, parsed, catalog.New()); err != nil {
		t.Fatalf("Save: %v", err)
	}
	out, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	got := string(out)
	if want := dataBindingsHeader1 + "\n" + dataBindingsHeader2 + "\n//\n// Hand paragraph one.\n// Hand paragraph two.\nvar BoardGridDataset"; !strings.Contains(got, want) {
		t.Errorf("saved file missing the hand paragraph directly above var BoardGridDataset:\n%s", got)
	}
	if n := strings.Count(got, "// Hand note — keep it on\n// regen: why.\n\n// bindData wires"); n != 1 {
		t.Errorf("hand note appears %d times, want exactly 1 directly above // bindData wires:\n%s", n, got)
	}
	if !strings.Contains(got, `"b"`) {
		t.Errorf("saved file missing the edited filter value \"b\":\n%s", got)
	}
}

// TestSave_UnchangedDataStaysByteIdentical covers the other half of the
// contract: when the document's data equals what the file declares, the save
// must not regenerate the data section at all — the file on disk keeps every
// byte, hand comments included.
func TestSave_UnchangedDataStaysByteIdentical(t *testing.T) {
	edited := editedBoardSource(t)
	path := writeBoardFile(t, edited)
	parsed, err := goread.ParseSource("board.glimmer.go", edited, catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v", err)
	}
	if err := Save(path, parsed, catalog.New()); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if string(got) != string(edited) {
		t.Errorf("unchanged-data save changed the file:\n--- got ---\n%s\n--- want ---\n%s", got, edited)
	}
}
