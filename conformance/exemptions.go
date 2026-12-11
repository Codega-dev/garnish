package conformance

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// WithoutExemptions returns a copy of cfg that excuses nothing. It is what the
// hygiene checks measure against: an exemption only earns its keep if removing
// it produces a finding.
func (c Config) WithoutExemptions() Config {
	c.Exemptions = nil
	return c
}

// WithoutOneExemption returns a copy of cfg with a single (rule, key) entry
// removed and everything else intact. Leave-one-out rather than
// remove-everything, because two entries can excuse the same file and dropping
// both at once would credit each with the other's finding.
func (c Config) WithoutOneExemption(rule, key string) Config {
	next := make(map[string][]string, len(c.Exemptions))
	for r, keys := range c.Exemptions {
		if r != rule {
			next[r] = keys
			continue
		}
		kept := make([]string, 0, len(keys))
		for _, k := range keys {
			if k != key {
				kept = append(kept, k)
			}
		}
		next[r] = kept
	}
	c.Exemptions = next
	return c
}

// StaleExemptions reports the exemption entries that no longer earn their keep
// among the rules registered in this package. An exemption is a promise that
// something is broken and excused; when the thing gets fixed, an un-pruned
// entry stops being documentation and becomes a blindfold — it will silently
// swallow the next regression in that file.
//
// Two ways an entry goes stale:
//
//   - the file it names is gone (renamed, deleted, moved out of a scanned root);
//   - removing the entry produces no finding, so the rule now passes and the
//     list is shrink-only in name alone.
//
// This is glimmer's knownBroken discipline (glimmer/tests/scene_sweep_test.go),
// which is checked in both directions, ported to the exemption maps. It covers
// only the rules whose Check lives here; the runtime and catalog-drift entries
// need the live widget catalog, so conformance/runtime checks those.
//
// It is O(exemptions) full rule runs, so it belongs in a test, not in RunAll.
func StaleExemptions(cfg Config) []string {
	var out []string
	for _, rule := range Rules() {
		keys := cfg.Exemptions[rule.Name]
		if len(keys) == 0 {
			continue
		}
		baseline := len(rule.Check(cfg))
		for _, key := range keys {
			if msg := missingPath(cfg, rule.Name, key); msg != "" {
				out = append(out, msg)
				continue
			}
			if len(rule.Check(cfg.WithoutOneExemption(rule.Name, key))) == baseline {
				out = append(out, fmt.Sprintf(
					"%s exempts %q, but the rule no longer fires there — remove the entry (an exemption that "+
						"excuses nothing hides the next regression in that file)", rule.Name, key))
			}
		}
	}
	sort.Strings(out)
	return out
}

// missingPath reports an exemption key that names a file no scanned root holds.
// Keys that are not file paths — child-host-contract's "<pkg dir>#<Type>", the
// runtime rules' widget Names — are left to their own checks.
func missingPath(cfg Config, rule, key string) string {
	if !strings.HasSuffix(key, ".go") || strings.Contains(key, "#") {
		return ""
	}
	for _, root := range cfg.Roots {
		if _, err := os.Stat(filepath.Join(root.RepoRoot, filepath.FromSlash(key))); err == nil {
			return ""
		}
	}
	return fmt.Sprintf("%s exempts %q, which no longer exists under any scanned root — remove the entry", rule, key)
}
