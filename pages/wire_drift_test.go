package pages

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestWire_FindByIDTargetsExist cross-checks every literal core.FindByID
// target in pages/ and widgets/ against the set of widget IDs constructed
// in pages/, widgets/ or cards/ (including the designer-owned .glimmer.go
// files; a page keeps a card and wires its controls by id). A lookup whose
// ID nothing constructs is dead wiring: the widget
// was renamed or removed in the designer after the companion's Wire() was
// written, and the comma-ok assertions make the page degrade silently —
// a status alert that never shows, a handler that never attaches.
// (People, Tickets, Templates, and TicketLinks have each shipped that bug.)
//
// Only string literals participate: IDs built by concatenation are
// invisible to the scan on both the create and lookup side, so dynamic
// schemes are neither checked nor false-positived.
func TestWire_FindByIDTargetsExist(t *testing.T) {
	// cards/ is scanned for constructions only: its own lookups reach into
	// hosts built elsewhere and are not this test's subject.
	cardsDir := filepath.Join("..", "cards")
	dirs := []string{".", filepath.Join("..", "widgets"), cardsDir}

	created := map[string]bool{}
	type lookup struct {
		pos token.Position
		id  string
	}
	var lookups []lookup

	fset := token.NewFileSet()
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatalf("read %s: %v", dir, err)
		}
		for _, e := range entries {
			name := e.Name()
			if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			path := filepath.Join(dir, name)
			file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
			if err != nil {
				t.Fatalf("parse %s: %v", path, err)
			}
			ast.Inspect(file, func(n ast.Node) bool {
				// ReviewAction{ID: "..."} composite literals construct group
				// button IDs through ReviewPanel.AddAction/SetActions — the
				// same create-side a NewXXX("...") call is.
				if comp, ok := n.(*ast.CompositeLit); ok {
					if sel, ok := comp.Type.(*ast.SelectorExpr); ok && sel.Sel.Name == "ReviewAction" {
						for _, elt := range comp.Elts {
							if kv, ok := elt.(*ast.KeyValueExpr); ok {
								if ident, ok := kv.Key.(*ast.Ident); ok && ident.Name == "ID" {
									if id, ok := stringLit(kv.Value); ok {
										created[id] = true
									}
								}
							}
						}
					}
					return true
				}
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				switch fun := call.Fun.(type) {
				case *ast.SelectorExpr:
					if fun.Sel.Name == "FindByID" && len(call.Args) >= 2 && dir != cardsDir {
						if id, ok := stringLit(call.Args[1]); ok {
							lookups = append(lookups, lookup{fset.Position(call.Pos()), id})
						}
						return true
					}
					if strings.HasPrefix(fun.Sel.Name, "New") && len(call.Args) >= 1 {
						if id, ok := stringLit(call.Args[0]); ok {
							created[id] = true
						}
					}
				case *ast.Ident:
					if strings.HasPrefix(fun.Name, "New") && len(call.Args) >= 1 {
						if id, ok := stringLit(call.Args[0]); ok {
							created[id] = true
						}
					}
				}
				return true
			})
		}
	}

	if len(created) == 0 || len(lookups) == 0 {
		t.Fatal("scan found no constructed IDs or no FindByID lookups — scanner broken?")
	}
	for _, l := range lookups {
		if !created[l.id] {
			t.Errorf("%s: FindByID(%q) — no widget constructs this ID in pages/, widgets/ or cards/;\n"+
				"\trename the lookup to match the .glimmer.go, or restore the widget in the designer",
				l.pos, l.id)
		}
	}
}

// stringLit returns the value of a string literal expression.
func stringLit(e ast.Expr) (string, bool) {
	lit, ok := e.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	s, err := strconv.Unquote(lit.Value)
	if err != nil {
		return "", false
	}
	return s, true
}

// TestPanel_CallerDiscipline bans direct writes to the panel's text lines
// outside the panel itself: callers fill finding/oracle/votes through
// ReviewPanel.SetTicket/SetFinding, never through FindByID("review-finding"
// | "review-oracle" | "review-votes"). review.go keeps nil-panel fallbacks
// (older trees without review-card); every other page must go through the
// accessor. A failure here names the file to migrate.
func TestPanel_CallerDiscipline(t *testing.T) {
	banned := map[string]bool{
		"review-finding": true, "review-oracle": true, "review-votes": true,
	}
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read .: %v", err)
	}
	fset := token.NewFileSet()
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		if name == "review.go" {
			continue // nil-panel fallbacks live here
		}
		path := filepath.Join(".", name)
		file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatalf("parse %s: %v", path, err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "FindByID" || len(call.Args) < 2 {
				return true
			}
			if id, ok := stringLit(call.Args[1]); ok && banned[id] {
				t.Errorf("%s: raw FindByID(%q) — fill the panel through SetTicket/SetFinding instead", fset.Position(call.Pos()), id)
			}
			return true
		})
	}
}
