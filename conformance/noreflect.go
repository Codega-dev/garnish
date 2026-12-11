package conformance

import "strings"

const ruleNoReflect = "no-runtime-reflect"

// CheckNoRuntimeReflect flags a Framework-tier (glimmer) file that imports
// "reflect". glimmer runs in the browser as standard Go for js/wasm, where
// a reflective method lookup defeats the linker's dead-method removal, so
// framework APIs use typed closures or codegen, not runtime reflection. An
// import implies use (an unused import would not compile), so flagging the
// import is sufficient — and a mere mention of the word in a doc comment is
// correctly ignored because it carries no import. Consumer-tier (garnish,
// desktop) is exempt: it is not the wasm target.
func CheckNoRuntimeReflect(cfg Config) []Finding {
	return walkFiles(cfg, func(cfg Config, f parsedFile) []Finding {
		if f.Tier != Framework || cfg.exempt(ruleNoReflect, f.Key) {
			return nil
		}
		var out []Finding
		for _, imp := range f.AST.Imports {
			if strings.Trim(imp.Path.Value, `"`) == "reflect" {
				out = append(out, Finding{
					File: f.Abs, Line: f.line(imp.Pos()), Rule: ruleNoReflect, Severity: Blocking,
					Message: "glimmer runs in the browser as standard Go for js/wasm, where a reflective method lookup defeats the linker's dead-method removal — avoid runtime reflect; use typed closures or codegen",
				})
			}
		}
		return out
	})
}
