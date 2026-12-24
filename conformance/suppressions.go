package conformance

import (
	"fmt"
	"sort"
	"strings"
)

// The two rules that keep conformance:ignore directives honest.
//
// A directive names the rule it silences and says why. Before these rules
// nothing checked either: the parser matched every word of the comment, so a
// reason naming another rule silenced that rule too, and no count kept
// directives from quietly multiplying as an alternative to fixing a finding.
const (
	ruleSuppressionReason = "suppression-has-a-reason"
	ruleIgnoreBudget      = "ignore-directive-budget"
)

// ignoreBudget is the most conformance:ignore directives garnish source may
// carry per rule: the count right after Epic 1134.1 rewrote every directive
// into the `rule -- reason` form. It is a ceiling, not a target. A directive
// leaves (its finding fixed) only by lowering this number in the same change,
// and a new suppression of a capped rule has to fix an existing one first.
// glimmer's directives are not counted here: they are glimmer's to budget.
//
// hand-wiring is 12 rather than the 10 pinned by 1134.1: three directives came
// in from garnish main after that count, each guarding a non-widget event
// source the wire model cannot express — pages/main_page.go (the action
// registry's SubscribeFailed), pages/saved_views.go
// (appsettings.SubscribeKeyChanged), and pages/voice_control.go
// (SubscribeMutated on the canvas chosen at runtime).
var ignoreBudget = map[string]int{
	"custom-spacing": 7,
	"go-built-cells": 2,
	"hand-wiring":    12,
	"wire-config":    6,
}

// ignoreDirectiveSeen is one conformance:ignore directive in a scanned file.
type ignoreDirectiveSeen struct {
	File   string
	Line   int
	Repo   string // the root's Repo label: "glimmer" | "garnish"
	Text   string // the raw comment text
	Parsed suppression
}

// ignoreDirectives walks cfg's roots and returns every conformance:ignore
// directive, in file then line order.
func ignoreDirectives(cfg Config) []ignoreDirectiveSeen {
	var out []ignoreDirectiveSeen
	walkFiles(cfg, func(cfg Config, f parsedFile) []Finding {
		for _, cg := range f.AST.Comments {
			for _, c := range cg.List {
				if s, ok := parseSuppression(c.Text); ok {
					out = append(out, ignoreDirectiveSeen{
						File: f.Abs, Line: f.line(c.Pos()), Repo: f.Repo, Text: c.Text, Parsed: s,
					})
				}
			}
		}
		return nil
	})
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].File != out[j].File {
			return out[i].File < out[j].File
		}
		return out[i].Line < out[j].Line
	})
	return out
}

// countIgnoreDirectives returns how many directives cfg's roots carry per rule
// in repo, a directive naming several rules counting once for each. "all" is
// skipped: it names no rule (suppression-has-a-reason reports it).
func countIgnoreDirectives(cfg Config, repo string) map[string]int {
	counts := map[string]int{}
	for _, d := range ignoreDirectives(cfg) {
		if d.Repo != repo {
			continue
		}
		for _, name := range d.Parsed.Rules {
			if name == "all" {
				continue
			}
			counts[name]++
		}
	}
	return counts
}

// CheckSuppressionReason flags a conformance:ignore directive that is not the
// documented form:
//
//	// conformance:ignore <rule>[,<rule>...] -- <reason>
//
// A directive with no `--` separator, or nothing after it, leaves the next
// reader guessing whether the exception still applies; a directive naming a
// rule the suite does not know (a typo, a renamed rule) suppresses nothing and
// reads as though it does; and `all` is not a rule, so a line exempt from
// several rules names each of them.
//
// glimmer source still uses the old form (no separator) and is exempt until
// glimmer's own directive change lands. Old-form directives in garnish are
// reported: garnish uses the form above.
func CheckSuppressionReason(cfg Config) []Finding {
	known := map[string]bool{}
	for _, n := range AllRuleNames() {
		known[n] = true
	}
	var out []Finding
	for _, d := range ignoreDirectives(cfg) {
		if d.Repo == "glimmer" && !d.Parsed.HasReason {
			continue // old form in glimmer, converted by glimmer's own change
		}
		if !d.Parsed.HasReason {
			out = append(out, Finding{
				File: d.File, Line: d.Line, Rule: ruleSuppressionReason, Severity: Blocking,
				Message: "suppression has no reason: write `// conformance:ignore <rule> -- <why this line is exempt>` so the exception can be judged",
			})
		} else if d.Parsed.Reason == "" {
			out = append(out, Finding{
				File: d.File, Line: d.Line, Rule: ruleSuppressionReason, Severity: Blocking,
				Message: "suppression has an empty reason: say after the `--` why this line is exempt",
			})
		}
		if len(d.Parsed.Rules) == 0 {
			out = append(out, Finding{
				File: d.File, Line: d.Line, Rule: ruleSuppressionReason, Severity: Blocking,
				Message: "suppression names no rule: write the rule it silences before the `--` (a line exempt from several rules names each of them)",
			})
		}
		for _, name := range d.Parsed.Rules {
			if name == "all" {
				out = append(out, Finding{
					File: d.File, Line: d.Line, Rule: ruleSuppressionReason, Severity: Blocking,
					Message: "`all` is not a rule: name each rule the line is exempt from",
				})
				continue
			}
			if !known[name] {
				out = append(out, Finding{
					File: d.File, Line: d.Line, Rule: ruleSuppressionReason, Severity: Blocking,
					Message: fmt.Sprintf("suppression names unknown rule %q: it silences nothing (closest rules: %s)", name, closestRules(name, known)),
				})
			}
		}
	}
	return out
}

// closestRules suggests the known rule names closest to an unknown one: the
// rules sharing a hyphen-separated word with it, so `raw-typ` points at
// `raw-type` and `no-raw-colors` at `raw-color`. Sorted, at most six.
func closestRules(name string, known map[string]bool) string {
	words := map[string]bool{}
	for _, w := range strings.Split(name, "-") {
		if w != "" {
			words[w] = true
		}
	}
	var close []string
	for k := range known {
		for _, w := range strings.Split(k, "-") {
			if words[w] {
				close = append(close, k)
				break
			}
		}
	}
	if len(close) == 0 {
		return "none"
	}
	sort.Strings(close)
	if len(close) > 6 {
		close = close[:6]
	}
	return strings.Join(close, ", ")
}

// CheckIgnoreBudget flags a conformance:ignore directive in garnish source for
// a rule whose ignoreBudget is already spent: the directive is one suppression
// past the ceiling, so either the finding behind it gets fixed or an existing
// suppression of that rule goes first. Directives are counted in file then line
// order, so the finding points at the suppression that is over.
func CheckIgnoreBudget(cfg Config) []Finding {
	seen := map[string]int{}
	var out []Finding
	for _, d := range ignoreDirectives(cfg) {
		if d.Repo != "garnish" {
			continue
		}
		for _, name := range d.Parsed.Rules {
			if name == "all" {
				continue // no rule; suppression-has-a-reason reports it
			}
			seen[name]++
			budget, capped := ignoreBudget[name]
			if !capped || seen[name] <= budget {
				continue
			}
			out = append(out, Finding{
				File: d.File, Line: d.Line, Rule: ruleIgnoreBudget, Severity: Blocking,
				Message: fmt.Sprintf("ignore-directive budget for %q (%d) is spent: fix the finding instead of suppressing it, or remove another %q suppression first", name, budget, name),
			})
		}
	}
	return out
}
