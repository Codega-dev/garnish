// Edit this file visually:
//
//	GARNISH_OPEN=wikipage/guide_pane.glimmer.go go run ./cmd/garnish
package wikipage

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (guidePane *GuidePane) Build() {
	guidePane.SetLayout(layout.NewVerticalLayout(0))
	guidePane.SetStretch(1, 1)
	bar := inputs.NewContainer(guidePane.ID() + "-bar")
	catalog.ApplyVariant(bar, "Container", "Plain")
	bar.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	bar.SetLayoutCrossAlign(core.AlignCenter)
	bar.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(theme.InsetUnitSm), Top: theme.Active().Tokens.Space(theme.GapUnitTight), Right: theme.Active().Tokens.Space(theme.InsetUnitSm), Bottom: theme.Active().Tokens.Space(theme.GapUnitTight)}})
	bar.SetStretch(1, 0)
	section := inputs.NewButton(guidePane.ID()+"-section", "Section")
	catalog.ApplyVariant(section, "Button", "Text")
	section.SetIconName("add")
	bar.AddChild(section)
	pages := inputs.NewButton(guidePane.ID()+"-pages", "Pages")
	catalog.ApplyVariant(pages, "Button", "Text")
	pages.SetIconName("note_add")
	bar.AddChild(pages)
	up := inputs.NewButton(guidePane.ID()+"-up", "")
	catalog.ApplyVariant(up, "Button", "Icon")
	up.SetIconName("arrow_upward")
	up.SetTooltip("Move up")
	bar.AddChild(up)
	down := inputs.NewButton(guidePane.ID()+"-down", "")
	catalog.ApplyVariant(down, "Button", "Icon")
	down.SetIconName("arrow_downward")
	down.SetTooltip("Move down")
	bar.AddChild(down)
	outdent := inputs.NewButton(guidePane.ID()+"-outdent", "")
	catalog.ApplyVariant(outdent, "Button", "Icon")
	outdent.SetIconName("arrow_back")
	outdent.SetTooltip("Move out of its section")
	bar.AddChild(outdent)
	indent := inputs.NewButton(guidePane.ID()+"-indent", "")
	catalog.ApplyVariant(indent, "Button", "Icon")
	indent.SetIconName("arrow_forward")
	indent.SetTooltip("Move into the section above")
	bar.AddChild(indent)
	intro := inputs.NewButton(guidePane.ID()+"-intro", "")
	catalog.ApplyVariant(intro, "Button", "Icon")
	intro.SetIconName("star")
	intro.SetTooltip("Make it the page of its section")
	bar.AddChild(intro)
	remove := inputs.NewButton(guidePane.ID()+"-remove", "")
	catalog.ApplyVariant(remove, "Button", "Icon")
	remove.SetIconName("delete")
	remove.SetTooltip("Take it out of the guide")
	bar.AddChild(remove)
	more := inputs.NewButton(guidePane.ID()+"-more", "")
	catalog.ApplyVariant(more, "Button", "Icon")
	more.SetIconName("more_vert")
	more.SetTooltip("What can be done with the row")
	bar.AddChild(more)
	spacer := inputs.NewSpacer(guidePane.ID() + "-spacer")
	bar.AddChild(spacer)
	undo := inputs.NewButton(guidePane.ID()+"-undo", "")
	catalog.ApplyVariant(undo, "Button", "Icon")
	undo.SetIconName("undo")
	undo.SetTooltip("Undo")
	bar.AddChild(undo)
	redo := inputs.NewButton(guidePane.ID()+"-redo", "")
	catalog.ApplyVariant(redo, "Button", "Icon")
	redo.SetIconName("redo")
	redo.SetTooltip("Redo")
	bar.AddChild(redo)
	settings := inputs.NewButton(guidePane.ID()+"-settings", "")
	catalog.ApplyVariant(settings, "Button", "Icon")
	settings.SetIconName("settings")
	settings.SetTooltip("Guide settings")
	bar.AddChild(settings)
	mode := inputs.NewButton(guidePane.ID()+"-mode", "Edit as text")
	catalog.ApplyVariant(mode, "Button", "Text")
	bar.AddChild(mode)
	save := inputs.NewButton(guidePane.ID()+"-save", "")
	catalog.ApplyVariant(save, "Button", "Icon")
	save.SetIconName("save")
	save.SetTooltip("Save")
	bar.AddChild(save)
	guidePane.AddChild(bar)
	rule := inputs.NewSeparator(guidePane.ID() + "-rule")
	guidePane.AddChild(rule)
	problems := inputs.NewContainer(guidePane.ID() + "-problems")
	catalog.ApplyVariant(problems, "Container", "Plain")
	problems.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	problems.SetLayoutCrossAlign(core.AlignCenter)
	problems.SetVisible(false)
	problems.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(theme.InsetUnitMd), Top: theme.Active().Tokens.Space(theme.InsetUnitSm), Right: theme.Active().Tokens.Space(theme.InsetUnitMd), Bottom: theme.Active().Tokens.Space(theme.InsetUnitSm)}})
	problems.SetStretch(1, 0)
	problems_text := inputs.NewNotice(guidePane.ID()+"-problems-text", "")
	problems_text.SetStretch(1, 0)
	problems.AddChild(problems_text)
	problems_show := inputs.NewButton(guidePane.ID()+"-problems-show", "Show first")
	catalog.ApplyVariant(problems_show, "Button", "Text")
	problems.AddChild(problems_show)
	guidePane.AddChild(problems)
	tree := inputs.NewTree(guidePane.ID() + "-tree")
	tree.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Name", Field: "name", Editor: inputs.CellEditor{Kind: inputs.EditText}}, inputs.TreeColumn{Title: "Folder", Width: 160, Field: "folder"}, inputs.TreeColumn{Title: "State", Width: 180, Field: "state", ValueStyle: inputs.ValueStyleChip, ValueIcons: []inputs.ValueIcon{inputs.ValueIcon{Value: "Not found", Icon: "", Tone: inputs.ToneError}, inputs.ValueIcon{Value: "Extra section page", Icon: "", Tone: inputs.ToneWarning}, inputs.ValueIcon{Value: "Guide", Icon: ""}}}})
	tree.SuppressHeader = true
	tree.CellTruncate = inputs.TruncateEllipsis
	tree.HideRoot = true
	tree.OverflowY = inputs.OverflowAuto
	tree.MinimalChrome = true
	tree.EmptyIcon = "menu_book"
	tree.EmptyTitle = "Nothing is in this guide yet"
	tree.EmptyHint = "Add a section, and pages to it. Pages can also be dragged here from the list."
	tree.RowReorder = inputs.RowReorderHierarchical
	tree.RowDragAlways = true
	tree.SetStretch(1, 1)
	guidePane.AddChild(tree)
	doc := editors.NewEditor(guidePane.ID()+"-doc", nil)
	doc.SetVisible(false)
	doc.SetStretch(1, 1)
	guidePane.AddChild(doc)

	// Wires
	section.SubscribeClicked(func() { guidePane.addSection() })
	pages.SubscribeClicked(func() { guidePane.addPages() })
	up.SubscribeClicked(func() { guidePane.up() })
	down.SubscribeClicked(func() { guidePane.down() })
	outdent.SubscribeClicked(func() { guidePane.outdent() })
	indent.SubscribeClicked(func() { guidePane.indent() })
	intro.SubscribeClicked(func() { guidePane.toggleIntro() })
	remove.SubscribeClicked(func() { guidePane.remove() })
	more.SubscribeClicked(func() { guidePane.rowMenu() })
	undo.SubscribeClicked(func() { guidePane.undo() })
	redo.SubscribeClicked(func() { guidePane.redo() })
	settings.SubscribeClicked(func() { guidePane.settings() })
	mode.SubscribeClicked(func() { guidePane.toggleText() })
	save.SubscribeClicked(func() { guidePane.save() })
	doc.SubscribeChanged(func(_ string) { guidePane.textChanged() })
	problems_show.SubscribeClicked(func() { guidePane.showProblem() })
	tree.SubscribeSelectionChanged(func(_ *inputs.TreeNode) { guidePane.sync() })
	tree.SubscribeActivated(func(v inputs.RowActivated) { guidePane.open(v.Node) })
	tree.SubscribeNodeToggle(func(_ inputs.NodeToggleEvent) { guidePane.folded() })
	tree.SubscribeRowDrop(func(v *inputs.RowDropEvent) { guidePane.dropped(v) })
	tree.SubscribeDesignerRowMoved(func(v inputs.DesignerRowMovedEvent) { guidePane.moved(v) })
	tree.SubscribeDesignerCellEdited(func(v inputs.DesignerCellEditedEvent) { guidePane.renamed(v) })
	tree.SubscribeDesignerRowMenu(func(v inputs.DesignerRowMenuEvent) { guidePane.rightClicked(v) })
}
