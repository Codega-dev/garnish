package themeconfig

import (
	"fmt"

	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// Load parses a Go-source theme file, runs glimmer's themes.Build to derive
// the full theme from its tokens, and stamps any per-widget overrides.
//
// A typical caller falls back to themes.Build(theme.Tokens{}) on error so
// startup is never blocked by a malformed theme file.
func Load(path string) (*theme.Theme, error) {
	tokens, overrides, err := Parse(path)
	if err != nil {
		return nil, fmt.Errorf("themeconfig: %w", err)
	}
	t := themes.Build(tokens)
	applyOverrides(t, overrides)
	return t, nil
}
