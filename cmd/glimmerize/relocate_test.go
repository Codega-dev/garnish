package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestLiftRelocatesSelfComposingWidget covers the constructor-aware relocation:
// a widget whose New() calls a plain-.go Build() that both composes the tree and
// runs behaviour. glimmerize must lift the tree into a .glimmer.go Build(), move
// the behaviour into a wire() method, and rewrite the constructor to call
// Build() then wire() — and the FindByID rebind must assert the RESOLVED type
// (NewTable builds a *Tree), not the constructor name. The lifted Build keeps
// the source's shape constructor (NewTable), as a designer save does.
func TestLiftRelocatesSelfComposingWidget(t *testing.T) {
	dir := t.TempDir()
	const src = `package demo

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

type Panel struct {
	*core.BaseWidget
}

func NewPanel() *Panel {
	p := &Panel{BaseWidget: core.NewBaseWidget("panel")}
	p.Build()
	return p
}

func (p *Panel) Build() {
	table := inputs.NewTable("panel-table")
	table.SetColumns([]inputs.TreeColumn{{Title: "A"}})
	p.AddChild(table)
	table.AppendRow(&inputs.TreeNode{Label: "x"})
}
`
	if err := os.WriteFile(filepath.Join(dir, "panel.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	g, err := newLifter(dir, "Panel")
	if err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	if err := g.run(out, false); err != nil {
		t.Fatalf("run: %v", err)
	}

	glim := readFile(t, filepath.Join(out, "panel.glimmer.go"))
	if !strings.Contains(glim, "func (panel *Panel) Build()") {
		t.Errorf("glimmer file missing Build():\n%s", glim)
	}
	if !strings.Contains(glim, `inputs.NewTable("panel-table")`) {
		t.Errorf("tree not lifted into Build():\n%s", glim)
	}

	goFile := readFile(t, filepath.Join(out, "panel.go"))
	// Constructor: Build() then the wire method, in order.
	bi := strings.Index(goFile, "p.Build()")
	wi := strings.Index(goFile, "p.wire()")
	if bi < 0 || wi < 0 || bi > wi {
		t.Errorf("constructor does not call Build() then wire():\n%s", goFile)
	}
	// Behaviour relocated to wire(), binding the RESOLVED type.
	if !strings.Contains(goFile, "func (p *Panel) wire()") {
		t.Errorf("wire() method missing:\n%s", goFile)
	}
	if !strings.Contains(goFile, `core.FindByID(p, "panel-table").(*inputs.Tree)`) {
		t.Errorf("FindByID rebind must assert resolved type *inputs.Tree, got:\n%s", goFile)
	}
	if strings.Contains(goFile, "*inputs.Table)") {
		t.Errorf("rebind used the constructor name (*inputs.Table) instead of the resolved type:\n%s", goFile)
	}
	// The behaviour (AppendRow) moved out of Build and into wire.
	if !strings.Contains(goFile, "table.AppendRow(") {
		t.Errorf("AppendRow behaviour lost:\n%s", goFile)
	}
	if strings.Count(goFile, "func (p *Panel) Build()") != 0 {
		t.Errorf("original Build() left in the .go — duplicate method:\n%s", goFile)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(b)
}
