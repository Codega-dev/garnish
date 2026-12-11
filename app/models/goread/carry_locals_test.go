package goread

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models/gowrite"
)

// carriedLocalSource is the plan's my-label recipe: a carried
// receiver-rooted assignment and a carried call that both name a Build local
// whose variable (lbl) differs from the name the emitter will declare it
// under (my_label, from the id "my-label").
const carriedLocalSource = `package probe

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

func (probe *Probe) Build() {
	probe.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	tv := inputs.NewTabView("tv")
	t1 := inputs.NewContainer("t1")
	tv.AddTab("Inbox", t1)
	probe.AddChild(tv)
	lbl := inputs.NewLabel("my-label", "y")
	probe.AddChild(lbl)
	probe.lbl = lbl
	btn := inputs.NewButton("my-btn", "x")
	btn.SetTooltip(lbl.Text)
	probe.AddChild(btn)
}
`

// reemit parses src and re-emits its Build, the designer-save round trip.
func reemit(t *testing.T, src string) string {
	t.Helper()
	doc, err := ParseSource("probe.glimmer.go", []byte(src), catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v", err)
	}
	out, err := gowrite.EmitFile(catalog.New(), doc, "probe", "Probe")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	return string(out)
}

// unresolvedIdents parses src with full object resolution and reports every
// reference-position identifier with no object — a name the emitted Build
// uses but never declares. Selector field names and composite-literal keys
// are fields, not references, and are skipped.
func unresolvedIdents(t *testing.T, src string) []string {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "probe.glimmer.go", src, 0)
	if err != nil {
		t.Fatalf("re-parse of the re-emit: %v\n--- src ---\n%s", err, src)
	}
	skip := map[*ast.Ident]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		switch v := n.(type) {
		case *ast.SelectorExpr:
			skip[v.Sel] = true
		case *ast.KeyValueExpr:
			if k, ok := v.Key.(*ast.Ident); ok {
				skip[k] = true
			}
		}
		return true
	})
	var out []string
	ast.Inspect(f, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && !skip[id] && id.Obj == nil && id.Name != "_" {
			// Package qualifiers resolve to no object in a bare parse (no
			// type information); only Build locals are in scope to check.
			if id.Name == "probe" || id.Name == "inputs" || id.Name == "layout" || id.Name == "theme" {
				return true
			}
			out = append(out, id.Name)
		}
		return true
	})
	return out
}

// TestCarriedTextNamesTheEmittedLocal pins the rename: carried text that names
// a Build local is rewritten to the local the emitter declares, so the
// re-emit still compiles. The receiver-rooted assignment and the carried call
// both name lbl in the source and my_label in the re-emit.
func TestCarriedTextNamesTheEmittedLocal(t *testing.T) {
	got := reemit(t, carriedLocalSource)
	if !strings.Contains(got, "probe.lbl = my_label") {
		t.Errorf("carried assignment not renamed:\nwant it to contain: probe.lbl = my_label\n--- got ---\n%s", got)
	}
	if !strings.Contains(got, "my_btn.SetTooltip(my_label.Text)") {
		t.Errorf("carried call not renamed:\nwant it to contain: my_btn.SetTooltip(my_label.Text)\n--- got ---\n%s", got)
	}
	if bad := unresolvedIdents(t, got); len(bad) != 0 {
		for _, name := range bad {
			if name == "lbl" {
				t.Errorf("re-emit names lbl with no declaration:\n%s", got)
			}
		}
	}
}

// TestCarriedTextKeepsFieldNamesAndKeys pins what the rename must not touch:
// the field on the left of a carried assignment and a composite-literal key
// that happen to spell like a Build local keep their spelling — only value
// positions name locals.
func TestCarriedTextKeepsFieldNamesAndKeys(t *testing.T) {
	src := `package probe

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

func (probe *Probe) Build() {
	probe.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	lbl := inputs.NewLabel("my-label", "y")
	probe.AddChild(lbl)
	box := inputs.NewContainer("box")
	box.lbl = lbl
	box.SetFoo(struct{ lbl string }{lbl: "x"})
	probe.AddChild(box)
}
`
	got := reemit(t, src)
	if !strings.Contains(got, "box.lbl = my_label") {
		t.Errorf("carried assignment wrong:\nwant it to contain: box.lbl = my_label\n--- got ---\n%s", got)
	}
	if strings.Contains(got, "box.my_label") {
		t.Errorf("the assignment's field name was renamed:\n%s", got)
	}
	if !strings.Contains(got, `lbl: "x"`) {
		t.Errorf("the composite-literal key was renamed:\n%s", got)
	}
	if strings.Contains(got, "my_label:") {
		t.Errorf("a composite-literal key must never be renamed:\n%s", got)
	}
}

// TestIdCollisionSuffixIsFollowed pins that carried text follows the numeric
// suffix: "my-btn" and "my_btn" normalise to one local, the second claimant
// takes name_2, and carried text naming it uses the suffixed local.
func TestIdCollisionSuffixIsFollowed(t *testing.T) {
	src := `package probe

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

func (probe *Probe) Build() {
	probe.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	a := inputs.NewLabel("my-btn", "a")
	probe.AddChild(a)
	b := inputs.NewLabel("my_btn", "b")
	probe.AddChild(b)
	probe.note = b
}
`
	got := reemit(t, src)
	if !strings.Contains(got, "probe.note = my_btn_2") {
		t.Errorf("carried text must use the suffixed local:\nwant it to contain: probe.note = my_btn_2\n--- got ---\n%s", got)
	}
	if bad := unresolvedIdents(t, got); len(bad) != 0 {
		for _, name := range bad {
			if name == "b" || name == "a" {
				t.Errorf("re-emit names %s with no declaration:\n%s", name, got)
			}
		}
	}
}
