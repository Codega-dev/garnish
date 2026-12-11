// Package icons re-exports the IconSet abstraction from glimmer so garnish
// call sites that import "example.com/garnish/pkg/icons" continue to compile
// without changes. All icon logic now lives in glimmer/icons.
package icons

import gicons "github.com/ricochet2200/glimmer/icons"

// IconSet and Set are type aliases for the glimmer definitions. Existing
// garnish code that holds an icons.IconSet or *icons.Set value continues
// to work because aliases share the same underlying type.
type (
	IconSet = gicons.IconSet
	Set     = gicons.Set
)
