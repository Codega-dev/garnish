//go:build shots

package pages

import (
	"testing"

	garnishcards "example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

func TestTypographyCardsShotsShowEveryCard(t *testing.T) {
	render.SetUIScale(1.0)

	ui := TypographyUICardsShot()
	for _, v := range uiTextStyleCatalog() {
		id := "theme-font-" + v.name
		card, ok := core.FindByID(ui, id).(*garnishcards.FontCard)
		if !ok {
			t.Errorf("UI shot missing FontCard %s", id)
			continue
		}
		in, ok := core.FindByID(card, "line-spacing").(*inputs.NumberInput)
		if !ok {
			t.Errorf("%s declares no line-spacing input", id)
			continue
		}
		want := card.Archetype() == garnishcards.FontArchetypeText
		if in.IsVisible() != want {
			t.Errorf("%s line-spacing visible = %v, want %v", id, in.IsVisible(), want)
		}
	}

	ed := TypographyEditorCardsShot()
	for _, v := range editorTextStyleCatalog() {
		id := "theme-font-editor-" + v.name
		if _, ok := core.FindByID(ed, id).(*garnishcards.FontCard); !ok {
			t.Errorf("editor shot missing FontCard %s", id)
		}
	}
}
