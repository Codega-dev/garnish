// Package widgets holds garnish's painting widgets: Canvas (the designer
// surface itself, with its own Draw) and ColorRamp (the colour-family ramp
// with its own Draw). Every other designer surface lives in cards/ as pure
// composition.
//
// The reactive cell generated model files use lives in the top-level field
// package; widgets.Field is a generic alias kept so already-generated
// projects keep compiling. Corner radii for chrome that has not moved to
// glimmer's ShapeRole system live here as private constants (radius.go),
// mirroring the transitional values in glimmer/themes/build.go.
//
// **invariant:** widgets may import cards and app/nodeops; cards never
// imports widgets, so the composition layer stays cycle-free.
package widgets
