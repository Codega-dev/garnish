package themeconfig

import (
	"reflect"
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

// resolveStylePtr walks the dotted path through t and returns the address
// of the *render.Style field at the leaf. Supports "Field[N]" array
// indexing (used for ButtonVariants).
func resolveStylePtr(t *theme.Theme, path string) (**render.Style, bool) {
	v := reflect.ValueOf(t).Elem()
	for _, part := range strings.Split(path, ".") {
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
		v = v.FieldByName(name)
		if !v.IsValid() {
			return nil, false
		}
		if idx >= 0 {
			if v.Kind() != reflect.Array || idx < 0 || idx >= v.Len() {
				return nil, false
			}
			v = v.Index(idx)
		}
	}
	if v.Kind() != reflect.Ptr || v.Type().Elem() != reflect.TypeOf(render.Style{}) {
		return nil, false
	}
	if !v.CanAddr() {
		return nil, false
	}
	return v.Addr().Interface().(**render.Style), true
}
