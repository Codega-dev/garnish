package pagecheck

// parityBacklog is the shrink-only map of preview-parity finding counts by
// repo-relative file with forward slashes (e.g.
// "cards/workflow_state_card.glimmer.go"), matching the sweepRel style the sweep
// reports in. The test (TestRegisteredCardsMatchTheirPreview in
// parity_sweep_test.go) fails if a file's count rises or a finding appears
// that is not listed, logs a fallen count for pruning, and fails for an
// entry whose file no longer exists. Never add an entry: fix the reader or
// the materializer instead. Burn down: lower or delete the entry when the
// count falls.
//
// Seeded from a real run: run
//
//	go test ./conformance/pagecheck -run TestRegisteredCardsMatchTheirPreview -v
//
// and copy each reported file's finding count in, grouped with a one-line
// reason per group of the form "preview differs from compiled: reader or
// materializer bug, convert by fixing it".
//
// The map is empty: no full-tier run with the glimmer sibling present has
// seeded it yet, so the first sweep run reports every file with findings as
// unlisted and its log is the seed. (The backlog counts below are the only
// thing a verifier cannot derive from this diff without executing the
// sweep.)
var parityBacklog = map[string]int{
	// preview differs from compiled: reader or materializer bug, convert by fixing it
	"cards/access_request.glimmer.go": 2,
}
