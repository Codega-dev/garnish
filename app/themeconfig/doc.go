// Package themeconfig loads a garnish theme from a Go source file.
//
// The file lives under configs/themes/ (e.g. configs/themes/mui_dark.go),
// carries a //go:build ignore directive, and is parsed at runtime via
// go/parser — it is never linked into the binary. The file declares
//
//	var Tokens = theme.Tokens{ Primary: color.RGBA{0xd0, 0xbc, 0xff, 0xff}, ... }
//
// and optionally
//
//	var Overrides = map[string]render.Style{ "Button.Hover": {...}, ... }
//
// Load reads the file, builds the theme through glimmer's themes.Build,
// applies any per-widget Style overrides, and returns the assembled theme.
//
// **invariant:** Load returns either a fully-assembled *theme.Theme with
// every derived field populated by themes.Build, or a non-nil error;
// never a partial theme.
package themeconfig
