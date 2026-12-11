package conformance

import "regexp"

const ruleStateLayer = "state-layer-opacity"

// stateLayerLiteralCall mirrors glimmer's gate: a call to inputs.WithOpacity
// or inputs.ApplyStateLayer whose final argument is a bare float literal in
// the M3 named-opacity set. Callers must use the named constant instead so a
// theme tweak applies everywhere and the call site reads as what it is.
var stateLayerLiteralCall = regexp.MustCompile(
	`inputs\.(?:WithOpacity|ApplyStateLayer)\([^)]*,\s*(?:0\.08|0\.10|0\.12|0\.16|0\.38)\)`)

// CheckStateLayerOpacity flags bare M3 opacity literals passed to the state-layer
// helpers (CLAUDE.md §5). Use inputs.StateHoverOpacity / StatePressedOpacity /
// StateDraggedOpacity / DisabledContentOpacity / DisabledContainerOpacity.
func CheckStateLayerOpacity(cfg Config) []Finding {
	return lineCheck(cfg, ruleStateLayer, Blocking, func(line string) (string, bool) {
		if stateLayerLiteralCall.MatchString(line) {
			return "state-layer opacity literal in inputs.WithOpacity/ApplyStateLayer — use inputs.StateHoverOpacity / StatePressedOpacity / StateDraggedOpacity / DisabledContentOpacity / DisabledContainerOpacity (CLAUDE.md §5)", true
		}
		return "", false
	})
}
