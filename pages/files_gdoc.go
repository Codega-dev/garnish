package pages

import (
	"fmt"

	"example.com/garnish/app/widgetembed"
	"example.com/garnish/docpage"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/theme"
)

// openGlimmerDocTab is the docpage.Opener for .gdoc files. It stays here
// because a GlimmerDoc embeds any catalog widget (app/widgetembed), which only
// the designer can build.
func openGlimmerDocTab(p *docpage.Page, id, path, src string) (core.Widget, *editors.Editor) {
	onLoad, prefetch := p.ImageLoader(path)
	fl := editors.NewGlimmerDocFlavor()
	fl.OnLoadImage = onLoad
	fl.StrikeCompletedTasks = true
	// "widget" kind materialises any catalog widget from
	// attrs[typeName,props]. Hosts seed attrs via
	// fl.SeedEmbedAttrs(id, ...) before Parse so the sentinel
	// `{{widget:id}}` resolves to the right widget. V1 has no
	// source-format round-trip for widget attrs — persistence is
	// host-managed.
	fl.EmbedRegistry["widget"] = func(id string, attrs map[string]any) editors.EmbedRenderer {
		return widgetembed.New(id, attrs)
	}
	pane := docpage.NewEditorTabPane(id)
	ed := pane.Editor()
	ed.SetFlavor(fl)
	ed.Reload(src)
	tb := pane.Toolbar()
	p.Adopt(path, ed, tb)
	docpage.WireImagePaste(ed)
	prefetch(ed, src)
	// GlimmerDoc tabs get the formatting toolbar plus an Insert-Widget
	// affordance (drops a live widget into the document) — the
	// widget-authoring experience the old EditorPage carried. Each
	// tab keeps its own widget counter via the closure, so ids stay
	// unique per document.
	seq := 0
	tb.PrefixCommands = []editors.Command{
		{Label: "Insert Widget", Icon: theme.IconAdd, Apply: func(e *editors.Editor) {
			seq++
			insertButtonEmbed(e, fl, seq)
		}},
	}
	tb.Refresh()
	return pane, ed
}

// insertButtonEmbed seeds attrs for a fresh Button widget, inserts the
// matching {{widget:id}} sentinel at the caret, and expands sentinels in
// place so the embed materialises immediately. Carried over from the
// retired standalone EditorPage. The post-insert ExpandSentinels mutates
// the block's children directly (fine for v1: the embed needn't undo
// independently of the sentinel text), so the caret is reset to the doc
// start rather than left on a destroyed leaf.
func insertButtonEmbed(ed *editors.Editor, fl *editors.GlimmerDocFlavor, seq int) {
	if ed == nil || fl == nil {
		return
	}
	wid := fmt.Sprintf("widget-%d", seq)
	fl.SeedEmbedAttrs(wid, map[string]any{
		widgetembed.AttrTypeName: "*inputs.Button",
		widgetembed.AttrProps:    map[string]any{"text": "Button"},
	})
	ed.InsertText(ed.Selection.Focus, "{{widget:"+wid+"}}")
	fl.ExpandSentinels(ed.Doc)
	first := editors.FirstPosition(ed.Doc)
	ed.Selection = editors.Range{Anchor: first, Focus: first}
	ed.Repaint()
}
