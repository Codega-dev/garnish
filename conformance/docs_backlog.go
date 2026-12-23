package conformance

// docsLinkBacklog is the exact count of broken relative markdown links and
// anchors per historical document. Old plans and dated notes are records of
// their moment and are not rewritten to satisfy today's paths; instead each
// file carries the exact number of broken links it shipped with, and
// TestDocsLinksResolve fails on a file that is not listed, on more findings
// than the count, and on fewer findings than the count (shrink-only in both
// directions: the backlog is exact, not a ceiling).
//
// Keys are repo-relative with forward slashes. Only historical records belong
// here; current documentation is fixed, never listed.
var docsLinkBacklog = map[string]int{
	"docs/plans/client-architecture.md": 12,
}

// docsLinkBacklogTotal returns the total broken-link count the backlog pins;
// docs/kb/conformance/rules.md records this number.
func docsLinkBacklogTotal() int {
	total := 0
	for _, n := range docsLinkBacklog {
		total += n
	}
	return total
}

// docsPathAllowance marks one inline-code path under docs/kb as a deliberate
// historical mention in its surrounding sentence. It is the only allowed way
// to keep a path that no longer names an existing file or directory: the
// explanation and the reason are both explicit and live here, never in a
// regex or an inline test exception.
type docsPathAllowance struct {
	File   string // repo-relative markdown path, forward slashes
	Path   string // exact inline-code span text
	Reason string // why the sentence must keep the historical path
}

// docsPathAllowlist is empty: every remaining path under docs/kb was either
// pointed at the file's current location or reworded. A future historical
// mention is listed here with its reason rather than silently exempted.
var docsPathAllowlist = []docsPathAllowance{}
