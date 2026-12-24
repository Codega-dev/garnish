package conformance

import "sort"

// exemptDirectoryReasons documents every directory the conformance suite
// deliberately treats as out of scope although it may contain tracked Go files.
// A directory may only be exempt from the scan on a stated ground: "it is
// untracked" is not one — if a directory is exempt while git tracks Go files in
// it, the reason must say what the directory is and why it is out of scope.
//
// Keys are repo-relative forward-slash paths or directory base names; reasons
// never say "untracked" for a directory holding tracked files (see
// TestNoExemptTrackedDirectory).
var exemptDirectoryReasons = map[string]string{
	".git":           "version-control metadata, not source",
	"C:":             "Windows drive-letter placeholder directory named by the glyph scan's skip list",
	"cmd":            "command binaries and tools: scanned by the general conformance rules since Epic 1134.3, held to the binary-invariant gate instead of the package doc.go gate, and not expected to build designer widgets by the completeness walk",
	"conformance":    "the conformance suite itself: rules, backlogs and their tests, not application or framework source",
	"design-bundle":  "the shots-tagged design-bundle generator under cmd/",
	"docs":           "documentation and knowledge-base trees, not built packages",
	"node_modules":   "third-party dependency tree, never repository source",
	"reports":        "generated report output",
	"research_notes": "research notes, not built packages",
	"testdata":       "test fixtures and generator inputs, never built application packages",
	"web":            "browser and static web assets",
}

// exemptDirectoryKeys returns the directory keys in stable order for the
// scanner-exemption hygiene test.
func exemptDirectoryKeys() []string {
	keys := make([]string, 0, len(exemptDirectoryReasons))
	for k := range exemptDirectoryReasons {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
