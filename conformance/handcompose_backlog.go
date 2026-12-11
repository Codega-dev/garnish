package conformance

// handComposeBacklog is the shrink-only map of the remaining
// `// hand-compose: dynamic <reason> YYYY-MM-DD` markers, as file →
// count of dated dynamic markers in that file. Only the genuinely
// dynamic kind is a real exemption — programmatic widgets and pages
// with no `.glimmer.go` by design, the step body mounted by the shell,
// stamped row templates — and that count must only fall.
//
// The test (TestHandComposeBacklogShrinkOnly in handcompose_test.go)
// fails if a file's count rises or a file appears that is not listed,
// and passes (with a note to remove the entry) if a count falls.
// Never add an entry: convert the site instead (stamp the rows through
// SetSource; declare the structure in Build).
//
// Keys are repo-relative with forward slashes, matching the exemption
// key style (e.g. RepoRoot="../garnish" yields "widgets/canvas.go").
var handComposeBacklog = map[string]int{
	// Stamped row template, one instance per list item.
	"cards/fieldeditors.go": 2,
	// Programmatic pager widget with no .glimmer.go by design.
	"cards/print_preview.go": 5,
	// The step body is the target's panel, mounted by the shell.
	"pages/configure_binding.go": 1,
	// Pure-Go help page with no .glimmer.go by design.
	"pages/printing.go": 5,
	// Programmatic toolbar buttons, installed once by whoever arrives first.
	"pages/wiki_drafts.go":  1,
	"pages/wiki_history.go": 1,
	// Print-dedicated composition plus the programmatic toolbar button.
	"pages/wiki_print.go": 2,
	// Programmatic toolbar (bar, status label, save button), installed once.
	"pages/wiki_save.go": 3,
}
