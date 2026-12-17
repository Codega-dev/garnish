//go:build !js

package conformance

import (
	"go/ast"
	"go/types"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"golang.org/x/tools/go/packages"
)

// composeReceiverTypes caches, per source file, the lines whose
// composition call (AddChild / InsertChild / RemoveChild) has a receiver
// whose type resolved and is known not to implement glimmer's core.Widget:
// a call on a models.Document is a model edit, not widget composition, and
// CheckHandCompose does not report it. Keyed by the file's absolute path,
// then by line.
//
// The resolver runs the `go` command through golang.org/x/tools/go/packages,
// which a browser has no `go` command for — so this file is compiled out of
// the browser build behind `!js` (like app/models/variantio/check_native.go),
// and conformance/handcompose_types_js.go stubs the lookup as always empty
// there: every call stays flagged, the rule's safe direction.
//
// **invariant:** a call is recorded non-widget only when its receiver's
// type resolved without error and does not implement core.Widget; any
// doubt leaves it flagged.
type composeReceiverTypes struct {
	once      sync.Once
	nonWidget map[string]map[int]bool
}

// load resolves the receiver types of the composition calls under dirs,
// once per process: the first non-empty set of directories is resolved and
// later calls reuse its result. It reports whether at least one dir was
// inside a Go module. Directories outside a Go module can never be
// type-checked and are dropped before the once: when every dir is dropped,
// load returns false without consuming the once, without touching the
// cache and without recording anything, and the caller returns nil — an
// unresolvable set (a fixture temp dir) neither consumes the once nor is
// recorded, and its files stay flagged. Load errors are ignored: the files
// of a package that failed to load stay flagged.
func (c *composeReceiverTypes) load(dirs []string) bool {
	var moduleDirs []string
	for _, dir := range dirs {
		if composeModuleRoot(dir) != "" {
			moduleDirs = append(moduleDirs, dir)
		}
	}
	if len(moduleDirs) == 0 {
		return false
	}
	c.once.Do(func() {
		if resolved := resolveComposeReceiverTypes(moduleDirs); resolved != nil {
			c.nonWidget = resolved
		}
	})
	return true
}

// handComposeNonWidget returns the composition call sites under dirs whose
// receiver type-checked as something other than a glimmer core.Widget (a
// model edit, not widget composition), resolving them once per process.
// A nil result means nothing was recorded: every call stays flagged. When
// no dir is inside a Go module, load drops the whole set and this returns
// nil without touching the cache — the cache may then be written
// concurrently by a real-tree load, and reading it on that path would be a
// data race. When at least one dir is in a module, the nonWidget field is
// read only after once.Do has returned.
func handComposeNonWidget(dirs []string) map[string]map[int]bool {
	if !handComposeTypes.load(dirs) {
		return nil
	}
	return handComposeTypes.nonWidget
}

// handComposeTypes is the process-wide receiver-type cache CheckHandCompose
// consults before walking.
var handComposeTypes composeReceiverTypes

// resolveComposeReceiverTypes type-checks the packages under dirs — one
// packages.Load rooted at the module root of dirs[0], each dir as a
// "./rel" pattern — and returns the composition call sites (AddChild /
// InsertChild / RemoveChild on a selector) whose receiver's type resolved
// and is known not to implement glimmer's core.Widget, neither the type
// nor a pointer to it. An interface-typed receiver stays flagged: its
// dynamic value is unknown and may be a widget (a narrow slot interface
// such as interface{ AddChild(core.Widget) } is satisfied by widgets), so
// only a resolved concrete type is known not to be one. Load errors are
// ignored: the files of a package that failed to load stay flagged.
func resolveComposeReceiverTypes(dirs []string) map[string]map[int]bool {
	root := composeModuleRoot(dirs[0])
	if root == "" {
		return nil
	}
	var patterns []string
	for _, dir := range dirs {
		rel, err := filepath.Rel(root, dir)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			continue // not under dirs[0]'s module: cannot be patterned
		}
		if rel == "." {
			patterns = append(patterns, "./...")
			continue
		}
		patterns = append(patterns, "./"+filepath.ToSlash(rel))
	}
	if len(patterns) == 0 {
		return nil
	}
	pkgs, err := packages.Load(&packages.Config{
		Mode: packages.NeedName | packages.NeedFiles | packages.NeedSyntax |
			packages.NeedTypes | packages.NeedTypesInfo | packages.NeedImports,
		Dir:   root,
		Tests: false,
	}, patterns...)
	if err != nil {
		return nil
	}
	widget := composeWidgetInterface(pkgs)
	if widget == nil {
		return nil
	}
	out := map[string]map[int]bool{}
	for _, pkg := range pkgs {
		if pkg.TypesInfo == nil {
			continue
		}
		for _, file := range pkg.Syntax {
			ast.Inspect(file, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok || !handComposeCalls[sel.Sel.Name] {
					return true
				}
				tv, ok := pkg.TypesInfo.Types[sel.X]
				if !ok || tv.Type == nil || tv.Type == types.Typ[types.Invalid] {
					return true
				}
				if _, isIface := tv.Type.Underlying().(*types.Interface); isIface {
					return true
				}
				if types.Implements(tv.Type, widget) || types.Implements(types.NewPointer(tv.Type), widget) {
					return true
				}
				pos := pkg.Fset.Position(sel.Sel.Pos())
				if out[pos.Filename] == nil {
					out[pos.Filename] = map[int]bool{}
				}
				out[pos.Filename][pos.Line] = true
				return true
			})
		}
	}
	return out
}

// composeWidgetInterface finds glimmer's core.Widget among the loaded
// packages' type graphs, searching recursively through pkg.Types.Imports().
func composeWidgetInterface(pkgs []*packages.Package) *types.Interface {
	var find func(pkg *types.Package, seen map[string]bool) *types.Interface
	find = func(pkg *types.Package, seen map[string]bool) *types.Interface {
		if pkg == nil {
			return nil
		}
		path := pkg.Path()
		if seen[path] {
			return nil
		}
		seen[path] = true
		if path == "github.com/ricochet2200/glimmer/core" {
			obj := pkg.Scope().Lookup("Widget")
			if obj == nil {
				return nil
			}
			iface, _ := obj.Type().Underlying().(*types.Interface)
			return iface
		}
		for _, imp := range pkg.Imports() {
			if found := find(imp, seen); found != nil {
				return found
			}
		}
		return nil
	}
	for _, pkg := range pkgs {
		if pkg.Types == nil {
			continue
		}
		if found := find(pkg.Types, map[string]bool{}); found != nil {
			return found
		}
	}
	return nil
}

// composeModuleRoot walks up from dir to the go.mod that roots its module,
// returning "" when there is none.
func composeModuleRoot(dir string) string {
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}
