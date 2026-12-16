package pages

import (
	"github.com/ricochet2200/glimmer/inputs"

	"github.com/ricochet2200/glimmer/catalog"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (dropHalo *dropHalo) Build() {
	_content := inputs.NewContainer(dropHalo.ID() + ".content")
	catalog.ApplyVariant(_content, "Container", "Plain")
	_content_empty := inputs.NewEmptyState(dropHalo.ID() + ".content.empty")
	_content_empty.SetTitle("No badges")
	_content.AddChild(_content_empty)
	dropHalo.AddChild(_content)
}
