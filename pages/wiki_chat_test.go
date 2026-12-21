package pages

import (
	"context"
	"testing"

	"example.com/garnish/app/chatloop"
	"example.com/garnish/app/chatprofiles"
	"example.com/garnish/cards"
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

// The Wiki page's Ask the wiki sheet holds a Wiki-profile chat in a closed
// Persistent right-hand drawer, and the button sits at the top of the
// sidebar.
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
	chat, ok := core.FindByID(wiki, "wiki-chat").(*cards.ChatTabsPanel)
	if !ok {
		t.Fatalf("wiki-chat = %T, want *cards.ChatTabsPanel", core.FindByID(wiki, "wiki-chat"))
	}
	if got := chat.Profile(); got != chatprofiles.Wiki {
		t.Fatalf("wiki-chat profile = %q, want %q", got, chatprofiles.Wiki)
	}
	side, ok := core.FindByID(wiki, "SidebarScroll").(*inputs.Container)
	if !ok {
		t.Fatalf("SidebarScroll = %T, want *inputs.Container", core.FindByID(wiki, "SidebarScroll"))
	}
	kids := side.Children()
	if len(kids) == 0 || kids[0].ID() != "wiki-ask" {
		t.Fatalf("SidebarScroll first child = %q, want wiki-ask", firstID(kids))
	}
}

func firstID(kids []core.Widget) string {
	if len(kids) == 0 {
		return "<none>"
	}
	return kids[0].ID()
}

// wikiChatCountingStore is a SessionStore that counts ListOpenSessions calls.
type wikiChatCountingStore struct {
	listed int
}

func (s *wikiChatCountingStore) ListSessions(context.Context) ([]chatloop.Session, error) {
	return nil, nil
}

func (s *wikiChatCountingStore) ListOpenSessions(context.Context, string) ([]chatloop.Session, error) {
	s.listed++
	return nil, nil
}

func (s *wikiChatCountingStore) SetSessionOpen(context.Context, string, string, int) error {
	return nil
}

func (s *wikiChatCountingStore) RenameSession(context.Context, string, string) error {
	return nil
}

func (s *wikiChatCountingStore) ArchiveSession(context.Context, string) error {
	return nil
}

// The first open of the sheet scopes the chat to wiki and starts it once;
// closing and reopening it neither re-scopes nor restarts the chat.
func TestWikiAskOpensAndStartsOnce(t *testing.T) {
	theme.SetTheme(themes.Light())
	wiki := unmountAtEnd(t, NewWiki())
	sheet := core.FindByID(wiki, "wiki-chat-sheet").(*inputs.Drawer)
	chat := core.FindByID(wiki, "wiki-chat").(*cards.ChatTabsPanel)
	store := &wikiChatCountingStore{}
	chat.SetSessionStore(store)

	wiki.openWikiChat()
	if !sheet.Open {
		t.Fatal("first openWikiChat left the sheet closed")
	}
	if got := chat.Scope(); got != "wiki" {
		t.Fatalf("scope after first open = %q, want wiki", got)
	}
	if store.listed != 1 {
		t.Fatalf("ListOpenSessions calls after first open = %d, want 1", store.listed)
	}

	wiki.openWikiChat()
	if sheet.Open {
		t.Fatal("second openWikiChat left the sheet open")
	}

	wiki.openWikiChat()
	if !sheet.Open {
		t.Fatal("third openWikiChat left the sheet closed")
	}
	if store.listed != 1 {
		t.Fatalf("ListOpenSessions calls after reopening = %d, want 1", store.listed)
	}
}

// Opening the Wiki page the way the shell does lays out the Ask the wiki
// button and leaves the chat sheet closed.
func TestWikiPageOpensWithAskButton(t *testing.T) {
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
}
