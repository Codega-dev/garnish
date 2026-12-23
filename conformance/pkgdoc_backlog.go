package conformance

// pkgDocBacklog is the shrink-only map of garnish package directories that
// pre-date the package-docs gate (TestEveryGarnishPackageHasADocInvariant):
// each holds non-test Go files but no doc.go whose package comment carries
// an **invariant:** line. Never add an entry: write the package's doc.go
// (with its invariant line) and delete the entry instead. A listed directory
// that now passes, or no longer exists, fails the gate until its entry is
// removed, so the list can only shrink.
//
// Keys are repo-relative with forward slashes (RepoRoot="../garnish" yields
// "app/models/goread"). Tracked reference screens under cards/refscreens/ have
// their own doc.go per package and pass the gate, so they are not listed here.
//
// Seeded 2026-11-27 from a full-tree walk: 60 packages without a doc.go and
// 1 (app/discussion) whose doc.go carries no **invariant:** line.
var pkgDocBacklog = map[string]string{
	"app/appsettings":         "pre-existing: no doc.go yet; write the invariant and delete the entry",
	"app/authstate":           "pre-existing: no doc.go yet; write the invariant and delete the entry",
	"app/bugfeed":             "pre-existing: no doc.go yet; write the invariant and delete the entry",
	"app/bugintake":           "pre-existing: no doc.go yet; write the invariant and delete the entry",
	"app/catalog":             "pre-existing: no doc.go yet; write the invariant and delete the entry",
	"app/chatclient":          "pre-existing: no doc.go yet; write the invariant and delete the entry",
	"app/chattickets":         "pre-existing: no doc.go yet; write the invariant and delete the entry",
	"app/designtokens":        "pre-existing: no doc.go yet; write the invariant and delete the entry",
	"app/discussion":          "pre-existing: no doc.go yet; write the invariant and delete the entry",
	"app/enumcodec":           "pre-existing: no doc.go yet; write the invariant and delete the entry",
	"app/fixgraft":            "pre-existing: no doc.go yet; write the invariant and delete the entry",
	"app/fixset":              "pre-existing: no doc.go yet; write the invariant and delete the entry",
	"app/fixshadow":           "pre-existing: no doc.go yet; write the invariant and delete the entry",
	"app/fonts":               "pre-existing: no doc.go yet; write the invariant and delete the entry",
	"app/glimmervariantsrc":   "pre-existing: no doc.go yet; write the invariant and delete the entry",
	"app/imageloader":         "pre-existing: no doc.go yet; write the invariant and delete the entry",
	"app/imagestore":          "pre-existing: no doc.go yet; write the invariant and delete the entry",
	"app/localfs":             "pre-existing: no doc.go yet; write the invariant and delete the entry",
	"app/markdownloader":      "pre-existing: no doc.go yet; write the invariant and delete the entry",
	"app/mcipresence":         "pre-existing: no doc.go yet; write the invariant and delete the entry",
	"app/models":              "pre-existing: no doc.go yet; write the invariant and delete the entry",
	"app/models/dslimport":    "pre-existing: no doc.go yet; write the invariant and delete the entry",
	"app/models/garnishemit":  "pre-existing: no doc.go yet; write the invariant and delete the entry",
	"app/models/goread":       "pre-existing: no doc.go yet; write the invariant and delete the entry",
	"app/models/gowrite":      "pre-existing: no doc.go yet; write the invariant and delete the entry",
	"app/models/modelemit":    "pre-existing: no doc.go yet; write the invariant and delete the entry",
	"app/models/modelread":    "pre-existing: no doc.go yet; write the invariant and delete the entry",
	"app/models/variantio":    "pre-existing: no doc.go yet; write the invariant and delete the entry",
	"app/models/windowconfig": "pre-existing: no doc.go yet; write the invariant and delete the entry",
	"app/omniembed":           "pre-existing: no doc.go yet; write the invariant and delete the entry",
	"app/projectfuncs":        "pre-existing: no doc.go yet; write the invariant and delete the entry",
	"app/projectmethods":      "pre-existing: no doc.go yet; write the invariant and delete the entry",
	"app/projectwidgets":      "pre-existing: no doc.go yet; write the invariant and delete the entry",
	"app/review":              "pre-existing: no doc.go yet; write the invariant and delete the entry",
	"app/runsfeed":            "pre-existing: no doc.go yet; write the invariant and delete the entry",
	"app/server/authconn":     "pre-existing: no doc.go yet; write the invariant and delete the entry",
	"app/server/pluginadmin":  "pre-existing: no doc.go yet; write the invariant and delete the entry",
	"app/server/schemaadmin":  "pre-existing: no doc.go yet; write the invariant and delete the entry",
	"app/server/schemapatch":  "pre-existing: no doc.go yet; write the invariant and delete the entry",
	"app/session":             "pre-existing: no doc.go yet; write the invariant and delete the entry",
	"app/sourcetrip":          "pre-existing: no doc.go yet; write the invariant and delete the entry",
	"app/supervise":           "pre-existing: no doc.go yet; write the invariant and delete the entry",
	"app/taskintake":          "pre-existing: no doc.go yet; write the invariant and delete the entry",
	"app/themestate":          "pre-existing: no doc.go yet; write the invariant and delete the entry",
	"app/ticketintake":        "pre-existing: no doc.go yet; write the invariant and delete the entry",
	"app/trainingdata":        "pre-existing: no doc.go yet; write the invariant and delete the entry",
	"app/widgetembed":         "pre-existing: no doc.go yet; write the invariant and delete the entry",
	"app/widgetschema":        "pre-existing: no doc.go yet; write the invariant and delete the entry",
	"app/workflowgraph":       "pre-existing: no doc.go yet; write the invariant and delete the entry",
	"app/workflowlayout":      "pre-existing: no doc.go yet; write the invariant and delete the entry",
	"configs/themes":          "pre-existing: no doc.go yet; write the invariant and delete the entry",
	"conformance":             "pre-existing: no doc.go yet; write the invariant and delete the entry",
	"conformance/pagecheck":   "pre-existing: no doc.go yet; write the invariant and delete the entry",
	"conformance/runtime":     "pre-existing: no doc.go yet; write the invariant and delete the entry",
	"internal/fixshadow/gen":  "pre-existing: no doc.go yet; write the invariant and delete the entry",
	"internal/ltree":          "pre-existing: no doc.go yet; write the invariant and delete the entry",
	"models":                  "pre-existing: no doc.go yet; write the invariant and delete the entry",
	"pages/models":            "pre-existing: no doc.go yet; write the invariant and delete the entry",
	"pkg/icons":               "pre-existing: no doc.go yet; write the invariant and delete the entry",
	"pkg/icons/material":      "pre-existing: no doc.go yet; write the invariant and delete the entry",
	"widgets/models":          "pre-existing: no doc.go yet; write the invariant and delete the entry",
}

// cmdInvariantBacklog is the shrink-only map of cmd/<name>/ binaries that
// pre-date the binaries gate (TestEveryCmdPackageStatesAnInvariant): none of
// their non-test files carries **invariant:** in a package comment or a func
// main comment. Never add an entry: write the binary's invariant (a package
// comment or a main-function comment in cmd/<binary>/main.go) and delete the
// entry instead. A listed binary that now passes, or no longer exists, fails
// the gate until its entry is removed, so the list can only shrink.
//
// Keys are repo-relative with forward slashes (RepoRoot="../garnish" yields
// "cmd/garnish-preview"). Seeded 2026-11-27 from a full-tree walk: 19 of 19
// binaries fail (cmd/garnish carries an **invariant:** line only on a
// non-entry closure comment, so it counts as failing by construction).
var cmdInvariantBacklog = map[string]string{
	"cmd/chateval":          "pre-existing: no package or main-function invariant yet; write the invariant and delete the entry",
	"cmd/design-bundle":     "pre-existing: no package or main-function invariant yet; write the invariant and delete the entry",
	"cmd/dnd-region-shots":  "pre-existing: no package or main-function invariant yet; write the invariant and delete the entry",
	"cmd/garnish-preview":   "pre-existing: no package or main-function invariant yet; write the invariant and delete the entry",
	"cmd/genprojectwidgets": "pre-existing: no package or main-function invariant yet; write the invariant and delete the entry",
	"cmd/gentemplateembeds": "pre-existing: no package or main-function invariant yet; write the invariant and delete the entry",
	"cmd/gentemplateshots":  "pre-existing: no package or main-function invariant yet; write the invariant and delete the entry",
	"cmd/genwidgetschema":   "pre-existing: no package or main-function invariant yet; write the invariant and delete the entry",
	"cmd/glimmer-augment":   "pre-existing: no package or main-function invariant yet; write the invariant and delete the entry",
	"cmd/glimmer-roundtrip": "pre-existing: no package or main-function invariant yet; write the invariant and delete the entry",
	"cmd/glimmerize":        "pre-existing: no package or main-function invariant yet; write the invariant and delete the entry",
	"cmd/kbupload":          "pre-existing: no package or main-function invariant yet; write the invariant and delete the entry",
	"cmd/moeeval":           "pre-existing: no package or main-function invariant yet; write the invariant and delete the entry",
	"cmd/page-render":       "pre-existing: no package or main-function invariant yet; write the invariant and delete the entry",
	"cmd/print-pdf":         "pre-existing: no package or main-function invariant yet; write the invariant and delete the entry",
	"cmd/redesign-gate":     "pre-existing: no package or main-function invariant yet; write the invariant and delete the entry",
	"cmd/webcorpus-sync":    "pre-existing: no package or main-function invariant yet; write the invariant and delete the entry",
	"cmd/widget-shots":      "pre-existing: no package or main-function invariant yet; write the invariant and delete the entry",
}
