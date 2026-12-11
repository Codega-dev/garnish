package goread

import (
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/gowrite"
)

const editableSrcHead = `package main

func (rt *Rt) Build() {
	tree := inputs.NewTree("tree")
`

func parseTree(t *testing.T, body string) *models.NodeJSON {
	t.Helper()
	src := editableSrcHead + body + "\trt.AddChild(tree)\n}\n"
	doc, err := ParseSource("rt.glimmer.go", []byte(src), catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v", err)
	}
	if len(doc.Root.Children) != 1 {
		t.Fatalf("children = %d", len(doc.Root.Children))
	}
	return &doc.Root.Children[0]
}

func editorOf(col interface{}) interface{} {
	m, _ := col.(map[string]interface{})
	return m["Editor"]
}

func TestEditableTableMigratesToEditors(t *testing.T) {
	n := parseTree(t, `	tree.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Name", Field: "name"}, inputs.TreeColumn{Title: "Count", Field: "count"}, inputs.TreeColumn{Title: "Owner", Field: "owner", CellType: "Dropdown"}, inputs.TreeColumn{Title: "Done", Field: "done", ValueKind: "bool"}})
	tree.Editable = true
`)
	if _, has := n.Props["Editable"]; has {
		t.Error("Editable survived the migration")
	}
	cols, _ := n.Props["Columns"].([]interface{})
	if len(cols) != 4 {
		t.Fatalf("columns = %d", len(cols))
	}
	kind := func(i int) string {
		e, _ := editorOf(cols[i]).(map[string]interface{})
		k, _ := e["Kind"].(string)
		return k
	}
	if kind(0) != "Text" || kind(1) != "Text" || kind(2) != "" || kind(3) != "Bool" {
		t.Errorf("kinds = %q %q %q %q", kind(0), kind(1), kind(2), kind(3))
	}
	// Saving writes Editors and no Editable.
	src := editableSrcHead + `	tree.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Name", Field: "name"}})
	tree.Editable = true
	rt.AddChild(tree)
}
`
	doc, err := ParseSource("rt.glimmer.go", []byte(src), catalog.New())
	if err != nil {
		t.Fatal(err)
	}
	out, err := gowrite.EmitFile(catalog.New(), doc, "main", "Rt")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "Editor: inputs.CellEditor{Kind: inputs.EditText}") {
		t.Errorf("saved file lacks the Editor:\n%s", out)
	}
	if strings.Contains(string(out), "Editable") {
		t.Errorf("saved file still has Editable:\n%s", out)
	}
}

func TestEditableListWithoutColumnsKeepsEditable(t *testing.T) {
	n := parseTree(t, "\ttree.Editable = true\n")
	if on, _ := n.Props["Editable"].(bool); !on {
		t.Errorf("Editable = %v, want kept", n.Props["Editable"])
	}
	if _, has := n.Props["Columns"]; has {
		t.Error("a column-less tree gained Columns")
	}
}

func TestNotEditableTableGetsNoEditors(t *testing.T) {
	n := parseTree(t, `	tree.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Name", Field: "name"}})
`)
	cols, _ := n.Props["Columns"].([]interface{})
	if len(cols) != 1 || editorOf(cols[0]) != nil {
		t.Errorf("columns = %#v, want no Editor", cols)
	}
}
