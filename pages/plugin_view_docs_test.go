package pages

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/views"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// viewFixture writes one folder panel Go source into a fresh plugin
// directory and points the folder loader at it for the test.
func viewFixture(t *testing.T, plugin, kind, src string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), plugin)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir panel dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, kind+".glimmer.go"), []byte(src), 0o644); err != nil {
		t.Fatalf("write panel: %v", err)
	}
	prev := viewDirs
	viewDirs = func() map[string]string { return map[string]string{plugin: dir} }
	t.Cleanup(func() { viewDirs = prev })
}

// viewTypeName derives the Build receiver type from a kind slug the way
// the file stem does: first letter uppercase ("plugA" -> "PlugA").
func viewTypeName(kind string) string {
	if kind == "" {
		return "Root"
	}
	return strings.ToUpper(kind[:1]) + kind[1:]
}

// statusGo is a minimal valid served source: a root container with one
// label bound push-only, so no fetch and no view.
func statusGo(kind, labelID string) string {
	typeName := viewTypeName(kind)
	recv := strings.ToLower(typeName[:1])
	return `package views

//go:build ignore

import "github.com/ricochet2200/glimmer/inputs"

func (` + recv + ` *` + typeName + `) Build() {
	root := inputs.NewContainer("root")
	msg := inputs.NewLabel("` + labelID + `", "")
	root.AddChild(msg)
	` + recv + `.AddChild(root)
}

const StatusBindings = ` + "`" + `{
  "Records": [
    {"Target": "root", "Fields": [{"Target": "` + labelID + `", "Column": "statusMessage"}]}
  ]
}` + "`" + `
`
}

// statusGoBadTarget is statusGo with a record scope aimed at a widget
// that does not exist: validation rejects it, so the card stays hidden.
func statusGoBadTarget() string {
	typeName := viewTypeName("search")
	recv := strings.ToLower(typeName[:1])
	return `package views

//go:build ignore

import "github.com/ricochet2200/glimmer/inputs"

func (` + recv + ` *` + typeName + `) Build() {
	root := inputs.NewContainer("root")
	s.AddChild(root)
}

const StatusBindings = ` + "`" + `{
  "Records": [
    {"Target": "missing", "Fields": [{"Target": "x", "Column": "y"}]}
  ]
}` + "`" + `
`
}

// The folder loader mounts the plugin-named kind on cards, and nothing
// else: a "status" file is just another unmounted kind now.
func TestFolderCardDocs_PluginNameOnly(t *testing.T) {
	viewFixture(t, "search", "search", statusGo("search", "msg"))

	cards := cardDocsFromFiles()
	if len(cards) != 1 || cards["search"] == nil {
		t.Fatalf("card docs = %v, want only search/search", cards)
	}
}

func TestFolderCardDocs_SkipsOtherKinds(t *testing.T) {
	viewFixture(t, "search", "status", statusGo("status", "msg"))

	if cards := cardDocsFromFiles(); len(cards) != 0 {
		t.Errorf("non-self kind mounted: %v", cards)
	}
}

// A folder file that fails validation never mounts: the card stays
// hidden instead of rendering something silently wrong.
func TestFolderCardDocs_SkipsInvalidDocs(t *testing.T) {
	viewFixture(t, "search", "search", statusGoBadTarget())
	if cards := cardDocsFromFiles(); len(cards) != 0 {
		t.Errorf("invalid source mounted: %v", cards)
	}
}

// Mounting pushes the selected row into the view: the served status labels
// show registration values with no manual SetRow and no fetch.
func TestDetailView_PushesRow(t *testing.T) {
	prev := PluginViewDocs
	PluginViewDocs = func() map[string]*views.Doc {
		return map[string]*views.Doc{"mci": {
			Root: models.NodeJSON{Type: "Container", ID: "status", Children: []models.NodeJSON{
				{Type: "Label", ID: "msg"},
			}},
			Records: []views.DocRecord{{
				Target: "status",
				Fields: []views.DocField{{Target: "msg", Column: "statusMessage"}},
			}},
		}}
	}
	t.Cleanup(func() { PluginViewDocs = prev })

	p := NewPlugins()
	deliverRow(p, map[string]any{
		"name": "mci", "version": "1.0", "connected": true,
		"statusMessage": "all green",
	})
	if !p.aboutView.Base().IsVisible() {
		t.Fatal("served doc left the About view hidden")
	}
	lbl, _ := core.FindByID(p.aboutView, "view-mci/msg").(*inputs.Label)
	if lbl == nil {
		t.Fatal("rendered doc lost its label")
	}
	if lbl.Text != "all green" {
		t.Errorf("label = %q, want the pushed row", lbl.Text)
	}
}
