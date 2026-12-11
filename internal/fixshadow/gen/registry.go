//go:build !fixshadow

// Package gen links one pre-fix copy of a widget package per queued fix, so the
// review card can show the old widget beside the new one without a rebuild.
//
// This file is the empty case, and the only one in version control. The real
// registry (registry_gen.go) and the copied packages beside it are written by
// app/fixshadow at sync time, git-ignored, and compiled only under the
// `fixshadow` build tag — which the supervisor passes and nothing else does. So
// an ordinary build links this file, sees no shadows, and the review card falls
// back to comparing by rebuild.
package gen

import "github.com/ricochet2200/glimmer/core"

// Before maps a bug id to a constructor for that widget as it was BEFORE the
// fix. Empty in any build that did not just generate shadows.
var Before = map[string]func(id string) core.Widget{}
