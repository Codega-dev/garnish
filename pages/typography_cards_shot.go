//go:build shots

package pages

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// typographyCardsSection renders one type-scale section. The cards come from
// ThemePage.Build and the install pass seeds and wires them; the section keeps
// the wrap layout and cards Build gave it. In the live page these sections sit
// in a scroll area (unbounded height); a shot must therefore be given ample
// canvas height or the cards measure short and clip.
func typographyCardsSection(sectionID string, install func(core.Widget)) core.Widget {
	tk := theme.Active().Tokens
	root := inputs.NewContainer("typo-cards-shot")
	root.SetVariant(theme.ContainerPlain)
	root.SetLayout(layout.NewVerticalLayout(tk.Space(theme.GapUnitDefault)))

	page := &ThemePage{BaseWidget: core.NewBaseWidget("theme-page")}
	page.Build()
	install(page)

	sec, ok := core.FindByID(page, sectionID).(*core.BaseWidget)
	if !ok || sec == nil {
		panic("typography shot: no section " + sectionID)
	}
	root.AddChild(sec)
	return root
}

// TypographyUICardsShot renders the UI text-style section (Title / Body / Button
// / Caption / Overline / Placeholder / …).
func TypographyUICardsShot() core.Widget {
	return typographyCardsSection("theme-section-textstyle", installTypoCards)
}

// TypographyEditorCardsShot renders the editor text-style section (headings,
// paragraph, and the decorated inline roles Link / Blockquote / Code / Mark /
// Strikethrough).
func TypographyEditorCardsShot() core.Widget {
	return typographyCardsSection("theme-section-editor-textstyle", installEditorTypoCards)
}
