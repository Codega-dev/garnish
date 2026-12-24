package pagecheck

import (
	"fmt"
	"sort"
	"strings"
)

// compareToBacklog compares actual per-file per-rule finding counts against
// the shrink-only backlog. existing names every designed file
// (repo-relative) present on disk, distinguishing a file whose findings fell
// to zero from a file that no longer exists. It returns problem lines: a
// count above its entry, a finding with no entry, an entry for a vanished
// file, and a count below its entry (exact match — lower the entry when the
// count falls). The notes slice is kept for signature compatibility and is
// always empty.
func CompareToBacklog(found, backlog map[string]map[string]int, existing map[string]bool) (problems, notes []string) {
	for file, rules := range found {
		want, ok := backlog[file]
		for rule, n := range rules {
			if !ok {
				problems = append(problems, fmt.Sprintf("%s [%s]: %d finding(s) with no backlog entry — fix the page", file, rule, n))
				continue
			}
			w, listed := want[rule]
			if !listed {
				problems = append(problems, fmt.Sprintf("%s [%s]: %d finding(s) with no backlog entry — fix the page", file, rule, n))
			} else if n > w {
				problems = append(problems, fmt.Sprintf("%s [%s]: count rose %d -> %d — fix the page", file, rule, w, n))
			} else if n < w {
				problems = append(problems, fmt.Sprintf("%s [%s]: count fell %d -> %d — lower the entry to %d (burn down)", file, rule, w, n, n))
			}
		}
	}
	for file, rules := range backlog {
		if _, ok := found[file]; ok {
			// Rules in the backlog with no current finding fell to zero.
			for rule, w := range rules {
				if _, ok := found[file][rule]; !ok {
					problems = append(problems, fmt.Sprintf("%s [%s]: no finding remains (was %d) — delete the entry (burn down)", file, rule, w))
				}
			}
			continue
		}
		if !existing[file] {
			problems = append(problems, fmt.Sprintf("%s: file no longer exists (had %d rule(s) listed) — delete the entry (burn down)", file, len(rules)))
			continue
		}
		for rule, w := range rules {
			problems = append(problems, fmt.Sprintf("%s [%s]: no finding remains (was %d) — delete the entry (burn down)", file, rule, w))
		}
	}
	sort.Strings(problems)
	sort.Strings(notes)
	return problems, notes
}

// annotateProblems attaches the finding messages behind each problem line
// ("file [rule]: ..."), capped at five, so a failure prints what to fix.
func AnnotateProblems(problems []string, msgs map[string]map[string][]string) []string {
	out := make([]string, 0, len(problems))
	for _, p := range problems {
		detail := ""
		if i := strings.Index(p, " ["); i >= 0 {
			file := p[:i]
			rest := p[i+2:]
			rule := rest
			if j := strings.Index(rest, "]"); j >= 0 {
				rule = rest[:j]
			}
			if ms := msgs[file][rule]; len(ms) > 0 {
				capped := ms
				if len(capped) > 5 {
					capped = capped[:5]
				}
				detail = " — findings: " + strings.Join(capped, " | ")
				if len(ms) > 5 {
					detail += fmt.Sprintf(" (and %d more)", len(ms)-5)
				}
			}
		}
		out = append(out, p+detail)
	}
	return out
}
