package checkout

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Module paths the two checkouts must declare. Roots are matched by these
// rather than by "the nearest go.mod", because a stray go.mod in a home
// directory would otherwise be accepted as a checkout.
const (
	garnishModule = "example.com/garnish"
	glimmerModule = "github.com/ricochet2200/glimmer"
)

// Roots resolves the two checkouts: garnish, defaulting to the nearest
// enclosing directory whose go.mod declares the garnish module, and glimmer,
// its ../glimmer sibling. Both are verified by module path.
func Roots() (map[string]string, error) { return resolveRoots("", "") }

// resolveRoots locates the two checkouts. garnish defaults to the nearest
// enclosing directory whose go.mod declares the garnish module; glimmer to its
// ../glimmer sibling, which is where garnish's replace directive already
// points. Both are verified by module path before anything is applied to them.
func resolveRoots(garnishRoot, glimmerRoot string) (map[string]string, error) {
	if garnishRoot == "" {
		wd, err := os.Getwd()
		if err != nil {
			return nil, err
		}
		garnishRoot, err = moduleRoot(wd, garnishModule)
		if err != nil {
			return nil, err
		}
	}
	if glimmerRoot == "" {
		glimmerRoot = filepath.Join(filepath.Dir(garnishRoot), "glimmer")
	}
	roots := map[string]string{"garnish": garnishRoot, "glimmer": glimmerRoot}
	for name, want := range map[string]string{"garnish": garnishModule, "glimmer": glimmerModule} {
		if got := moduleDecl(roots[name]); got != want {
			return nil, fmt.Errorf("%s is not a %s checkout (its go.mod declares %q) — pass -%s",
				roots[name], name, got, name)
		}
	}
	return roots, nil
}

// moduleRoot walks up from dir for the first directory whose go.mod declares
// the wanted module path.
func moduleRoot(dir, want string) (string, error) {
	for {
		if moduleDecl(dir) == want {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("no %s checkout at or above the working dir (so there is nothing to rebuild)", want)
		}
		dir = parent
	}
}

// moduleDecl reads the module path a directory's go.mod declares, or "" when
// there is no readable go.mod with a module line.
func moduleDecl(dir string) string {
	data, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "module "); ok {
			return strings.TrimSpace(rest)
		}
	}
	return ""
}
