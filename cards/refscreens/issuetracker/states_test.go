package issuetracker

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/projectwidgets"
	"example.com/garnish/cards"
	"example.com/garnish/conformance"
	"example.com/garnish/conformance/pagecheck"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// The stock harness checks the first tab of every TabView with every Accordion
// as authored. These tests re-run the same page rules in every reachable state:
// each tab of each TabView selected in turn, every Accordion expanded, on the
// designer's parsed document and on the compiled page with its real rows.

// allPageChecks is the page-rule list pagecheck.CheckDocument runs, over an
// already laid-out tree.
func allPageChecks(root core.Widget, name string) []conformance.Finding {
	var out []conformance.Finding
	for _, e := range pagecheck.Escapes(root) {
		out = append(out, conformance.Finding{File: name, Rule: conformance.RuleClipping, Severity: conformance.Advisory, Message: "page clipping: " + e.Describe()})
	}
	for _, check := range []func(core.Widget, string) []conformance.Finding{
		pagecheck.CheckChipContrast, pagecheck.CheckRedundantNesting, pagecheck.CheckRaggedWidth,
		pagecheck.CheckWidgetOverlap, pagecheck.CheckOffGridSpacing, pagecheck.CheckTextTruncation,
		pagecheck.CheckTextContrast, pagecheck.CheckUnboundView, pagecheck.CheckEmptyContainer,
		pagecheck.CheckTouchingButtons, pagecheck.CheckSinglePrimary, pagecheck.CheckActionRun,
		pagecheck.CheckIconFirstAction, pagecheck.CheckIconNeedsLabel, pagecheck.CheckIconButtonTooltip,
		pagecheck.CheckButtonAreaBudget,
	} {
		out = append(out, check(root, name)...)
	}
	return out
}

// walkEvery visits every widget including the pages of unselected tabs.
func walkEvery(w core.Widget, fn func(core.Widget)) {
	fn(w)
	kids := w.Children()
	if all, ok := w.(interface{ AllChildren() []core.Widget }); ok {
		kids = all.AllChildren()
	}
	for _, c := range kids {
		walkEvery(c, fn)
	}
}

func layoutAt(root core.Widget, w, h int) {
	root.Measure(render.Constraints{MaxW: w, MaxH: h})
	root.Layout(render.Rect{X: 0, Y: 0, W: w, H: h})
}

// everyState expands every Accordion, then calls check once with the page as
// authored and once per (TabView, tab) with that tab selected and the page laid
// out again.
func everyState(t *testing.T, root core.Widget, w, h int, check func(state string)) {
	t.Helper()
	for pass := 0; pass < 3; pass++ {
		walkEvery(root, func(c core.Widget) {
			if a, ok := c.(*inputs.Accordion); ok {
				a.SetExpanded(true)
			}
		})
		layoutAt(root, w, h)
	}
	var views []*inputs.TabView
	walkEvery(root, func(c core.Widget) {
		if tv, ok := c.(*inputs.TabView); ok {
			views = append(views, tv)
		}
	})
	check("first tabs, accordions expanded")
	for _, tv := range views {
		first := tv.Active()
		for i := 0; i < tv.RailLen(); i++ {
			if tv.IsSpacer(i) || tv.IsAction(i) {
				continue
			}
			tv.Select(i)
			layoutAt(root, w, h)
			check("tab view " + tv.ID() + " tab " + strconv.Itoa(i))
		}
		tv.Select(first)
		layoutAt(root, w, h)
	}
}

// checkParsedEveryState runs the page rules on the designer's reading of file.
func checkParsedEveryState(t *testing.T, file string) {
	t.Helper()
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc, err := goread.ParseLenient(file, reg)
	if err != nil {
		t.Fatalf("the designer's reader refuses %s: %v", file, err)
	}
	root := cards.Materialize(reg, doc)
	if root == nil {
		t.Fatalf("%s did not materialize", file)
	}
	core.PreviewTree(root)
	everyState(t, root, pageW, pageH, func(state string) {
		for _, f := range allPageChecks(root, file) {
			t.Errorf("[%s] %s: %s", f.Rule, state, f.Message)
		}
	})
}

// realRowRules are the rules that depend on the rows a source serves: they are
// asserted on the compiled page, where the designer's reading only has
// placeholder rows. The remaining rules judge widgets the page declares, which
// the parsed-document test already covers; on the compiled page they also see
// widgets the framework builds inside collections (tree add-column button,
// discussion row menus, kanban chips), which are not this page's to fix.
var realRowRules = map[string]bool{
	"clipping": true, "text-truncation": true, "widget-overlap": true,
	"text-contrast": true, "ragged-width": true,
}

// checkCompiledEveryState runs the real-row rules on the compiled page: real
// rows from the in-memory sources, both themes.
func checkCompiledEveryState(t *testing.T, name string, build func() core.Widget) {
	t.Helper()
	prev := theme.Active()
	t.Cleanup(func() { theme.SetTheme(prev) })
	for _, mode := range []struct {
		name string
		th   *theme.Theme
	}{{"light", themes.Light()}, {"dark", themes.Dark()}} {
		t.Run(mode.name, func(t *testing.T) {
			theme.SetTheme(mode.th)
			root := build()
			t.Cleanup(func() { core.FireUnmount(root) })
			everyState(t, root, pageW, pageH, func(state string) {
				for _, f := range allPageChecks(root, name) {
					if realRowRules[string(f.Rule)] {
						t.Errorf("[%s] %s: %s", f.Rule, state, f.Message)
					}
				}
			})
		})
	}
}

// deadControls lists the buttons, links and clickable chips a glimmer file
// declares that do nothing: no Subscribe wire, no Menu, not a checkable toggle,
// and not a member of a ButtonGroup that is itself wired.
func deadControls(t *testing.T, file string) []string {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, file, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	type ctl struct{ id, kind string }
	controls := map[string]ctl{}
	live := map[string]bool{}
	groups := map[string]bool{}
	member := map[string]string{} // member var -> group var
	ast.Inspect(f, func(n ast.Node) bool {
		switch s := n.(type) {
		case *ast.AssignStmt:
			if len(s.Lhs) == 1 && len(s.Rhs) == 1 {
				if id, ok := s.Lhs[0].(*ast.Ident); ok {
					if call, ok := s.Rhs[0].(*ast.CallExpr); ok {
						if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
							switch sel.Sel.Name {
							case "NewButton", "NewLink", "NewChip", "NewFAB":
								wid := ""
								if len(call.Args) > 0 {
									if lit, ok := call.Args[0].(*ast.BasicLit); ok {
										wid, _ = strconv.Unquote(lit.Value)
									}
								}
								controls[id.Name] = ctl{wid, strings.TrimPrefix(sel.Sel.Name, "New")}
							case "NewButtonGroup":
								groups[id.Name] = true
							}
						}
					}
				}
			}
			// x.Checkable = true / x.Clickable = true / x.Menu = ...
			if len(s.Lhs) == 1 && len(s.Rhs) == 1 {
				if sel, ok := s.Lhs[0].(*ast.SelectorExpr); ok {
					if x, ok := sel.X.(*ast.Ident); ok {
						switch sel.Sel.Name {
						case "Checkable", "Menu":
							live[x.Name] = true
						case "Clickable":
							live[x.Name] = true
							if c, ok := controls[x.Name]; ok {
								c.kind = "ClickableChip"
								controls[x.Name] = c
							}
						}
					}
				}
			}
		case *ast.CallExpr:
			if sel, ok := s.Fun.(*ast.SelectorExpr); ok {
				if x, ok := sel.X.(*ast.Ident); ok {
					switch {
					case strings.HasPrefix(sel.Sel.Name, "Subscribe"), sel.Sel.Name == "SetChecked", sel.Sel.Name == "SetMenu":
						live[x.Name] = true
					case sel.Sel.Name == "AddChild" && len(s.Args) == 1:
						if a, ok := s.Args[0].(*ast.Ident); ok {
							member[a.Name] = x.Name
						}
					}
				}
			}
		}
		return true
	})
	var dead []string
	for v, c := range controls {
		if live[v] {
			continue
		}
		if g, ok := member[v]; ok && groups[g] && live[g] {
			continue
		}
		if c.kind == "Chip" { // a plain chip is a label, not a control
			continue
		}
		dead = append(dead, c.kind+" "+c.id)
	}
	return dead
}

func TestPageCheckEveryState(t *testing.T) {
	for _, f := range []string{glimmerFile, "issue_board.glimmer.go"} {
		checkParsedEveryState(t, f)
	}
}

func TestCompiledPageCheckEveryState(t *testing.T) {
	checkCompiledEveryState(t, glimmerFile, newScreen)
	checkCompiledEveryState(t, "issue_board.glimmer.go", func() core.Widget { return NewIssueBoard() })
}

func TestNoDeadControls(t *testing.T) {
	for _, f := range []string{glimmerFile, "issue_board.glimmer.go"} {
		for _, d := range deadControls(t, f) {
			t.Errorf("%s: dead control: %s", f, d)
		}
	}
}

// TestNoHandWiredSignals: a signal subscription that joins one declared widget
// to a handler is a wire, and wires live in the glimmer file's // Wires section,
// where the designer reads them. No hand-written Go file may subscribe.
func TestNoHandWiredSignals(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") || strings.HasSuffix(name, ".glimmer.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			if sel, ok := call.Fun.(*ast.SelectorExpr); ok && strings.HasPrefix(sel.Sel.Name, "Subscribe") && sel.Sel.Name != "Subscribe" {
				t.Errorf("%s: hand-wired %s — move it to the glimmer file's Wires", name, sel.Sel.Name)
			}
			return true
		})
	}
}
