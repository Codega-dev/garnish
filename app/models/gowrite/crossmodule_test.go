package gowrite

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
)

// boundDoc builds the smallest doc that carries a binding: a Tree plus a
// function-source dataset, mirroring the configure-data wizard's emit.
func boundDoc() *models.Document {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Tree", ID: "Tree1", Props: map[string]interface{}{
		"Columns": []interface{}{
			map[string]interface{}{"Field": "Name", "Title": "Name"},
		},
	}})
	doc.Datasets = []models.Dataset{{
		Name:       "Tree1",
		Target:     "Tree1",
		SourceFunc: &models.FuncSource{Recv: "D", Name: "FilesSource"},
	}}
	return doc
}

func writeMod(t *testing.T, dir, module string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module "+module+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestSave_RefusesDatasetsInGlimmerModule pins the cross-module fence: a doc
// carrying bindings must not be persisted into the glimmer module (the
// models import would be a cycle), while structure-only saves and other
// modules pass through untouched.
func TestSave_RefusesDatasetsInGlimmerModule(t *testing.T) {
	base := t.TempDir()
	glimmerFile := filepath.Join(base, "glimmer", "files", "dialog.glimmer.go")
	writeMod(t, filepath.Join(base, "glimmer"), "github.com/ricochet2200/glimmer")
	garnishFile := filepath.Join(base, "garnish", "pages", "p.glimmer.go")
	writeMod(t, filepath.Join(base, "garnish"), "example.com/garnish")
	for _, dir := range []string{filepath.Dir(glimmerFile), filepath.Dir(garnishFile)} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	if err := Save(glimmerFile, boundDoc(), catalog.New()); err == nil {
		t.Fatal("Save with bindings into the glimmer module should refuse")
	} else if !strings.Contains(err.Error(), "import cycle") {
		t.Fatalf("refusal should name the import cycle, got %q", err)
	}
	if _, err := os.Stat(glimmerFile); !os.IsNotExist(err) {
		t.Error("refused save must not leave a file behind")
	}

	if err := Save(garnishFile, boundDoc(), catalog.New()); err != nil {
		t.Fatalf("Save with bindings into the garnish module should pass, got %v", err)
	}

	plain := models.New()
	plain.AddChild("root", models.NodeJSON{Type: "Tree", ID: "Tree1"})
	structureFile := filepath.Join(base, "glimmer", "files", "plain.glimmer.go")
	if err := Save(structureFile, plain, catalog.New()); err != nil {
		t.Fatalf("structure-only save into the glimmer module should pass, got %v", err)
	}
}
