//go:build !js

package conformance

import (
	"go/ast"
	"go/types"
	"os"
	"path/filepath"
	"sort"
	"strconv"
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
// The cached result is keyed by everything the resolution depends on: the
// module root, the sorted set of module-rooted directories passed in, a
// fingerprint of the non-test .go files directly in those directories (path,
// size and modification time of each), and the sorted composition-call
// names. A matching key reuses the cached map without loading again; any
// other key resolves again and replaces it, so repeated scans in one process
// (another worktree, or the same tree after an edit) re-resolve. Only the
// most recent entry is kept, and a returned map is never mutated.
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
	mu        sync.Mutex
	primed    bool
	key       string
	nonWidget map[string]map[int]bool
}

// load resolves the receiver types of the composition calls under dirs,
// reusing the cached result when the key — module root, sorted module-rooted
// directories, source-file fingerprint and sorted call names — matches and
// resolving again otherwise. It reports whether at least one dir was inside
// a Go module. Directories outside a Go module can never be type-checked and
// are dropped before the cache is consulted: when every dir is dropped, load
// returns false without touching the cache and without recording anything,
// and the caller returns nil — an unresolvable set (a fixture temp dir) is
// neither recorded nor evicts the cache, and its files stay flagged. Load
// errors are ignored: the files of a package that failed to load stay
// flagged.
func (c *composeReceiverTypes) load(dirs []string, calls map[string]bool) (bool, map[string]map[int]bool) {
	var moduleDirs []string
	for _, dir := range dirs {
		dir = normalizeComposePath(dir)
		if composeModuleRoot(dir) != "" {
			moduleDirs = append(moduleDirs, dir)
		}
	}
	if len(moduleDirs) == 0 {
		return false, nil
	}
	key := composeReceiverCacheKey(moduleDirs, calls)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.primed && c.key == key {
		return true, c.nonWidget
	}
	resolved := resolveComposeReceiverTypes(moduleDirs, calls)
	c.key = key
	c.nonWidget = resolved
	c.primed = true
	return true, resolved
}

// composeReceiverCacheKey builds the key described on composeReceiverTypes:
// the module root, the sorted set of module-rooted dirs, a fingerprint of
// the non-test .go files directly in those dirs (path, size, modtime), and
// the sorted composition-call names.
func composeReceiverCacheKey(moduleDirs []string, calls map[string]bool) string {
	root := composeModuleRoot(moduleDirs[0])
	dirs := append([]string(nil), moduleDirs...)
	sort.Strings(dirs)
	uniq := dirs[:0]
	for _, dir := range dirs {
		if len(uniq) == 0 || uniq[len(uniq)-1] != dir {
			uniq = append(uniq, dir)
		}
	}
	dirs = uniq
	callNames := make([]string, 0, len(calls))
	for name := range calls {
		callNames = append(callNames, name)
	}
	sort.Strings(callNames)
	var b strings.Builder
	b.WriteString("root\x00")
	b.WriteString(root)
	for _, dir := range dirs {
		b.WriteString("\x00dir\x00")
		b.WriteString(dir)
	}
	for _, name := range callNames {
		b.WriteString("\x00call\x00")
		b.WriteString(name)
	}
	for _, dir := range dirs {
		b.WriteString("\x00files\x00")
		b.WriteString(dir)
		entries, err := os.ReadDir(dir)
		if err != nil {
			b.WriteString("\x00error\x00")
			b.WriteString(err.Error())
			continue
		}
		type fileDigest struct {
			path string
			size int64
			mod  int64
		}
		var files []fileDigest
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			name := e.Name()
			if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			info, err := e.Info()
			if err != nil {
				continue
			}
			files = append(files, fileDigest{
				path: filepath.Join(dir, name),
				size: info.Size(),
				mod:  info.ModTime().UnixNano(),
			})
		}
		sort.Slice(files, func(i, j int) bool { return files[i].path < files[j].path })
		for _, f := range files {
			b.WriteString("\x00file\x00")
			b.WriteString(f.path)
			b.WriteString("\x00")
			b.WriteString(strconv.FormatInt(f.size, 10))
			b.WriteString("\x00")
			b.WriteString(strconv.FormatInt(f.mod, 10))
		}
	}
	return b.String()
}

// handComposeNonWidget returns the composition call sites under dirs whose
// receiver type-checked as something other than a glimmer core.Widget (a
// model edit, not widget composition), re-resolving whenever the module
// root, directory set, source fingerprint or call-name set changes. A nil
// result means nothing was recorded: every call stays flagged. When no dir
// is inside a Go module, load drops the whole set and this returns nil
// without touching the cache. The returned map is shared with the cache and
// must not be mutated.
func handComposeNonWidget(dirs []string, calls map[string]bool) map[string]map[int]bool {
	ok, nonWidget := handComposeTypes.load(dirs, calls)
	if !ok {
		return nil
	}
	return nonWidget
}

// handComposeTypes is the process-wide receiver-type cache CheckHandCompose
// consults before walking. It holds the most recent resolution, keyed by
// module root, directory set, source fingerprint and call names; the mutex
// in composeReceiverTypes guards it for concurrent callers.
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
func resolveComposeReceiverTypes(dirs []string, calls map[string]bool) map[string]map[int]bool {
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
		Dir:        root,
		Tests:      false,
		BuildFlags: []string{"-tags=shots"},
	}, patterns...)
	if err != nil {
		return nil
	}
	widget := composeWidgetType(pkgs)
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
				if !ok || !calls[sel.Sel.Name] {
					return true
				}
				name := sel.Sel.Name
				// Resolve the selected method to its signature: an attaching
				// method's parameters include core.Widget (or a slice of it);
				// a same-named method on another receiver (time.Time.Add,
				// FileExplorer.SetRoot(string), Button.SetActions(reg)) is not
				// composition and must not be reported. When the selection
				// cannot be resolved, keep the call flagged (safe direction).
				var fn *types.Func
				if selection, ok := pkg.TypesInfo.Selections[sel]; ok {
					fn, _ = selection.Obj().(*types.Func)
				} else if obj, ok := pkg.TypesInfo.Uses[sel.Sel]; ok {
					fn, _ = obj.(*types.Func)
				}
				if fn == nil {
					return true
				}
				if composeMethodSignature(fn, name, widget) {
					return true
				}
				pos := pkg.Fset.Position(sel.Sel.Pos())
				key := normalizeComposePath(pos.Filename)
				if out[key] == nil {
					out[key] = map[int]bool{}
				}
				out[key][pos.Line] = true
				return true
			})
		}
	}
	return out
}

// composeMethodSignature reports whether fn's parameters include glimmer's
// core.Widget (or a slice/variadic of it), which is what makes a same-named
// method a child-attaching call. ClearChildren/DetachChildren take no widget
// and are accepted by name.
func composeMethodSignature(fn *types.Func, name string, widget types.Type) bool {
	if handComposeNoParamCalls[name] {
		return true
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok {
		return false
	}
	for i := 0; i < sig.Params().Len(); i++ {
		t := sig.Params().At(i).Type()
		if types.Identical(t, widget) {
			return true
		}
		if sl, ok := t.(*types.Slice); ok && types.Identical(sl.Elem(), widget) {
			return true
		}
	}
	return false
}

// composeWidgetType finds glimmer's core.Widget type among the loaded
// packages' type graphs, searching recursively through pkg.Types.Imports().
func composeWidgetType(pkgs []*packages.Package) types.Type {
	var find func(pkg *types.Package, seen map[string]bool) types.Type
	find = func(pkg *types.Package, seen map[string]bool) types.Type {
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
			return obj.Type()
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

// normalizeComposePath returns the one form both sides of the nonWidget
// lookup use: a cleaned, absolute, symlink-resolved path. The resolver keys
// by packages' pos.Filename (absolute, from the module root) while
// CheckHandCompose looks up parsedFile.Abs, the WalkDir path built from
// cfg.Roots — a relative or ".."-carrying garnishRoot makes those differ, so
// a recorded non-widget call (Notice.SetBody(string)) stayed flagged. EvalSymlinks
// also folds a root reached through a symlink. A path that cannot be made
// absolute or resolved falls back to its cleaned form.
func normalizeComposePath(p string) string {
	if !filepath.IsAbs(p) {
		if abs, err := filepath.Abs(p); err == nil {
			p = abs
		}
	}
	if resolved, err := filepath.EvalSymlinks(p); err == nil {
		p = resolved
	}
	return filepath.Clean(p)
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
