package conformance

import (
	"os"
	"path/filepath"
	"strings"
)

// frameworkWideExcludedDirs are the top-level glimmer directories that are
// never framework-discipline roots: docs/ and cmd/ are not framework source,
// .git is not source at all, and the widget packages are covered by
// DefaultConfig instead (their styling rules deliberately do not run here).
var frameworkWideExcludedDirs = map[string]bool{
	"docs": true,
	"cmd":  true,
	".git": true,
}

// FrameworkWideConfig returns a Config whose roots are every top-level
// directory of glimmerSrc outside the ten widget packages DefaultConfig
// scans (glimmerWidgetPkgs), docs/, cmd/, .git and hidden directories. The
// directory listing is read at run time, so a new top-level package is
// covered without a code change. Each root runs at Framework tier under the
// glimmer repo label, and Enabled switches off every rule except
// leaky-import, no-runtime-reflect and scan.
//
// This is the discipline scope: the rules that apply to the whole framework,
// not only its widget packages. The styling rules deliberately stay on the
// widget packages — render/ and themes/ define the raw values the styling
// rules forbid elsewhere, so running them here would flag the definitions,
// not violations.
func FrameworkWideConfig(glimmerSrc string) Config {
	excluded := map[string]bool{}
	for d := range frameworkWideExcludedDirs {
		excluded[d] = true
	}
	for _, p := range glimmerWidgetPkgs {
		excluded[p] = true
	}

	var roots []Root
	if entries, err := os.ReadDir(glimmerSrc); err == nil {
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			name := e.Name()
			if strings.HasPrefix(name, ".") || excluded[name] {
				continue
			}
			roots = append(roots, Root{
				Dir: filepath.Join(glimmerSrc, name), RepoRoot: glimmerSrc, Repo: "glimmer", Tier: Framework,
			})
		}
	}

	enabled := map[string]bool{}
	for _, r := range Rules() {
		switch r.Name {
		case ruleLeakyImport, ruleNoReflect, RuleScan:
			// The discipline rules stay on (absent means on, so just
			// skip them). RuleScan rides on the shared walk rather than
			// the registry, so it is listed for intent, not effect.
		default:
			enabled[r.Name] = false
		}
	}
	return Config{Roots: roots, Enabled: enabled}
}
