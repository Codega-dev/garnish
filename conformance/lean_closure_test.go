// Closure guards for the packages another application imports: garnish's
// document page is meant to be used without the designer, and one careless
// import would bring the whole designer into that application's binary.
package conformance

import (
	"os"
	"os/exec"
	"sort"
	"strings"
	"testing"
)

// leanPackages are the garnish packages other applications import. Each must
// reach no designer package. Add a package here when it gets its first
// importer outside garnish.
var leanPackages = []string{"docpage", "wikipage", "app/collab/gqlrelay", "app/wikifs"}

// designerPackages are the garnish packages a lean package may not reach, each
// standing for itself and everything below it. The first group is the user
// interface; the second is the document model and the catalog, which every
// other designer package reaches, so a new one is caught through them.
var designerPackages = []string{
	"pages", "cards", "widgets", "app/projectwidgets",
	"app/models", "app/catalog", "app/sourcetrip", "app/widgetschema",
	"app/databinding", "app/widgetembed", "app/omniblocks", "app/server/gqlsource",
}

const garnishModule = "example.com/garnish"

// designerImports returns, sorted, one line per package of closure (import
// path to its direct imports) that a designer package is: the package, and the
// chain of imports from root that reaches it.
func designerImports(root string, closure map[string][]string) []string {
	parent := map[string]string{root: ""}
	queue := []string{root}
	var out []string
	for len(queue) > 0 {
		p := queue[0]
		queue = queue[1:]
		for _, d := range designerPackages {
			full := garnishModule + "/" + d
			if p != full && !strings.HasPrefix(p, full+"/") {
				continue
			}
			chain := p
			for q := parent[p]; q != ""; q = parent[q] {
				chain = q + " -> " + chain
			}
			out = append(out, strings.ReplaceAll(chain, garnishModule+"/", ""))
			break
		}
		for _, imp := range closure[p] {
			if _, seen := parent[imp]; !seen {
				parent[imp] = p
				queue = append(queue, imp)
			}
		}
	}
	sort.Strings(out)
	return out
}

// closureOf lists every package pkg links, with its direct imports, under env.
func closureOf(t *testing.T, root, pkg string, env, flags []string) map[string][]string {
	t.Helper()
	args := append([]string{"list"}, browserModfileFlag(t, root)...)
	args = append(args, flags...)
	args = append(args, "-deps", "-f", `{{.ImportPath}} {{join .Imports " "}}`, "./"+pkg)
	cmd := exec.Command("go", args...)
	cmd.Dir, cmd.Env = root, env
	out, err := cmd.Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			t.Fatalf("go list -deps ./%s: %v\n%s", pkg, err, ee.Stderr)
		}
		t.Fatalf("go list -deps ./%s: %v", pkg, err)
	}
	closure := map[string][]string{}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		f := strings.Fields(line)
		closure[f[0]] = f[1:]
	}
	return closure
}

// TestLeanPackagesReachNoDesignerPackage lists the full dependency closure of
// every package in leanPackages, natively and for the browser, and fails with
// the import chain when a designer package is in it.
func TestLeanPackagesReachNoDesignerPackage(t *testing.T) {
	root := browserModuleRoot(t)
	for _, pkg := range leanPackages {
		for _, build := range []struct {
			name       string
			env, flags []string
		}{
			{"native", os.Environ(), nil},
			{"js", browserEnv(), browserTagFlags(t, root)},
		} {
			t.Run(pkg+"/"+build.name, func(t *testing.T) {
				closure := closureOf(t, root, pkg, build.env, build.flags)
				if len(closure) < 2 {
					t.Fatalf("closure of %s has %d packages; the check would prove nothing", pkg, len(closure))
				}
				t.Logf("%s links %d packages", pkg, len(closure))
				for _, chain := range designerImports(garnishModule+"/"+pkg, closure) {
					t.Errorf("%s reaches a designer package: %s; move what needs it behind a hook the host sets", pkg, chain)
				}
			})
		}
	}
}

// TestDesignerImportsNamesTheChain: a designer package is reported with the
// imports that reach it, a package below one counts, and a neighbour whose
// name only starts the same does not.
func TestDesignerImportsNamesTheChain(t *testing.T) {
	const m = garnishModule + "/"
	got := designerImports(m+"lean", map[string][]string{
		m + "lean":              {m + "app/collab", m + "app/modelsize", "fmt"},
		m + "app/collab":        {m + "app/models/goread"},
		m + "app/models/goread": {"go/parser"},
	})
	want := "lean -> app/collab -> app/models/goread"
	if len(got) != 1 || got[0] != want {
		t.Errorf("designerImports = %q, want [%q]", got, want)
	}
	if got := designerImports(m+"lean", map[string][]string{m + "lean": {"fmt"}}); len(got) != 0 {
		t.Errorf("a clean closure reported %q", got)
	}
}
