package conformance

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// unscannedWidgetBuilders is the shrink-only map of non-test Go files outside
// every conformance root that build widgets anyway, as repo-relative
// slash path → one-line reason the file lives outside the scan. These are
// designer plumbing by layering: readers, writers and emitters of the
// designer-owned .glimmer.go, plus generated registries. They construct (or
// emit the construction of) exactly the widget the catalog entry names —
// moving them under a scanned root would misstate the layering, so the
// completeness test (TestEveryWidgetBuilderIsScanned) keeps them listed here
// instead.
//
// A file leaves the map by moving its widget construction under a scanned
// root (or by dropping it); never add an entry for new code — new UI code
// goes under a DefaultConfig root (garnishAppUIPkgs) from the start. A listed
// file that no longer builds widgets, or is gone, fails the test
// ("remove it"), so the list cannot quietly outlive the work.
var unscannedWidgetBuilders = map[string]string{
	"app/collab/sync.go":                   "tries a peer's document out in an editor that is never shown, before the real one takes it over",
	"app/models/datasetio/bind.go":         "binding emitter: emits the row-stamping closure that builds the widget the catalog entry names",
	"app/models/datasetio/bind_cells.go":   "binding emitter: emits the cell constructors (inputs.NewButton/NewLabel) the catalog entry names",
	"app/models/goread/goread.go":          "designer reader: parses the .glimmer.go Build the designer owns; its AddChild vocabulary reasons about edges, it never composes",
	"app/models/gowrite/gowrite.go":        "designer writer: emits the .glimmer.go Build the designer owns; composition text is generated, not hand-built",
	"app/models/project.go":                "document model: defines the AddChild document edge the reader materialises",
	"app/sourcetrip/sourcetrip.go":         "round-trip constructor: instantiates the live glimmer widget from a node's props (Construct)",
	"app/widgetschema/widgetschema_gen.go": "generated registry: maps catalog names to widget constructors; fix the generator, not the output",
}

// glimmerWidgetBaseNames are the base names of the glimmer widget packages,
// derived from the Framework roots DefaultConfig scans. A constructor call
// through one of these names builds a widget.
var glimmerWidgetBaseNames = func() map[string]bool {
	m := map[string]bool{}
	for _, p := range glimmerWidgetPkgs {
		m[p] = true
	}
	return m
}()

var (
	// widgetCtorRe matches X.New<Upper>(: a widget constructor call. The
	// qualifier is checked against the file's imports (an alias for a
	// glimmer widget package) or the widget base names themselves — the
	// latter covers the binding emitters, whose generated-code templates
	// name inputs.NewButton et al while the generated file carries the
	// import, not the emitter.
	widgetCtorRe = regexp.MustCompile(`\b([A-Za-z_][A-Za-z0-9_]*)\.(New[A-Z][A-Za-z0-9_]*)\s*\(`)
	// widgetAddChildRe matches any .AddChild( site: real composition, the
	// emitters' row-stamping templates, and the reader's edge vocabulary.
	widgetAddChildRe = regexp.MustCompile(`\.AddChild\s*\(`)
)

// widgetBuilders returns the repo-relative slash paths of the non-test Go
// files under root that build widgets: a call X.New<Upper>(...) where X
// resolves (via the file's imports) to a glimmer widget package, or any
// .AddChild( site.
//
// Directories named testdata and files ending _test.go are always skipped
// (mirroring walkFiles); skip reports the caller-specific exclusions and is
// consulted for every directory below root (a nil skip excludes nothing). A
// file that will not parse fails the walk: an unreadable file is evidence
// denied, not a silent skip.
func widgetBuilders(root string, skip func(rel string) bool) ([]string, error) {
	var out []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if rel == "." {
			rel = ""
		}
		if d.IsDir() {
			if rel == "" {
				return nil
			}
			if d.Name() == "testdata" {
				return filepath.SkipDir
			}
			if skip != nil && skip(rel) {
				return filepath.SkipDir
			}
			return nil
		}
		name := d.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			return nil
		}
		src, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		fset := token.NewFileSet()
		af, err := parser.ParseFile(fset, p, src, parser.ImportsOnly)
		if err != nil {
			return err
		}
		aliases := map[string]bool{}
		for _, imp := range af.Imports {
			ip := strings.Trim(imp.Path.Value, `"`)
			if !strings.HasPrefix(ip, glimmerModulePath+"/") {
				continue
			}
			top := strings.TrimPrefix(ip, glimmerModulePath+"/")
			if i := strings.Index(top, "/"); i >= 0 {
				top = top[:i]
			}
			if !glimmerWidgetBaseNames[top] {
				continue
			}
			local := top
			if imp.Name != nil {
				if imp.Name.Name == "_" || imp.Name.Name == "." {
					continue
				}
				local = imp.Name.Name
			}
			aliases[local] = true
		}
		if widgetAddChildRe.Match(src) {
			out = append(out, rel)
			return nil
		}
		for _, m := range widgetCtorRe.FindAllSubmatch(src, -1) {
			if qual := string(m[1]); aliases[qual] || glimmerWidgetBaseNames[qual] {
				out = append(out, rel)
				break
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(out)
	return out, nil
}
