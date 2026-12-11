// Package projectwidgets discovers project-local composables in
// {repoRoot}/widgets/, {repoRoot}/cards/, and {repoRoot}/pages/ and
// registers them with the catalog so the designer can drop them onto
// the canvas like any built-in.
//
// Two halves exist:
//   - The loader (loader.go) walks widgets/, cards/, and pages/ at
//     runtime and produces palette sections for the designer's left rail.
//   - The dispatch generator (cmd/genprojectwidgets) inspects the same
//     directories at build time and emits dispatch_generated.go, a
//     name → constructor table the runtime registration uses to
//     instantiate dropped composables without reflection.
//
// Regenerate after a widgets/, cards/, or pages/*.glimmer.go file is
// added, renamed, or removed:
//
//	go generate ./app/projectwidgets/...
//
// CI runs `go generate ./...` and fails on any working-tree diff, so
// drift between the dispatch table and the on-disk widgets is caught
// before merge (see dispatch_drift_test.go).
package projectwidgets

//go:generate go run ../../cmd/genprojectwidgets -widgets ../../widgets -cards ../../cards -pages ../../pages -out dispatch_generated.go -pages-out ../../pages/page_builders_generated.go -glimmer-root ../../../glimmer -garnish-root ../..
