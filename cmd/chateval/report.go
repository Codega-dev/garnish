// Report for chateval: one per-model table plus the full JSON detail.
//
// The table prints one row per group with passed over total, then the
// failing case ids with their first failing check, then the totals. The
// full detail (pass, tools in order, failing check, steps, wall time per
// case) goes to -out. Failed cases never change the exit code: only a
// setup error (bad flags, unreadable cases, missing credential, an
// unwritable -out) exits non-zero.
package main

import "fmt"

// printModelTable prints one model's per-group passed/total rows, then the
// failing case ids with their reasons, then the totals.
func printModelTable(model string, cases []evalCase, results []evalResult) {
	fmt.Printf("model %s:\n", model)
	groups := groupOrder(cases)
	byGroup := map[string][]evalResult{}
	for _, r := range results {
		byGroup[r.Group] = append(byGroup[r.Group], r)
	}
	passed, total := 0, 0
	for _, g := range groups {
		rs := byGroup[g]
		if len(rs) == 0 {
			continue
		}
		p := 0
		for _, r := range rs {
			if r.Pass {
				p++
			}
		}
		fmt.Printf("  %-8s %d/%d\n", g, p, len(rs))
		passed += p
		total += len(rs)
	}
	for _, r := range results {
		if !r.Pass {
			fmt.Printf("  FAIL %s: %s\n", r.ID, r.Reason)
		}
	}
	fmt.Printf("  total %d/%d\n", passed, total)
}

// groupOrder returns the groups in first-appearance order.
func groupOrder(cases []evalCase) []string {
	var out []string
	seen := map[string]bool{}
	for _, c := range cases {
		if !seen[c.Group] {
			seen[c.Group] = true
			out = append(out, c.Group)
		}
	}
	return out
}
