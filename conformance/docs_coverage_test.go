package conformance

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"unicode"
)

// toolPageExclusions lists tools that intentionally have no page under
// docs/kb/tools/, with a reason. The fix-review loop is being retired, so the
// supervisor packages get no page. Every cmd/ directory currently has one.
var toolPageExclusions = map[string]string{
	"app/supervise":     "being removed",
	"app/fixgraft":      "being removed",
	"app/fixset":        "being removed",
	"app/fixshadow":     "being removed",
	"app/mutantoverlay": "being removed",
}

// TestEveryToolHasAPage checks that each directory under cmd/ either has a
// page under docs/kb/tools/ or an entry in toolPageExclusions with a reason.
func TestEveryToolHasAPage(t *testing.T) {
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Dir(cwd)
	cmdDir := filepath.Join(root, "cmd")
	entries, err := os.ReadDir(cmdDir)
	if err != nil {
		t.Fatal(err)
	}
	var tools []string
	for _, e := range entries {
		if e.IsDir() {
			tools = append(tools, e.Name())
		}
	}
	sort.Strings(tools)

	for _, tool := range tools {
		if reason, ok := toolPageExclusions[tool]; ok {
			if strings.TrimSpace(reason) == "" {
				t.Errorf("tool %q excluded without a reason", tool)
			}
			continue
		}
		page := filepath.Join(root, "docs", "kb", "tools", tool+".md")
		if _, err := os.Stat(page); err != nil {
			t.Errorf("cmd/%s has no page at docs/kb/tools/%s.md", tool, tool)
		}
	}
	for tool, reason := range toolPageExclusions {
		if strings.TrimSpace(reason) == "" {
			t.Errorf("tool %q excluded without a reason", tool)
		}
	}
}

// pageBuildReceiver matches the Build method a page root declares in its
// pages/*.glimmer.go layout file.
var pageBuildReceiver = regexp.MustCompile(`(?m)^func \([^)]*\*([A-Za-z0-9_]+)\) Build\(\)`)

// buildablePageTypes returns the receiver types of Build methods declared in
// pages/*.glimmer.go: the types a page constructor can return.
func buildablePageTypes(t *testing.T, pagesDir string) map[string]bool {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(pagesDir, "*.glimmer.go"))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]bool{}
	for _, path := range matches {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range pageBuildReceiver.FindAllStringSubmatch(string(raw), -1) {
			out[m[1]] = true
		}
	}
	return out
}

// docSlugForPageType turns a page constructor's type into its spec basename:
// ThemePage -> theme, GpuQueue -> gpu-queue, DataBrowser -> data-browser.
func docSlugForPageType(typ string) string {
	name := strings.TrimSuffix(typ, "Page")
	var b strings.Builder
	for i, r := range name {
		if i > 0 && unicode.IsUpper(r) {
			prev := rune(name[i-1])
			if unicode.IsLower(prev) || unicode.IsDigit(prev) {
				b.WriteByte('-')
			}
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}

// shellRegisteredPageTypes reads the page registry the shell uses:
// pages/main_page.glimmer.go's AddPage calls. A page may sit directly in the
// shell or inside a wrapper container, so the helper follows the layout's
// New<Type>() bindings and AddChild edges to the page roots each AddPage call
// installs.
func shellRegisteredPageTypes(t *testing.T, root string) []string {
	t.Helper()
	pagesDir := filepath.Join(root, "pages")
	layoutPath := filepath.Join(pagesDir, "main_page.glimmer.go")
	raw, err := os.ReadFile(layoutPath)
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, layoutPath, raw, 0)
	if err != nil {
		t.Fatal(err)
	}
	buildable := buildablePageTypes(t, pagesDir)

	// varType maps a layout variable to the local type its constructor makes.
	varType := map[string]string{}
	// children maps a layout variable to the variables added under it.
	children := map[string][]string{}
	// pageRoots is the third argument of every main_shell.AddPage call.
	var pageRoots []string

	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			switch st := n.(type) {
			case *ast.AssignStmt:
				if len(st.Lhs) != 1 || len(st.Rhs) != 1 {
					return true
				}
				id, ok := st.Lhs[0].(*ast.Ident)
				if !ok {
					return true
				}
				call, ok := st.Rhs[0].(*ast.CallExpr)
				if !ok {
					return true
				}
				ctor, ok := call.Fun.(*ast.Ident)
				if !ok || !strings.HasPrefix(ctor.Name, "New") {
					return true
				}
				varType[id.Name] = strings.TrimPrefix(ctor.Name, "New")
			case *ast.ExprStmt:
				call, ok := st.X.(*ast.CallExpr)
				if !ok {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				recv, ok := sel.X.(*ast.Ident)
				if !ok {
					return true
				}
				switch sel.Sel.Name {
				case "AddChild":
					if len(call.Args) == 1 {
						if arg, ok := call.Args[0].(*ast.Ident); ok {
							children[recv.Name] = append(children[recv.Name], arg.Name)
						}
					}
				case "AddPage":
					if len(call.Args) == 3 {
						if arg, ok := call.Args[2].(*ast.Ident); ok {
							pageRoots = append(pageRoots, arg.Name)
						}
					}
				}
			}
			return true
		})
	}

	var types []string
	seen := map[string]bool{}
	var visit func(name string)
	visit = func(name string) {
		if typ, ok := varType[name]; ok && buildable[typ] && !seen[typ] {
			seen[typ] = true
			types = append(types, typ)
		}
		for _, child := range children[name] {
			visit(child)
		}
	}
	for _, r := range pageRoots {
		visit(r)
	}
	sort.Strings(types)
	return types
}

// TestEveryPageHasASpec checks that each registered application page has a
// spec under docs/kb/pages/. The page list is derived from the shell's own
// page registry (pages/main_page.glimmer.go), not kept by hand.
func TestEveryPageHasASpec(t *testing.T) {
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Dir(cwd)
	pageTypes := shellRegisteredPageTypes(t, root)
	if len(pageTypes) == 0 {
		t.Fatal("no registered application pages found in pages/main_page.glimmer.go")
	}
	for _, typ := range pageTypes {
		slug := docSlugForPageType(typ)
		page := filepath.Join(root, "docs", "kb", "pages", slug+".md")
		if _, err := os.Stat(page); err != nil {
			t.Errorf("registered page %q (%s) has no spec at docs/kb/pages/%s.md", typ, slug, slug)
		}
	}
}

// TestPlansCarryAStatus checks that every plan document under docs/plans/
// carries a Status: line near the top.
func TestPlansCarryAStatus(t *testing.T) {
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Dir(cwd)
	plansDir := filepath.Join(root, "docs", "plans")
	entries, err := os.ReadDir(plansDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(plansDir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(string(raw), "\n")
		found := false
		for i, line := range lines {
			if i > 12 {
				break
			}
			if strings.HasPrefix(strings.TrimSpace(line), "Status:") {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("docs/plans/%s has no Status: line near the top", e.Name())
		}
	}
}
