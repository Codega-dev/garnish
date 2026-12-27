package runtime

import (
	"fmt"
	"sort"

	"example.com/garnish/conformance"
	glimcat "github.com/ricochet2200/glimmer/catalog"
)

// StaleExemptions is the runtime half of the exemption hygiene check, the
// counterpart of conformance.StaleExemptions: it covers the rules whose Check
// needs the live widget catalog, which the base package cannot run.
//
// The Name-keyed rules (purity, field-fuzz, min-size-floor, clipping) are
// checked one widget at a time — re-running the whole catalog per entry would
// cost minutes — so an entry goes stale when the catalog no longer holds that
// widget, or when the widget now passes the rule it is excused from. The
// catalog-drift entries are path-keyed and get the same leave-one-out treatment
// the base package gives its own rules.
//
// The caller must have populated the catalog (CI blank-imports the widget
// packages); with an empty catalog every Name-keyed entry would look stale,
// which is why an empty catalog is reported as one error rather than as
// twenty false ones.
func StaleExemptions(cfg conformance.Config) []string {
	entries := glimcat.All()
	if len(entries) == 0 {
		return []string{"the widget catalog is empty — blank-import example.com/garnish/app/catalog before checking Name-keyed exemptions"}
	}
	byName := make(map[string]glimcat.Widget, len(entries))
	for _, e := range entries {
		byName[e.Name] = e
	}

	var out []string
	for _, rule := range conformance.NameKeyedRules() {
		for _, name := range cfg.Exemptions[rule] {
			out = append(out, staleNameEntry(cfg, byName, rule, name)...)
		}
	}
	out = append(out, staleCatalogDriftEntries(cfg)...)
	sort.Strings(out)
	return out
}

// staleNameEntry checks one Name-keyed exemption by re-running that rule
// against that one widget with the exemption ignored.
func staleNameEntry(cfg conformance.Config, byName map[string]glimcat.Widget, rule, name string) []string {
	e, ok := byName[name]
	if !ok {
		// "BaseWidget" is the base type rather than a catalog entry, and is
		// listed so a future registration of it stays excused; anything else
		// missing is a widget that was renamed or removed.
		if name == "BaseWidget" {
			return nil
		}
		return []string{fmt.Sprintf("%s exempts widget %q, which the catalog no longer holds — remove the entry", rule, name)}
	}
	if e.New == nil {
		return nil // nothing to construct; the check skips it either way
	}
	if (rule == conformance.RuleClipping || rule == conformance.RuleMinSize) && e.Overlay {
		return []string{fmt.Sprintf("%s exempts widget %q, but the rule already skips overlay widgets — remove the entry", rule, name)}
	}
	w, ok, starterErr := constructSafe(e, "stale-"+rule+"-"+e.Name)
	if starterErr != nil {
		return []string{fmt.Sprintf("%s exempts widget %q, but its Starter cannot be applied: %v — fix the Starter, not the exemption", rule, name, starterErr)}
	}
	if !ok {
		return nil // a constructor that panics headless is unmeasurable, not fixed
	}

	var findings []conformance.Finding
	switch rule {
	case conformance.RulePurity:
		findings = CheckPurity(w, e.AllFields())
	case conformance.RuleFieldFuzz:
		findings = CheckFieldFuzz(w, e.AllFields())
	case conformance.RuleMinSize:
		findings = checkMinSizeFloor(cfg.WithoutExemptions(), []glimcat.Widget{e}, nil)
	case conformance.RuleClipping:
		findings = checkClippingPreviewed(w, e.Name)
	default:
		return nil
	}
	if len(findings) > 0 {
		return nil
	}
	return []string{fmt.Sprintf(
		"%s exempts widget %q, which now passes the rule — remove the entry (an exemption that excuses "+
			"nothing hides the next regression in that widget)", rule, name)}
}

// staleCatalogDriftEntries applies the base package's leave-one-out test to the
// one path-keyed rule whose Check lives here.
func staleCatalogDriftEntries(cfg conformance.Config) []string {
	keys := cfg.Exemptions[conformance.RuleCatalogDrift]
	if len(keys) == 0 {
		return nil
	}
	baseline := len(CheckCatalogCompleteness(cfg))
	var out []string
	for _, key := range keys {
		if len(CheckCatalogCompleteness(cfg.WithoutOneExemption(conformance.RuleCatalogDrift, key))) == baseline {
			out = append(out, fmt.Sprintf(
				"%s exempts %q, but the rule no longer fires there — remove the entry",
				conformance.RuleCatalogDrift, key))
		}
	}
	return out
}
