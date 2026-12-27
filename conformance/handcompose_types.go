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
// The cache is keyed by the sorted set of module directories under
// resolution, the sorted composition-call names, and a fingerprint of
// the non-test .go files directly in each of those directories (path,
// size and modification time). A call whose key differs from a cached
// entry — a different directory set, a different call set, or an edited
// source file — resolves again, so the line-keyed result always follows
// the source it describes. At most one entry is kept per directory set
// and call set.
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
	mu sync.Mutex
	// resolve is the resolver for this value; nil means
	// resolveComposeReceiverTypes. Tests replace it on values they own.
	resolve func(dirs []string, calls map[string]bool) map[string]map[int]bool
	// entries holds at most one entry per sorted module-directory set and
	// call set.
	entries map[string]*composeCacheEntry
}

// composeCacheEntry is one in-flight or completed resolution. The leader
// writes result before closing done; waiters read result only after done
// closes, so the hand-off is race-free.
type composeCacheEntry struct {
	fingerprint string
	done        chan struct{}
	result      map[string]map[int]bool
}

// load resolves the receiver types of the composition calls under dirs,
// reusing a cached resolution only when the sorted module-directory set,
// the sorted call names and the fingerprint of its non-test .go files are
// unchanged. It reports
// whether at least one dir was inside a Go module. Directories outside a
// Go module can never be type-checked and are dropped before keying: when
// every dir is dropped, load returns false without reading or writing the
// cache, and the caller returns nil — an unresolvable set (a fixture temp
// dir) is never recorded, and its files stay flagged. Load errors are
// ignored: the files of a package that failed to load stay flagged.
func (c *composeReceiverTypes) load(dirs []string, calls map[string]bool) (map[string]map[int]bool, bool) {
	seen := map[string]bool{}
	var moduleDirs []string
	for _, dir := range dirs {
		dir = normalizeComposePath(dir)
		if seen[dir] || composeModuleRoot(dir) == "" {
			continue
		}
		seen[dir] = true
		moduleDirs = append(moduleDirs, dir)
	}
	if len(moduleDirs) == 0 {
		return nil, false
	}
	sort.Strings(moduleDirs)
	fingerprint := composeFingerprint(moduleDirs)
	// The entry key carries the sorted call names so the same directory
	// set resolved for a different call set does not reuse a result
	// computed for other names.
	key := strings.Join(moduleDirs, "\x00") + "\x00" + strings.Join(sortedCallNames(calls), "\x00")

	for {
		c.mu.Lock()
		if c.entries == nil {
			c.entries = map[string]*composeCacheEntry{}
		}
		if entry, ok := c.entries[key]; ok {
			if entry.fingerprint == fingerprint {
				done := entry.done
				c.mu.Unlock()
				<-done
				return entry.result, true
			}
			// A resolution for a different fingerprint is in flight:
			// wait for it and re-check, so two callers that raced a
			// source change do not each run packages.Load. A finished
			// entry is replaced directly below.
			select {
			case <-entry.done:
				// finished: fall through and replace
			default:
				done := entry.done
				c.mu.Unlock()
				<-done
				continue
			}
		}
		entry := &composeCacheEntry{fingerprint: fingerprint, done: make(chan struct{})}
		c.entries[key] = entry
		resolve := c.resolve
		if resolve == nil {
			resolve = resolveComposeReceiverTypes
		}
		c.mu.Unlock()

		entry.result = resolve(moduleDirs, calls)
		close(entry.done)
		return entry.result, true
	}
}

// sortedCallNames returns the call names in sorted order, so the cache key
// does not depend on map iteration order.
func sortedCallNames(calls map[string]bool) []string {
	names := make([]string, 0, len(calls))
	for name := range calls {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// composeFingerprint returns a string identifying the non-test .go files
// directly in dirs (no recursion): each file's path, size and
// modification time.
func composeFingerprint(dirs []string) string {
	var b strings.Builder
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			b.WriteString(dir)
			b.WriteByte(0)
			b.WriteString(err.Error())
			b.WriteByte(0)
			continue
		}
		for _, e := range entries {
			name := e.Name()
			if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			path := filepath.Join(dir, name)
			info, err := e.Info()
			if err != nil {
				b.WriteString(path)
				b.WriteByte(0)
				b.WriteString(err.Error())
				b.WriteByte(0)
				continue
			}
			b.WriteString(path)
			b.WriteByte(0)
			b.WriteString(strconv.FormatInt(info.Size(), 10))
			b.WriteByte(0)
			b.WriteString(strconv.FormatInt(info.ModTime().UnixNano(), 10))
			b.WriteByte(0)
		}
	}
	return b.String()
}

// handComposeNonWidget returns the composition call sites under dirs whose
// receiver type-checked as something other than a glimmer core.Widget (a
// model edit, not widget composition), resolving them when the cached
// entry for the directory set and call set no longer matches the current
// sources.
// A nil result means nothing was recorded: every call stays flagged. When
// no dir is inside a Go module, load drops the whole set and this returns
// nil without reading or writing the cache.
func handComposeNonWidget(dirs []string, calls map[string]bool) map[string]map[int]bool {
	result, ok := handComposeTypes.load(dirs, calls)
	if !ok {
		return nil
	}
	return result
}

// handComposeTypes is the process-wide receiver-type cache CheckHandCompose
// consults before walking. It always uses the real resolver.
var handComposeTypes = composeReceiverTypes{resolve: resolveComposeReceiverTypes}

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
