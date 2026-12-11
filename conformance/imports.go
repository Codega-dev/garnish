package conformance

import "strings"

const ruleLeakyImport = "leaky-import"

// consumerModulePrefixes are downstream consumers that glimmer (Framework tier)
// must never import. The no-leaky-abstractions rule is what forces this whole
// package to live in garnish rather than glimmer.
var consumerModulePrefixes = []string{"example.com/garnish"}

// CheckLeakyImports flags a Framework-tier (glimmer) file importing a downstream
// consumer package. Consumer-tier files are not checked — garnish importing
// garnish is normal.
func CheckLeakyImports(cfg Config) []Finding {
	return walkFiles(cfg, func(cfg Config, f parsedFile) []Finding {
		if f.Tier != Framework || cfg.exempt(ruleLeakyImport, f.Key) {
			return nil
		}
		var out []Finding
		for _, imp := range f.AST.Imports {
			p := strings.Trim(imp.Path.Value, `"`)
			for _, pre := range consumerModulePrefixes {
				if p == pre || strings.HasPrefix(p, pre+"/") {
					out = append(out, Finding{
						File: f.Abs, Line: f.line(imp.Pos()), Rule: ruleLeakyImport, Severity: Blocking,
						Message: "glimmer (framework) must not import a downstream consumer: " + p + " (no leaky abstractions)",
					})
				}
			}
		}
		return out
	})
}
