// Scoring for the chateval case set: pure functions over recorded tool
// calls, with no network. The runner records every attempted call (actual
// tool calls plus declined approver proposals) and scores each case here.
//
// A case passes when the expected tool was called with arguments that
// satisfy the checks and every before tool came first; a no-tool case
// passes when no tool was called.
package main

import (
	"fmt"
	"regexp"
	"strings"
)

// scoreCase reports whether the recorded calls satisfy the expectation.
func scoreCase(exp evalExpect, calls []callRecord) (bool, string) {
	if exp.Tool == "" {
		if len(calls) != 0 {
			names := make([]string, 0, len(calls))
			for _, c := range calls {
				names = append(names, c.Name)
			}
			return false, fmt.Sprintf("expected no tool, got %s", strings.Join(names, ", "))
		}
		return true, ""
	}
	idx := -1
	var argReason string
	for i, call := range calls {
		if call.Name != exp.Tool {
			continue
		}
		if ok, why := checkArgs(exp, call.Args); !ok {
			if argReason == "" {
				argReason = why
			}
			continue
		}
		idx = i
		break
	}
	if idx < 0 {
		if argReason != "" {
			return false, argReason
		}
		return false, fmt.Sprintf("missing tool %q", exp.Tool)
	}
	for _, want := range exp.Before {
		found := false
		for _, call := range calls[:idx] {
			if call.Name == want {
				found = true
				break
			}
		}
		if !found {
			return false, fmt.Sprintf("before %q not called before %q", want, exp.Tool)
		}
	}
	return true, ""
}

// checkArgs verifies one call's argument JSON against the checks:
// every args_contain substring must appear, and args_match (a regular
// expression) must match.
func checkArgs(exp evalExpect, args string) (bool, string) {
	for _, sub := range exp.ArgsContain {
		if !strings.Contains(args, sub) {
			return false, fmt.Sprintf("args missing %q", sub)
		}
	}
	if exp.ArgsMatch != "" {
		ok, err := regexp.MatchString(exp.ArgsMatch, args)
		if err != nil {
			return false, fmt.Sprintf("bad args_match %q: %v", exp.ArgsMatch, err)
		}
		if !ok {
			return false, fmt.Sprintf("args do not match %q", exp.ArgsMatch)
		}
	}
	return true, ""
}
