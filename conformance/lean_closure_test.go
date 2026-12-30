// Closure guards for the packages another application imports: garnish's
// document page is meant to be used without the designer, and one careless
// import would bring the whole designer into that application's binary.
package conformance

import (
	"os"
	"testing"

	"example.com/garnish/conformance/lean"
)

// leanPackages are the garnish packages other applications import. Each must
// reach no designer package. Add a package here when it gets its first
// importer outside garnish.
var leanPackages = []string{"docpage", "wikipage", "wikipage/wikihost", "app/collab/gqlrelay", "app/wikifs",
	"app/server/authconn", "app/signin", "app/userstore", "chatpanel", "app/servedpage", "servedhost"}

const garnishModule = "example.com/garnish"

// TestLeanPackagesReachNoDesignerPackage lists the full dependency closure of
// every package in leanPackages, natively and for the browser, and fails with
// the import chain when a designer package is in it.
func TestLeanPackagesReachNoDesignerPackage(t *testing.T) {
	t.Parallel()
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
				closure, err := lean.Closure(root, "./"+pkg, build.env, append(browserModfileFlag(t, root), build.flags...))
				if err != nil {
					t.Fatal(err)
				}
				if len(closure) < 2 {
					t.Fatalf("closure of %s has %d packages; the check would prove nothing", pkg, len(closure))
				}
				t.Logf("%s links %d packages", pkg, len(closure))
				for _, chain := range lean.DesignerImports(garnishModule+"/"+pkg, closure) {
					t.Errorf("%s reaches a designer package: %s; move what needs it behind a hook the host sets", pkg, chain)
				}
			})
		}
	}
}
