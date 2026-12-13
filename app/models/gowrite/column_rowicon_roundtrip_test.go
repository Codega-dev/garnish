package gowrite_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/models/gowrite"
)

// TestColumnRowIcon_RoundTrip: a Tree column carrying RowIcon: true and two
// toned ValueIcons reads into the document's Columns prop, saves back with
// RowIcon: true in its column literal, and reloads the same map; a column
// without RowIcon emits no RowIcon.
func TestColumnRowIcon_RoundTrip(t *testing.T) {
	const src = `package pages

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

type Editor struct {
	*core.BaseWidget
}

// Build lays out this widget's initial child tree.
func (editor *Editor) Build() {
	grid := inputs.NewTree("grid")
	grid.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "State", RowIcon: true, ValueIcons: []inputs.ValueIcon{inputs.ValueIcon{Value: "open", Icon: "circle", Tone: inputs.ToneInfo}, inputs.ValueIcon{Value: "done", Icon: "check", Tone: inputs.ToneSuccess}}}, inputs.TreeColumn{Title: "Name"}})
	editor.AddChild(grid)
}
`
	dir := t.TempDir()
	path := filepath.Join(dir, "editor.glimmer.go")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	reg := catalog.New()

	doc, err := goread.Parse(path, reg)
	if err != nil {
		t.Fatalf("goread.Parse: %v", err)
	}
	cols := parsedColumns(t, doc)
	c0, _ := cols[0].(map[string]interface{})
	if c0["RowIcon"] != true {
		t.Errorf("column 0 RowIcon = %v, want true", c0["RowIcon"])
	}
	icons, _ := c0["ValueIcons"].([]interface{})
	if len(icons) != 2 {
		t.Fatalf("column 0 ValueIcons = %v, want 2 entries", icons)
	}
	i0, _ := icons[0].(map[string]interface{})
	i1, _ := icons[1].(map[string]interface{})
	if i0["Tone"] != "info" || i1["Tone"] != "success" {
		t.Errorf("tones = %v / %v, want info / success", i0["Tone"], i1["Tone"])
	}
	if _, has := cols[1].(map[string]interface{})["RowIcon"]; has {
		t.Errorf("column 1 carries RowIcon: %v", cols[1])
	}

	out, err := gowrite.Build(path, doc, reg, "pages")
	if err != nil {
		t.Fatalf("gowrite.Build: %v", err)
	}
	if !strings.Contains(string(out), "RowIcon: true") {
		t.Errorf("saved file lacks RowIcon: true:\n%s", out)
	}
	if strings.Count(string(out), "RowIcon") != 1 {
		t.Errorf("RowIcon emitted for a column without it:\n%s", out)
	}

	doc2, err := goread.ParseSource(path, out, reg)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	cols2 := parsedColumns(t, doc2)
	if !reflect.DeepEqual(cols, cols2) {
		t.Errorf("reloaded Columns = %v, want %v", cols2, cols)
	}

	second, err := gowrite.Build(path, doc2, reg, "pages")
	if err != nil {
		t.Fatalf("rebuild: %v", err)
	}
	if string(out) != string(second) {
		t.Errorf("save, load, save is not byte-identical:\n--- first\n%s\n--- second\n%s", out, second)
	}
}

// parsedColumns returns the grid node's decoded Columns prop.
func parsedColumns(t *testing.T, doc *models.Document) []interface{} {
	t.Helper()
	for i := range doc.Root.Children {
		if doc.Root.Children[i].ID == "grid" {
			cols, _ := doc.Root.Children[i].Props["Columns"].([]interface{})
			if len(cols) != 2 {
				t.Fatalf("parsed Columns = %v, want 2 columns", cols)
			}
			return cols
		}
	}
	t.Fatal("grid node missing from the parsed document")
	return nil
}
