package conformance

import (
	"go/ast"
	"strings"
)

// This file holds the Ebiten-free surface the conformance/runtime subpackage
// builds on: the names of the runtime rules (referenced here for scoring,
// config exemptions, and CI reporting), plus the static AST helpers those
// checks reuse. The checks themselves construct and drive widgets, so they
// live in conformance/runtime, which imports the widget packages (and thus
// Ebiten's cgo). Keeping these names and helpers in the base package lets the
// no-cgo consumers — the mci sweep, the RL scorer — reference rule weights
// and exemptions without linking the widget stack.

// Runtime rule names. The checks are implemented in conformance/runtime; the
// names live here because score.go weights them, config_default.go exempts
// against them, and CI reports them alongside the static rules.
const (
	RuleCatalogDrift = "catalog-drift"         // widget constructor absent from the catalog
	RuleMinSize      = "min-size-floor"        // widget collapses below a legible min
	RulePurity       = "purity"                // Measure/Draw mutate observable state
	RuleFieldFuzz    = "field-fuzz"            // a field extreme panics (missing clamp)
	RuleClipping     = "clipping"              // a child's bounds escape its parent after Layout
	RuleClaimsHeight = "claims-offered-height" // Measure reports the height it is offered instead of its own
)

// RuntimeRuleNames is the runtime suite's rule vocabulary. It exists so the
// weight map and the rule-name bijection test can see rules whose Check lives
// in a package the Ebiten-free consumers never link. Add a rule above and here
// together — TestRuleNamesAreDeclaredOnce fails otherwise.
func RuntimeRuleNames() []string {
	return []string{RuleCatalogDrift, RuleMinSize, RulePurity, RuleFieldFuzz, RuleClipping, RuleClaimsHeight}
}

// NameKeyedRules are the rules whose exemption keys are widget Names rather
// than repo-relative paths, because the check constructs a widget instead of
// parsing a file. Exemption hygiene has to check those against the live
// catalog, not against the filesystem.
func NameKeyedRules() []string {
	return []string{RulePurity, RuleFieldFuzz, RuleMinSize, RuleClipping, RuleClaimsHeight}
}

// Exempt reports whether key is excused from rule — the exported form of the
// internal exemption lookup, for the runtime subpackage's per-widget checks.
func (c Config) Exempt(rule, key string) bool { return c.exempt(rule, key) }

// SrcLoc is a source position used to point a runtime finding (which has no
// AST node of its own) at the widget's constructor.
type SrcLoc struct {
	File string
	Line int
}

// ConstructorLocations indexes exported New* constructor positions across the
// scanned roots, so a runtime finding — produced by constructing a widget, not
// by parsing a node — can still point at the constructor source. Pure AST: no
// widget is constructed here.
func ConstructorLocations(cfg Config) map[string]SrcLoc {
	out := map[string]SrcLoc{}
	walkFiles(cfg, func(cfg Config, f parsedFile) []Finding {
		for _, decl := range f.AST.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv != nil || !strings.HasPrefix(fn.Name.Name, "New") {
				continue
			}
			out[fn.Name.Name] = SrcLoc{File: f.Abs, Line: f.line(fn.Name.Pos())}
		}
		return nil
	})
	return out
}
