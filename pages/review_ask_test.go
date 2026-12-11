package pages

import (
	"strings"
	"testing"

	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// The inline Ask chat wraps long questions: typing past the composer width
// reflows the input and grows the composer instead of running past the field
// edge, where the paint layer clips it invisible. The wrap engine lives in
// glimmer's TextInput; this pins the Review ↔ Chat integration — the chat
// the page wires must actually reflow when typed into.
func TestReviewAskChat_WrapsLongQuestion(t *testing.T) {
	prev := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prev) })

	r := NewModels()
	r.wireTabs()
	r.setView(modelsViewReview)
	r.wireAskChat()
	in, ok := core.FindByID(r, "review-chat.composer.input").(*inputs.TextInput)
	if !ok {
		t.Fatal("ask chat composer input not found under review-chat.composer.input")
	}
	r.Layout(render.Rect{X: 0, Y: 0, W: 1000, H: 700})
	h0 := in.Bounds().H
	if h0 <= 0 {
		t.Fatalf("composer input laid out at height %d", h0)
	}
	in.SetText(strings.Repeat("word ", 100))
	if h1 := in.Bounds().H; h1 <= h0 {
		t.Errorf("composer input height %d after a 500-char line, want growth past %d (wrap, don't clip)", h1, h0)
	}
	// Clearing after a send shrinks it back instead of sticking tall.
	in.SetText("")
	if h2 := in.Bounds().H; h2 != h0 {
		t.Errorf("composer input height %d after clear, want shrink back to %d", h2, h0)
	}
}

// TestWireAskChatBindsTheDeclaredChat pins that wireAskChat binds the Ask
// service to the review card's declared chat: wiring twice must not stamp a
// second review-chat, and the reachable review-chat is the card's Chat().
func TestWireAskChatBindsTheDeclaredChat(t *testing.T) {
	r := NewModels()
	r.wireAskChat()
	r.wireAskChat()

	panel, ok := core.FindByID(r, "review-card").(*cards.ReviewPanel)
	if !ok || panel == nil {
		t.Fatal("review-card panel not found")
	}
	declared := panel.Chat()
	if declared == nil {
		t.Fatal("review card declares no chat")
	}

	var count int
	var walk func(w core.Widget)
	walk = func(w core.Widget) {
		if w == nil {
			return
		}
		if w.ID() == "review-chat" {
			count++
		}
		if ac, ok := w.(core.AllChildrenOwner); ok {
			for _, c := range ac.AllChildren() {
				walk(c)
			}
			return
		}
		for _, c := range w.Children() {
			walk(c)
		}
	}
	walk(r)
	if count != 1 {
		t.Fatalf("review-chat reachable %d times, want exactly 1", count)
	}

	found, ok := core.FindByID(r, "review-chat").(*inputs.Chat)
	if !ok || found == nil {
		t.Fatal("review-chat not found as *inputs.Chat")
	}
	if found != declared {
		t.Errorf("review-chat is %p, want the card's declared chat %p", found, declared)
	}
}
