package pages

import (
	"context"
	"example.com/garnish/internal/testwait"
	"testing"
	"time"

	"example.com/garnish/app/chatloop"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
)

// chatTabFakeStore is the in-memory chatloop.SessionStore a ChatTabsPanel
// test sets before Start so the tab restore runs synchronously on an empty
// scope: exactly one unkeyed New chat tab, no server.
type chatTabFakeStore struct{}

func (chatTabFakeStore) ListSessions(context.Context) ([]chatloop.Session, error) {
	return nil, nil
}

func (chatTabFakeStore) ListOpenSessions(context.Context, string) ([]chatloop.Session, error) {
	return nil, nil
}

func (chatTabFakeStore) SetSessionOpen(context.Context, string, string, int) error {
	return nil
}

func (chatTabFakeStore) RenameSession(context.Context, string, string) error {
	return nil
}

func (chatTabFakeStore) ArchiveSession(context.Context, string) error {
	return nil
}

// waitChatTabsReady pumps the app frame until both chat tab panels (the
// designer's Chat1 and the Designer's New design tab's designs-chat) host their first
// tab panel, failing on timeout. The shell boot starts both panels over the
// live session store, so the restore lands off the UI thread.
func waitChatTabsReady(t *testing.T, s *MainPage) {
	t.Helper()
	testwait.UntilDo(t, 5*time.Second, "the chat panels to host their first tab", func() {
		s.Update()
		c1, ok1 := core.FindByID(s, "Chat1").(*cards.ChatTabsPanel)
		dc, ok2 := core.FindByID(s, "designs-chat").(*cards.ChatTabsPanel)
		// The panel owns its pending-UI queue; the app frame drains it.
		if ok1 && c1 != nil {
			c1.Update()
		}
		if ok2 && dc != nil {
			dc.Update()
		}
	}, func() bool {
		c1, ok1 := core.FindByID(s, "Chat1").(*cards.ChatTabsPanel)
		dc, ok2 := core.FindByID(s, "designs-chat").(*cards.ChatTabsPanel)
		return ok1 && c1 != nil && len(c1.Panels()) > 0 &&
			ok2 && dc != nil && len(dc.Panels()) > 0
	})
}
