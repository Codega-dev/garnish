// Package conformance is garnish's authority for glimmer + garnish widget
// conventions. It hosts the validator suite that keeps widget code honest:
// no raw colors, no magic geometry, no hardcoded padding, no hand-drawn curves,
// every widget registered in the catalog, and the framework/consumer drawing
// boundary.
//
// It lives in garnish (not glimmer) on purpose: glimmer must never import a
// downstream consumer, so the shared checks cannot live where glimmer's CI
// could call them. garnish may import glimmer (the allowed direction), and is
// also the only place that can validate garnish's own widgets — which are held
// to the same bar. The suite scans glimmer AND garnish widget source and runs
// in garnish CI against a sibling glimmer checkout.
//
// Two audiences, one codebase:
//   - CI — TestConformance runs RunAll over both repos.
//   - The future widget-generating agent — calls the same CheckX functions on
//     a single candidate .go file (a Config with one synthetic Root).
//
// **invariant:** every Finding carries a non-empty Rule and a File:Line that
// points at the offending source, so a developer (or the agent) can jump
// straight to it.
package conformance

import (
	"sort"
	"sync"
)

// Severity classifies a Finding. Blocking findings fail CI; Advisory findings
// are printed but do not fail (heuristic rules that may false-positive).
type Severity int

const (
	Blocking Severity = iota
	Advisory
)

func (s Severity) String() string {
	if s == Advisory {
		return "advisory"
	}
	return "blocking"
}

// Tier sets the drawing policy for a Root. glimmer is the drawing layer
// (Framework): widget code may call the render AA primitives but not
// rasterize curves by hand. garnish (Consumer) may not draw at all — it
// composes glimmer widgets; an affordance that needs painting belongs in
// glimmer.
type Tier int

const (
	Framework Tier = iota // glimmer
	Consumer              // garnish
)

func (t Tier) String() string {
	if t == Consumer {
		return "consumer"
	}
	return "framework"
}

// Root is one widget-package directory to scan, tagged with its tier and the
// repo root that exemption keys are computed against. Dir is scanned
// recursively; _test.go and testdata/ files are skipped.
//
// Exemption keys are the file path relative to RepoRoot in forward-slash form,
// e.g. RepoRoot="../glimmer" + a file under inputs yields
// "inputs/color_chooser.go"; RepoRoot="../garnish" yields
// "widgets/canvas.go". Repo is a short label used only in messages.
type Root struct {
	Dir      string // absolute path scanned recursively
	RepoRoot string // absolute repo root; exemption keys are relative to it
	Repo     string // "glimmer" | "garnish" — for human-readable messages
	Tier     Tier
}

// Finding is one rule violation at a source location.
type Finding struct {
	File     string // absolute path
	Line     int
	Rule     string // e.g. "raw-color", "hand-drawing"
	Severity Severity
	Message  string
}

// Config drives a run. Roots are the widget-package directories to scan.
// Exemptions is keyed by rule name -> shrink-only set of repo-relative paths.
// Enabled toggles rules by name (absent = on); advisory rules can be muted in
// CI without code changes.
type Config struct {
	Roots      []Root
	Exemptions map[string][]string
	Enabled    map[string]bool
	// CompositionCalls is the set of method names that mount, replace or
	// remove a child widget. DefaultConfig derives it from glimmer's source
	// so a new attaching method there is covered without editing garnish.
	CompositionCalls map[string]bool
}

// exempt reports whether key is excused from rule.
func (c Config) exempt(rule, key string) bool {
	for _, k := range c.Exemptions[rule] {
		if k == key {
			return true
		}
	}
	return false
}

// enabled reports whether a rule runs. Unlisted rules default on.
func (c Config) enabled(rule string) bool {
	if c.Enabled == nil {
		return true
	}
	on, ok := c.Enabled[rule]
	return !ok || on
}

// Rule pairs a check function with its identity. The Check reads cfg.Roots /
// cfg.Exemptions and returns findings already stamped with Name + Severity.
// RLWeight is this rule's penalty in DefaultRLWeights; the zero value is a
// decision on the record, not an omission, exactly as a literal 0.0 is today.
type Rule struct {
	Name     string
	Severity Severity
	RLWeight float64
	Check    func(cfg Config) []Finding
}

// registry is the ordered set of rules RunAll executes, built on first use by
// rules() from ruleTable (rules_table.go). Tests extend it through register
// (register_test.go).
//
// There is deliberately no init that registers a rule: the browser build links
// this package through conformance/pagecheck, an init always runs, and a rule
// registered from one keeps its check (and everything it calls) linked into
// the browser binary. Add a rule to ruleTable instead.
var (
	registryOnce sync.Once
	registry     []Rule
)

// rules returns the registry, building it from ruleTable on first use.
func rules() []Rule {
	registryOnce.Do(func() { registry = ruleTable() })
	return registry
}

// Rules returns the rules in execution order (for docs/tests).
func Rules() []Rule { return append([]Rule(nil), rules()...) }

// RunAll executes every enabled rule over cfg and returns all findings sorted
// by file then line then rule, so output is deterministic across runs.
func RunAll(cfg Config) []Finding {
	var out []Finding
	for _, r := range rules() {
		if !cfg.enabled(r.Name) {
			continue
		}
		out = append(out, r.Check(cfg)...)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].File != out[j].File {
			return out[i].File < out[j].File
		}
		if out[i].Line != out[j].Line {
			return out[i].Line < out[j].Line
		}
		return out[i].Rule < out[j].Rule
	})
	return out
}

// BlockingFindings returns only the blocking findings (the CI gate).
func BlockingFindings(findings []Finding) []Finding {
	var out []Finding
	for _, f := range findings {
		if f.Severity == Blocking {
			out = append(out, f)
		}
	}
	return out
}
