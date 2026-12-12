package pages

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
)

// ColumnFuncForm is the computed column's function form (function picker,
// argument box, note) that openColumnFunc shows in its popover; structure
// declared in Build, binding done by the caller.
type ColumnFuncForm struct {
	*inputs.Container

	// FnOpts owns the function picker's option list as a data source, bound
	// from construction so the live page sweep sees a bound combo.
	FnOpts *data.Strings
}

// NewColumnFuncForm builds the form and declares its children.
func NewColumnFuncForm() *ColumnFuncForm {
	f := &ColumnFuncForm{Container: inputs.NewContainer("colfunc-form"), FnOpts: data.NewStrings()}
	f.Build()
	if cb, _ := core.FindByID(f, "colfunc-fn").(*inputs.ComboBox); cb != nil {
		cb.SetSource(f.FnOpts)
	}
	// Resolve the args container so the sibling .go records it as wired.
	_ = core.FindByID(f, "colfunc-args")
	return f
}
