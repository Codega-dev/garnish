package cards

import (
	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/server/gql"
	"example.com/garnish/chatpanel"
	"github.com/ricochet2200/glimmer/action"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/files"
)

// ChatTabsPanel is chatpanel.Tabbed whose every tab is a whole TicketChatPanel in
// built-in mode, so the model picker, the tickets strip, turn handling, tool approval and
// attachments are that panel's, unchanged. Its conversations are the ones on the server
// of the app settings.
type ChatTabsPanel struct {
	*chatpanel.Tabbed
	ticketOpen core.Publisher[chatTabsTicketOpen]

	// profile is the chat profile every tab's panel gets.
	profile string
	// actionReg and filePicker pass through to every tab's panel.
	actionReg  *action.Registry
	filePicker func(title string, filters []files.FileFilter, onPick func(path string))
}

// chatTabsTicketOpen is one forwarded ticket-open signal: the ticket's id
// and storage kind.
type chatTabsTicketOpen struct {
	id   string
	kind string
}

// NewChatTabsPanel creates an empty tab host. Call SetProfile, SetScope and the other
// setters, then Start to restore the scope's open tabs. The constructor takes only the
// id so it round-trips cleanly through the designer's code generator.
func NewChatTabsPanel(id string) *ChatTabsPanel {
	p := &ChatTabsPanel{}
	p.Tabbed = chatpanel.NewTabbed(id, p.newTab, func() *gql.Client {
		s := appsettings.Load()
		return gql.New(gql.NormalizeEndpoint(s.ServerURL), s.DataToken())
	})
	p.SetSelf(p)
	return p
}

// newTab is a tab's panel, whose tickets open where this panel's do.
func (p *ChatTabsPanel) newTab(id string) chatpanel.Tab {
	panel := NewTicketChatPanel(id)
	panel.SetProfile(p.profile)
	panel.SetHostedInTabs(true)
	if p.actionReg != nil {
		panel.SetActionRegistry(p.actionReg)
	}
	if p.filePicker != nil {
		panel.SetFilePicker(p.filePicker)
	}
	// conformance:ignore hand-wiring -- tab panel built per session by the factory; no designer wire can target it
	panel.SubscribeTicketOpenRequested(func(id, kind string) {
		p.ticketOpen.Publish(chatTabsTicketOpen{id: id, kind: kind})
	})
	// A tab shows its model picker from the start. Posted, not called: a
	// tab opened for a stored conversation fetches the models itself
	// before the next Update, and then this does nothing.
	panel.post(panel.fetchModelsOnce)
	return panel
}

// SetProfile names the chat profile every tab's panel runs under. It
// applies to the open tabs and to every tab opened later.
func (p *ChatTabsPanel) SetProfile(name string) {
	p.profile = name
	for _, panel := range p.Panels() {
		panel.SetProfile(name)
	}
}

// Profile returns the chat profile every tab's panel runs under.
func (p *ChatTabsPanel) Profile() string { return p.profile }

// SetActionRegistry gives every tab's panel the application's action
// registry: the chat lists the registry's available actions in its `/`
// popup and the built-in loop offers them to the model as tools. It
// applies to the open tabs and to every tab opened later.
func (p *ChatTabsPanel) SetActionRegistry(reg *action.Registry) {
	p.actionReg = reg
	for _, panel := range p.Panels() {
		panel.SetActionRegistry(reg)
	}
}

// SetFilePicker sets every tab panel's host "open file" dialog. onPick gets
// the chosen path, or "" when the person cancels. It applies to the open
// tabs and to every tab opened later.
func (p *ChatTabsPanel) SetFilePicker(fn func(title string, filters []files.FileFilter, onPick func(path string))) {
	p.filePicker = fn
	for _, panel := range p.Panels() {
		panel.SetFilePicker(fn)
	}
}

// SubscribeTicketOpenRequested registers fn for a ticket title link
// activated in any tab's drawer, with the ticket's id and storage kind.
// Returns an unsubscribe handle.
func (p *ChatTabsPanel) SubscribeTicketOpenRequested(fn func(id, kind string)) func() {
	return p.ticketOpen.Subscribe(func(t chatTabsTicketOpen) { fn(t.id, t.kind) })
}

// Panels returns every tab's TicketChatPanel in tab order.
func (p *ChatTabsPanel) Panels() []*TicketChatPanel {
	var out []*TicketChatPanel
	for _, tab := range p.Tabbed.Panels() {
		out = append(out, tab.(*TicketChatPanel))
	}
	return out
}
