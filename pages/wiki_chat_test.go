package pages

import (
	"context"
	"testing"

	"example.com/garnish/app/chatprofiles"
	"example.com/garnish/cards"
	"example.com/omni/omnichat"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// ensureWikiChatVariant re-registers the built-in ChatTabsPanel "Wiki"
// variant when an earlier test's project switch removed it from the
// process-global catalog (loadProjectVariants unregisters the previous
// project's variants, which can include the profile variants saved into a
// project's variants file).
func ensureWikiChatVariant(t *testing.T) {
	t.Helper()
	for _, name := range catalog.Variants("ChatTabsPanel") {
		if name == "Wiki" {
			return
		}
	}
	catalog.RegisterVariant(catalog.Variant{
		Base:           "ChatTabsPanel",
		Name:           "Wiki",
		FieldOverrides: []catalog.FieldOverride{{Field: "Profile", Value: chatprofiles.Wiki}},
	})
}

// The Wiki page's Ask the wiki sheet is a closed Persistent right-hand
// drawer, and the chat is built lazily: opening the page makes no chat.
func TestWikiChatSheetHoldsWikiChat(t *testing.T) {
	theme.SetTheme(themes.Light())
	ensureWikiChatVariant(t)
	wiki := unmountAtEnd(t, NewWiki())
	sheet, ok := core.FindByID(wiki, "wiki-chat-sheet").(*inputs.Drawer)
	if !ok {
		t.Fatalf("wiki-chat-sheet = %T, want *inputs.Drawer", core.FindByID(wiki, "wiki-chat-sheet"))
	}
	if sheet.Open {
		t.Fatal("wiki-chat-sheet is open before Ask the wiki is clicked")
	}
	if sheet.Variant() != inputs.DrawerPersistent {
		t.Fatalf("wiki-chat-sheet variant = %v, want Persistent", sheet.Variant())
	}
	if sheet.Anchor != inputs.DrawerRight {
		t.Fatalf("wiki-chat-sheet anchor = %v, want Right", sheet.Anchor)
	}
	if sheet.Size != 420 {
		t.Fatalf("wiki-chat-sheet size = %d, want 420", sheet.Size)
	}
	if got := core.FindByID(wiki, "wiki-chat"); got != nil {
		t.Fatalf("wiki-chat = %v before Ask the wiki is clicked, want no chat yet", got)
	}
	if core.FindByID(wiki, "wiki-ask") == nil {
		t.Fatal("wiki-ask button is missing")
	}
}

// wikiChatCountingStore is the omnichat session store ChatTabsPanel expects,
// counting ListOpen calls.
type wikiChatCountingStore struct {
	listed int
}

func (s *wikiChatCountingStore) List(context.Context) ([]omnichat.Conversation, error) {
	return nil, nil
}

func (s *wikiChatCountingStore) ListOpen(context.Context, string) ([]omnichat.Conversation, error) {
	s.listed++
	return nil, nil
}

func (s *wikiChatCountingStore) SetOpen(context.Context, string, string, int) error {
	return nil
}

func (s *wikiChatCountingStore) Rename(context.Context, string, string) error {
	return nil
}

func (s *wikiChatCountingStore) Archive(context.Context, string) error {
	return nil
}

// The Wiki chat starts once under the "wiki" scope: the first Start restores
// through the omnichat store and opens one tab; a second Start does nothing.
func TestWikiChatStartsOnce(t *testing.T) {
	chat := cards.NewChatTabsPanel("wiki-chat")
	chat.SetProfile(chatprofiles.Wiki)
	chat.SetScope("wiki")
	store := &wikiChatCountingStore{}
	chat.SetSessionStore(store)

	chat.Start()
	if got := chat.Profile(); got != chatprofiles.Wiki {
		t.Fatalf("wiki-chat profile = %q, want %q", got, chatprofiles.Wiki)
	}
	if got := chat.Scope(); got != "wiki" {
		t.Fatalf("wiki-chat scope = %q, want wiki", got)
	}
	if store.listed != 1 {
		t.Fatalf("ListOpen calls after first Start = %d, want 1", store.listed)
	}
	if got := len(chat.Panels()); got != 1 {
		t.Fatalf("panels after first Start = %d, want 1", got)
	}

	chat.Start()
	if store.listed != 1 {
		t.Fatalf("ListOpen calls after second Start = %d, want 1", store.listed)
	}
	if got := len(chat.Panels()); got != 1 {
		t.Fatalf("panels after second Start = %d, want 1", got)
	}
}

// Opening the Wiki page the way the shell does lays out the Ask the wiki
// button and leaves the chat sheet closed, with no chat built yet.
//
// Under -short a standalone NewWiki lays the same sheet out without a full
// shell, so the -short shell budget holds.
func TestWikiPageOpensWithAskButton(t *testing.T) {
	if testing.Short() {
		// A wired wiki page alone in a window, as wikiRig builds it: the
		// ask button is laid out once the front page loads, with no full
		// shell, so the -short shell budget holds.
		r := newWikiRig(t, nil)
		page := core.Widget(r.Wiki)
		ask, ok := core.FindByID(page, "wiki-ask").(*inputs.Button)
		if !ok {
			t.Fatalf("wiki-ask = %T, want *inputs.Button", core.FindByID(page, "wiki-ask"))
		}
		if b := ask.Bounds(); b.W == 0 || b.H == 0 {
			t.Fatalf("wiki-ask laid-out rect = %+v, want non-empty", b)
		}
		sheet, ok := core.FindByID(page, "wiki-chat-sheet").(*inputs.Drawer)
		if !ok {
			t.Fatalf("wiki-chat-sheet = %T, want *inputs.Drawer", core.FindByID(page, "wiki-chat-sheet"))
		}
		if sheet.Open {
			t.Fatal("wiki-chat-sheet is open when the Wiki page first opens")
		}
		if got := core.FindByID(page, "wiki-chat"); got != nil {
			t.Fatalf("wiki-chat = %v when the Wiki page first opens, want no chat yet", got)
		}
		return
	}
	_, page, _ := openPage(t, "wiki")
	ask, ok := core.FindByID(page, "wiki-ask").(*inputs.Button)
	if !ok {
		t.Fatalf("wiki-ask = %T, want *inputs.Button", core.FindByID(page, "wiki-ask"))
	}
	if b := ask.Bounds(); b.W == 0 || b.H == 0 {
		t.Fatalf("wiki-ask laid-out rect = %+v, want non-empty", b)
	}
	sheet, ok := core.FindByID(page, "wiki-chat-sheet").(*inputs.Drawer)
	if !ok {
		t.Fatalf("wiki-chat-sheet = %T, want *inputs.Drawer", core.FindByID(page, "wiki-chat-sheet"))
	}
	if sheet.Open {
		t.Fatal("wiki-chat-sheet is open when the Wiki page first opens")
	}
	if got := core.FindByID(page, "wiki-chat"); got != nil {
		t.Fatalf("wiki-chat = %v when the Wiki page first opens, want no chat yet", got)
	}
}
