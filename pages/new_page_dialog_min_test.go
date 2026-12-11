package pages

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// The dialog opens with every child at its natural size, scrolling the
// overflow — nothing crushed. Regression: Chat.Measure used to claim the
// whole offered height as its natural size, manufacturing overflow inside
// the dialog's scroll-layout pass that shrinkProportional took out of every
// sibling (the title laid out at 9px against its 18px natural).
func TestNewPageDialogKeepsChildMinimums(t *testing.T) {
	d := newPicker(t)
	modal := newPageModal(d)
	modal.Show(900, 600)
	defer modal.Close()

	// The title renders at its measured natural height, not a shrunk sliver.
	title, ok := core.FindByID(d, "new-page-title").(*inputs.Label)
	if !ok || title == nil {
		t.Fatal("new-page-title not found")
	}
	natural := title.Measure(render.Constraints{MaxW: title.Bounds().W})
	if got := title.Bounds().H; got != natural.H {
		t.Errorf("title H = %d, want natural %d", got, natural.H)
	}

	// The empty embedded chat sits at its floor instead of claiming the body.
	chat, ok := core.FindByID(d, "new-page-chat").(*inputs.Chat)
	if !ok || chat == nil {
		t.Fatal("new-page-chat not found")
	}
	if got, want := chat.Bounds().H, chat.Base().Hints.Min.H; got < want {
		t.Errorf("chat H = %d, want at least the %d floor", got, want)
	}

	// Cards keep at least their minimums (they always did — this pins it).
	for _, id := range []string{"new-page-card-blank", "new-page-card-dashboard"} {
		card, ok := core.FindByID(d, id).(*inputs.Card)
		if !ok || card == nil {
			t.Fatalf("%s not found", id)
		}
		if got, want := card.Bounds().H, card.Base().Hints.Min.H; got < want {
			t.Errorf("%s H = %d, want at least %d", id, got, want)
		}
	}
}
