package chatloop

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// onlySource presents a tool source narrowed to the names its patterns
// match.
type onlySource struct {
	src      ToolSource
	patterns []string
}

// Only presents src with the tools whose names match one of patterns.
// A pattern is an exact tool name, or a prefix ending in "*".
//
// Tools lists only matching tools. Call on a name that does not match
// returns an error result, the same wording the loop uses for a name
// outside the tool list, and never reaches src. No patterns means no
// tools.
func Only(src ToolSource, patterns ...string) ToolSource {
	return &onlySource{src: src, patterns: append([]string(nil), patterns...)}
}

// matches reports whether name matches one of the patterns.
func (o *onlySource) matches(name string) bool {
	for _, p := range o.patterns {
		if prefix, ok := strings.CutSuffix(p, "*"); ok {
			if strings.HasPrefix(name, prefix) {
				return true
			}
			continue
		}
		if name == p {
			return true
		}
	}
	return false
}

// Tools implements ToolSource.
func (o *onlySource) Tools(ctx context.Context) []Tool {
	if o.src == nil || len(o.patterns) == 0 {
		return nil
	}
	var out []Tool
	for _, t := range o.src.Tools(ctx) {
		if o.matches(t.Name) {
			out = append(out, t)
		}
	}
	return out
}

// Call implements ToolSource.
func (o *onlySource) Call(ctx context.Context, name string, args json.RawMessage) (string, bool, error) {
	if o.src == nil || !o.matches(name) {
		return fmt.Sprintf("unknown tool %q: it is not in this session's tool list", name), true, nil
	}
	return o.src.Call(ctx, name, args)
}
