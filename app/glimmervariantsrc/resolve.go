// Package glimmervariantsrc writes edits made to glimmer's BUILT-IN variants in
// the garnish Variants editor back into glimmer's canonical Go source, rewriting
// the registration literals in place (go/ast edit + go/format).
//
// It is used only under cards.DevEditGlimmerVariants — a development machine
// with a glimmer source checkout on disk. A shipped garnish has the flag off and
// never calls in here.
//
// A built-in variant's whole state — field overrides (style is field overrides
// now) + inspector allow-list — is written to the per-package variants_builtin.go
// registration (structural.go). The rewriter is a pure function over source text
// (RewriteStructural) so it unit-tests against fixtures; the Write* wrapper adds
// on-disk resolution + read/format/write.
package glimmervariantsrc

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
)

// glimmerModulePath is the module path garnish's go.mod replaces with the local
// ../glimmer checkout; `go list -m` resolves it to that directory.
const glimmerModulePath = "github.com/ricochet2200/glimmer"

var (
	rootOnce sync.Once
	rootDir  string
	rootErr  error
)

// glimmerRoot returns the on-disk directory of the glimmer module, resolved once
// via `go list -m` and cached. It relies on a dev environment: `go` on PATH and a
// working directory inside the garnish module (the designer runs from source in
// dev). Any failure is returned so the caller degrades gracefully rather than
// crashing the editor.
func glimmerRoot() (string, error) {
	rootOnce.Do(func() {
		out, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", glimmerModulePath).Output()
		if err != nil {
			rootErr = fmt.Errorf("glimmervariantsrc: locate %s: %w", glimmerModulePath, err)
			return
		}
		dir := strings.TrimSpace(string(out))
		if dir == "" {
			rootErr = fmt.Errorf("glimmervariantsrc: %s resolved to an empty dir", glimmerModulePath)
			return
		}
		rootDir = dir
	})
	return rootDir, rootErr
}

// GlimmerRoot returns the on-disk directory of the glimmer module (cached),
// forward-slashed. It is the exported handle a dev-mode file explorer overlays as
// a browsable/editable subtree. Returns an error in a non-dev environment where
// the module can't be located.
func GlimmerRoot() (string, error) {
	root, err := glimmerRoot()
	if err != nil {
		return "", err
	}
	return filepath.ToSlash(root), nil
}

// variantSrcRel maps a base widget Name to the glimmer source file (relative to
// the module root) whose init registers that base's built-in variants. Bases
// absent here have no editable built-in registration this package handles.
var variantSrcRel = map[string]string{
	// inputs/variants_builtin.go
	"Button":      "inputs/variants_builtin.go",
	"Checkbox":    "inputs/variants_builtin.go",
	"Chip":        "inputs/variants_builtin.go",
	"TextInput":   "inputs/variants_builtin.go",
	"ButtonGroup": "inputs/variants_builtin.go",
	"ComboBox":    "inputs/variants_builtin.go",
	"NumberInput": "inputs/variants_builtin.go",
	"RadioButton": "inputs/variants_builtin.go",
	"Tree":        "inputs/variants_builtin.go",
	// inputs/ruleeditor_catalog.go — the RuleEditor densities register
	// alongside the widget (a full catalog.Variant literal inside the
	// densities slice, which the rewriter regenerates in place).
	"RuleEditor": "inputs/ruleeditor_catalog.go",
	// inputs/variants_builtin_display.go (display widgets folded into inputs)
	"Badge":     "inputs/variants_builtin_display.go",
	"Avatar":    "inputs/variants_builtin_display.go",
	"Skeleton":  "inputs/variants_builtin_display.go",
	"Separator": "inputs/variants_builtin_display.go",
	// inputs/variants_builtin_containers.go (containers folded into inputs)
	"Container": "inputs/variants_builtin_containers.go",
	"TabView":   "inputs/variants_builtin_containers.go",
	"Drawer":    "inputs/variants_builtin_containers.go",
}

// structuralPath returns the absolute path of base's variants_builtin.go, or an
// error when the base has no handled registration file.
func structuralPath(base string) (string, error) {
	rel, ok := variantSrcRel[base]
	if !ok {
		return "", fmt.Errorf("glimmervariantsrc: no source file known for base %q", base)
	}
	root, err := glimmerRoot()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, filepath.FromSlash(rel)), nil
}
