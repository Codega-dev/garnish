// This file primes the process-wide hand-compose receiver-type cache so
// the packages.Load overlaps the serial tests: the real-tree tests all
// block on the load for the full directory set, and parallel tests start
// only after every serial test has finished, so without this prime the
// load cannot begin before then.
package conformance

import (
	"os"
	"path/filepath"
	"testing"
)

// TestMain starts the resolver load in the background before the tests
// run and does not wait for it: by the time the parallel real-tree tests
// need the cache it is (usually) warm, and a load for a different
// directory set resolves separately. The glimmer path has no effect on
// the result — collectComposeDirs walks only the Consumer roots under
// garnishRoot. If os.Getwd fails, skip the priming and still run the
// tests. The same background start warms the gofmt and dual-wiring
// caches: their cold passes (formatting every tracked file, parsing
// every .glimmer.go doc) otherwise fall on the critical path of the
// first real-tree collection.
func TestMain(m *testing.M) {
	if cwd, err := os.Getwd(); err == nil {
		garnishRoot := filepath.Dir(cwd) // .../garnish/conformance -> .../garnish
		cfg := DefaultConfig(filepath.Join(garnishRoot, "..", "glimmer"), garnishRoot)
		go handComposeNonWidget(collectComposeDirs(cfg), cfg.CompositionCalls)
		go CheckGofmt(cfg)
		go CheckDualWiring(cfg)
		go startBrowserGraph()
	}
	os.Exit(m.Run())
}
