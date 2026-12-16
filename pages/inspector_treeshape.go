package pages

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// Small inspector helpers shared by the inspector sections and the configure-data dialog.

// inspectorDeleteButton is the standard inspector row-delete affordance: a
// circular icon button with the Material "delete" (trash) glyph. It replaces a
// bare "✕"-label Button — the UI font has no ✕ glyph, so that rendered as a
// tofu box on a filled button. onClick fires on press.
func inspectorDeleteButton(id string, onClick func()) *inputs.Button {
	del := inputs.NewButton(id, "")
	del.SetVariant(theme.ButtonIcon)
	del.SetStartIcon(theme.IconDelete)
	del.SubscribeClicked(func() { onClick() })
	return del
}

// plainBox returns a bare BaseWidget with no chrome (no background, no
// border) — used for the invisible layout wrappers the inspector stacks, so
// nesting doesn't paint a stack of views. (inputs.Container would draw
// themed chrome; that's what made the Columns editor look like nested
// rounded cards.)
func plainBox(id string) *core.BaseWidget {
	return core.NewBaseWidget(id)
}

func entryMap(entries []interface{}, idx int) map[string]interface{} {
	if idx < 0 || idx >= len(entries) {
		return nil
	}
	m, _ := entries[idx].(map[string]interface{})
	return m
}

func entryString(entries []interface{}, idx int, key string) string {
	if e := entryMap(entries, idx); e != nil {
		if s, ok := e[key].(string); ok {
			return s
		}
	}
	return ""
}
