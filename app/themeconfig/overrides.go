package themeconfig

import (
	"strconv"
	"strings"

	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// applyOverrides stamps each override onto the matching *render.Style
// pointer inside t. An override whose path no longer resolves (e.g.
// because the Theme struct was renamed) is silently dropped so an isolated
// schema drift doesn't invalidate the rest of the theme.
func applyOverrides(t *theme.Theme, overrides []StyleOverride) {
	for _, ov := range overrides {
		if ov.Style == nil {
			continue
		}
		ptr, ok := resolveStylePtr(t, ov.Path)
		if !ok {
			continue
		}
		clone := *ov.Style
		// Deep-copy pointer fields so the override and the live theme don't
		// share *color.RGBA / *render.Gradient allocations.
		if clone.BackgroundColor != nil {
			c := *clone.BackgroundColor
			clone.BackgroundColor = &c
		}
		if clone.TextColor != nil {
			c := *clone.TextColor
			clone.TextColor = &c
		}
		if clone.BorderColor != nil {
			c := *clone.BorderColor
			clone.BorderColor = &c
		}
		if clone.BackgroundGradient != nil {
			g := *clone.BackgroundGradient
			clone.BackgroundGradient = &g
		}
		*ptr = &clone
	}
}

// stylePathSegment is one dotted-path part: a field name and an optional
// array index (-1 when absent). The generated resolver consumes these.
type stylePathSegment struct {
	name  string
	index int
}

// parseStylePath splits a dotted path into segments, each a field name with an
// optional [N] array index (-1 when absent).
func parseStylePath(path string) ([]stylePathSegment, bool) {
	parts := strings.Split(path, ".")
	segs := make([]stylePathSegment, len(parts))
	for i, part := range parts {
		name := part
		idx := -1
		if open := strings.Index(part, "["); open >= 0 {
			name = part[:open]
			closeBracket := strings.Index(part, "]")
			if closeBracket < 0 {
				return nil, false
			}
			n, err := strconv.Atoi(part[open+1 : closeBracket])
			if err != nil {
				return nil, false
			}
			idx = n
		}
		segs[i] = stylePathSegment{name: name, index: idx}
	}
	return segs, true
}

// resolveStylePtr walks the dotted path through t and returns the address
// of the *render.Style field at the leaf. Supports "Field[N]" array
// indexing (used for ButtonVariants). Resolution runs through the generated
// per-struct walker; unknown or non-style paths report false.
func resolveStylePtr(t *theme.Theme, path string) (**render.Style, bool) {
	if t == nil {
		return nil, false
	}
	segs, ok := parseStylePath(path)
	if !ok {
		return nil, false
	}
	return resolveThemeStylePtr(t, segs)
}
