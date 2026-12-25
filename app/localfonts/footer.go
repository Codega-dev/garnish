package localfonts

import "github.com/ricochet2200/glimmer/inputs"

// BindFooter runs fn whenever the picker's footer action is activated.
// The pickers it serves are attached at runtime (the Files toolbar builds
// one per editor), so no designer wire can target them; the subscription
// lives here, outside the designer-visible page files.
func BindFooter(fp *inputs.FontPicker, fn func()) {
	fp.SubscribeFooterAction(fn)
}
