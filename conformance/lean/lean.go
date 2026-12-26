// Package lean checks that a program or package on garnish's packages does not link
// the designer: one careless import would bring all of it into the binary. garnish's
// conformance tests use it for the packages other applications import, and such an
// application can use it for itself.
//
// **invariant:** used by tests only.
package lean

import (
	"fmt"
	"os/exec"
	"sort"
	"strings"
)

const module = "example.com/garnish"

// Designer are the garnish packages a lean package may not reach, each standing for
// itself and everything below it. The first group is the user interface; the second
// is the document model and the catalog, which every other designer package reaches,
// so a new one is caught through them.
var Designer = []string{
	"pages", "cards", "widgets", "app/projectwidgets",
	"app/models", "app/catalog", "app/sourcetrip", "app/widgetschema",
	"app/databinding", "app/widgetembed", "app/omniblocks", "app/server/gqlsource",
}

// Closure lists every package pkg links, with its direct imports, by asking go list
// in dir under env (nil for this process's) with the extra flags given.
func Closure(dir, pkg string, env, flags []string) (map[string][]string, error) {
	args := append([]string{"list"}, flags...)
	cmd := exec.Command("go", append(args, "-deps", "-f", `{{.ImportPath}} {{join .Imports " "}}`, pkg)...)
	cmd.Dir, cmd.Env = dir, env
	out, err := cmd.Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			err = fmt.Errorf("%w\n%s", err, ee.Stderr)
		}
		return nil, fmt.Errorf("go list -deps %s: %w", pkg, err)
	}
	closure := map[string][]string{}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		f := strings.Fields(line)
		closure[f[0]] = f[1:]
	}
	return closure, nil
}

// DesignerImports returns, sorted, one line per package of closure (import path to
// its direct imports) that a designer package is: the package, and the chain of
// imports from root that reaches it.
func DesignerImports(root string, closure map[string][]string) []string {
	parent := map[string]string{root: ""}
	queue := []string{root}
	var out []string
	for len(queue) > 0 {
		p := queue[0]
		queue = queue[1:]
		for _, d := range Designer {
			full := module + "/" + d
			if p != full && !strings.HasPrefix(p, full+"/") {
				continue
			}
			chain := p
			for q := parent[p]; q != ""; q = parent[q] {
				chain = q + " -> " + chain
			}
			out = append(out, strings.ReplaceAll(chain, module+"/", ""))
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
