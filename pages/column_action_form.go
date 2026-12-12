package pages

import (
	"github.com/ricochet2200/glimmer/inputs"
)

// ColumnActionForm is the action column's presentation form (label and
// icon) that openColumnAction shows in its popover; structure declared in
// Build, the column binding done by the caller.
type ColumnActionForm struct {
	*inputs.Container
}

// NewColumnActionForm builds the form and declares its children.
func NewColumnActionForm() *ColumnActionForm {
	f := &ColumnActionForm{Container: inputs.NewContainer("colaction-form")}
	f.Build()
	return f
}
