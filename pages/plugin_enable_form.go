package pages

import (
	"github.com/ricochet2200/glimmer/inputs"
)

// PluginEnableForm is the declared body of the enable-for-a-group dialog:
// the plugin's role-templates line, the group picker, and an error notice
// for a refused enable. The variability rides the arguments: enableForm
// fills it per open (options, sole-group selection, the notice's body).
type PluginEnableForm struct {
	*inputs.Container
}

// NewPluginEnableForm builds the dialog body and declares its children.
func NewPluginEnableForm() *PluginEnableForm {
	f := &PluginEnableForm{Container: inputs.NewContainer("plugin-enable-body")}
	f.Build()
	return f
}
