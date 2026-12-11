package conformance

// RuleBacklog is the number of entries the backlogs list for rule:
// its exemptions, its advisory-baseline files, and its own backlog map.
func RuleBacklog(rule string) int {
	n := len(defaultExemptions()[rule]) + len(advisoryBaseline[rule])
	switch rule {
	case "go-built-cells":
		n += len(goBuiltCellsBacklog)
	case "hand-compose":
		n += len(handComposeBacklog) + len(handComposeUnconverted)
	case "hand-wiring":
		n += len(handWiringBacklog)
	case "named-spacing":
		n += len(namedSpacingBacklog)
	case "raw-type":
		n += len(rawTypeBacklog)
	case "wire-config":
		n += len(wireConfigBacklog)
	case "doc-invariant":
		n += len(pkgDocBacklog) + len(cmdInvariantBacklog)
	case "scan":
		n += len(unscannedWidgetBuilders)
	}
	return n
}