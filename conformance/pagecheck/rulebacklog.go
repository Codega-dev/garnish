package pagecheck

import (
	"strings"

	"example.com/garnish/conformance"
)

// RuleBacklog returns how many files still carry backlog entries for rule
// across the page-check backlogs: the files in sweepBacklog and liveBacklog
// whose inner map names the rule, the buttonRuleBacklog keys prefixed with
// the rule, and — for the preview-parity rule — the parityBacklog files,
// and — for the undeclared-running rule — the undeclaredBacklog files.
func RuleBacklog(rule string) int {
	n := 0
	for _, inner := range sweepBacklog {
		if _, ok := inner[rule]; ok {
			n++
		}
	}
	for _, inner := range liveBacklog {
		if _, ok := inner[rule]; ok {
			n++
		}
	}
	prefix := rule + " "
	for key := range buttonRuleBacklog {
		if strings.HasPrefix(key, prefix) {
			n++
		}
	}
	if rule == conformance.RulePreviewParity {
		n += len(parityBacklog)
	}
	if rule == conformance.RuleUndeclaredRunning {
		for _, inner := range undeclaredBacklog {
			if _, ok := inner[rule]; ok {
				n++
			}
		}
	}
	return n
}
