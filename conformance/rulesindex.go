package conformance

// IndexRow is one row of a repository's rule index
// (docs/kb/conformance/rules.md, section "## Rule index").
type IndexRow struct {
	Rule     string   // the backticked name in the Rule column
	Severity string   // the Severity cell, trimmed
	Scope    []string // every backticked token in the Scope cell
	Check    string   // the backticked token in the Check cell
	Backlog  string   // the Backlog cell: "listed" or "empty"
	Page     string   // the link target in the Page cell, as written
}