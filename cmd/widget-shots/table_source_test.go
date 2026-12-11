package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// sourceShotsDir is the docs/shots directory relative to this package
// directory (the test's working directory). Every *.png here needs a
// shotTable() entry that renders into it.
const sourceShotsDir = "../../docs/shots"

// sourceDnDAssetsDir is the drag-and-drop wiki section's asset folder
// relative to this package directory. The garnish-dnd- scenes are routed
// there by shotTable(), so every garnish-dnd-*.png here needs an entry.
const sourceDnDAssetsDir = "../../docs/kb/designer/drag-and-drop/index.assets"

// sourceTableFile is the table source these tests parse. It carries a
// //go:build shots line, so these tests read it as text instead of
// linking it: parser.ParseFile ignores build constraints, which keeps
// this file compiling without tags.
const sourceTableFile = "shots_table.go"

// tableSourceShotNames parses sourceTableFile and counts the string value
// of every name: key in a composite literal inside shotTable. The second
// result lists the positions of name: values that are not string literals,
// which the committed-shot test cannot see.
func tableSourceShotNames(t *testing.T) (map[string]int, []string) {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, sourceTableFile, nil, 0)
	if err != nil {
		t.Fatalf("parse %s: %v", sourceTableFile, err)
	}
	names := map[string]int{}
	var computed []string
	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "shotTable" {
			continue
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			cl, ok := n.(*ast.CompositeLit)
			if !ok {
				return true
			}
			for _, elt := range cl.Elts {
				kv, ok := elt.(*ast.KeyValueExpr)
				if !ok {
					continue
				}
				id, ok := kv.Key.(*ast.Ident)
				if !ok || id.Name != "name" {
					continue
				}
				lit, ok := kv.Value.(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					computed = append(computed, fset.Position(kv.Pos()).String())
					continue
				}
				s, err := strconv.Unquote(lit.Value)
				if err != nil {
					t.Fatalf("unquote name literal at %s: %v", fset.Position(lit.Pos()), err)
				}
				names[s]++
			}
			return true
		})
	}
	if len(names) == 0 && len(computed) == 0 {
		t.Fatalf("no name: entries found in shotTable in %s", sourceTableFile)
	}
	return names, computed
}

// TestEveryCommittedShotIsNamedInTheTableSource requires every committed
// PNG to have a producer in shotTable()'s source: each *.png in docs/shots
// must match a name: literal, and each garnish-dnd-*.png in the DnD assets
// directory must match one too. A garnish-dnd- stem under docs/shots always
// fails, since those scenes are routed out of docs/shots.
func TestEveryCommittedShotIsNamedInTheTableSource(t *testing.T) {
	names, _ := tableSourceShotNames(t)
	for _, dir := range []string{sourceShotsDir, sourceDnDAssetsDir} {
		if _, err := os.Stat(dir); err != nil {
			t.Fatalf("stat %s: %v", dir, err)
		}
	}
	var missing []string
	shots, _ := filepath.Glob(filepath.Join(sourceShotsDir, "*.png"))
	for _, p := range shots {
		stem := strings.TrimSuffix(filepath.Base(p), ".png")
		if strings.HasPrefix(stem, "garnish-dnd-") {
			missing = append(missing, p)
			continue
		}
		if names[stem] == 0 {
			missing = append(missing, p)
		}
	}
	dnds, _ := filepath.Glob(filepath.Join(sourceDnDAssetsDir, "garnish-dnd-*.png"))
	for _, p := range dnds {
		stem := strings.TrimSuffix(filepath.Base(p), ".png")
		if names[stem] == 0 {
			missing = append(missing, p)
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		for _, m := range missing {
			t.Errorf("%s: no shotTable() entry names it — restore its entry in cmd/widget-shots/shots_table.go, or delete the PNG", m)
		}
	}
}

// TestTableSourceNamesAreLiteralAndUnique requires every name: value in
// shotTable to be a string literal, so the committed-shot test cannot be
// blinded by a computed name, and requires no literal to appear twice.
func TestTableSourceNamesAreLiteralAndUnique(t *testing.T) {
	names, computed := tableSourceShotNames(t)
	if len(computed) > 0 {
		sort.Strings(computed)
		for _, pos := range computed {
			t.Errorf("shotTable %s: name is not a string literal — the source test cannot see computed names", pos)
		}
	}
	var dupes []string
	for name, n := range names {
		if n > 1 {
			dupes = append(dupes, name)
		}
	}
	if len(dupes) > 0 {
		sort.Strings(dupes)
		for _, d := range dupes {
			t.Errorf("shotTable names %q %d times — shot names must be unique", d, names[d])
		}
	}
}
