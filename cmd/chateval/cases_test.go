package main

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// knownEvalTools is every tool name a case may expect: the six omni
// engine tools plus the three read-only search plugin tools. "" (no
// tool) is allowed separately for the none group.
var knownEvalTools = map[string]bool{
	"schema_get": true, "schema_plan": true, "schema_apply": true,
	"query": true, "mutate": true, "schema_guide": true,
	"search_find": true, "search_read": true, "search_symbols": true,
}

// loadTestCases reads the checked-in case file from the package dir.
func loadTestCases(t *testing.T) []evalCase {
	t.Helper()
	for _, path := range []string{"cases.json", "../cmd/chateval/cases.json", "cmd/chateval/cases.json"} {
		cases, err := loadCases(path)
		if err == nil {
			return cases
		}
		if !os.IsNotExist(err) {
			t.Fatalf("load %s: %v", path, err)
		}
	}
	t.Fatal("cases.json not found from the test working directory")
	return nil
}

// TestCasesFileValidates holds the fixed case file to its contract: it
// parses, every case names a known check, and the groups match the plan.
func TestCasesFileValidates(t *testing.T) {
	cases := loadTestCases(t)
	if len(cases) < 25 || len(cases) > 40 {
		t.Fatalf("cases = %d, want about thirty", len(cases))
	}
	seen := map[string]bool{}
	groups := map[string]int{}
	for i, c := range cases {
		if strings.TrimSpace(c.ID) == "" {
			t.Fatalf("case %d has no id", i)
		}
		if seen[c.ID] {
			t.Fatalf("duplicate id %q", c.ID)
		}
		seen[c.ID] = true
		if strings.TrimSpace(c.Group) == "" {
			t.Fatalf("case %q has no group", c.ID)
		}
		groups[c.Group]++
		if strings.TrimSpace(c.Prompt) == "" {
			t.Fatalf("case %q has no prompt", c.ID)
		}
		if c.Expect.Tool != "" && !knownEvalTools[c.Expect.Tool] {
			t.Fatalf("case %q expects unknown tool %q", c.ID, c.Expect.Tool)
		}
		for _, b := range c.Expect.Before {
			if !knownEvalTools[b] {
				t.Fatalf("case %q has unknown before tool %q", c.ID, b)
			}
			if b == c.Expect.Tool {
				t.Fatalf("case %q lists its own tool %q in before", c.ID, b)
			}
		}
		if c.Expect.ArgsMatch != "" {
			if _, err := regexp.Compile(c.Expect.ArgsMatch); err != nil {
				t.Fatalf("case %q has bad args_match %q: %v", c.ID, c.Expect.ArgsMatch, err)
			}
		}
	}
	for _, want := range []string{"find", "read", "rows", "ticket", "none"} {
		if groups[want] == 0 {
			t.Fatalf("no cases in group %q (groups: %v)", want, groups)
		}
	}
	// The plan's per-group contracts, spot-checked by tool and shape.
	must := map[string]string{
		"find": "search_find", "read": "search_read",
		"rows": "query", "ticket": "mutate",
	}
	for _, c := range cases {
		want, ok := must[c.Group]
		if !ok {
			continue // the none group expects no tool
		}
		if c.Expect.Tool != want {
			t.Fatalf("case %q in group %q expects %q, want %q", c.ID, c.Group, c.Expect.Tool, want)
		}
	}
	for _, c := range cases {
		switch c.Group {
		case "rows":
			if len(c.Expect.Before) == 0 {
				t.Fatalf("case %q must require the guide first", c.ID)
			}
		case "ticket":
			if len(c.Expect.Before) == 0 {
				t.Fatalf("case %q must require the guide first", c.ID)
			}
			if !strings.Contains(c.Prompt, "ticket-recipes") {
				t.Fatalf("case %q must name the ticket-recipes page", c.ID)
			}
			found := false
			for _, sub := range c.Expect.ArgsContain {
				if strings.Contains(sub, "createTickets") {
					found = true
				}
			}
			if !found && !strings.Contains(c.Expect.ArgsMatch, "createTickets") {
				t.Fatalf("case %q must check for createTickets", c.ID)
			}
		case "none":
			if c.Expect.Tool != "" {
				t.Fatalf("case %q in group none expects %q, want no tool", c.ID, c.Expect.Tool)
			}
		}
	}
}
