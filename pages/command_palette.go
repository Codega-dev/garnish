package pages

import (
	"context"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/authstate"
	"example.com/garnish/app/macros"
	"example.com/garnish/app/notify"
	"example.com/garnish/app/server/gqlsource"
	"example.com/garnish/app/ticketcmd"
	"github.com/ricochet2200/glimmer/action"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// wireTicketPalette declares and handles the service-desk verbs, macro
// applies, and the palette.open action, binding the registry to a Ctrl+K
// dialog. The provider carries the ambient selection (fed by the Tickets
// queue below); verbs read it through Enabled closures at fire time, so
// menus, shortcuts, palette picks, and future agent turns share them.
func (s *MainPage) wireTicketPalette(provider *ticketcmd.Provider, notifyFn notify.Func) {
	cfg := appsettings.Load()
	mutationSrc := gqlsource.NewFromDataset(cfg.ServerURL, cfg.DataToken(), TicketsTree1Dataset,
		[]gqlsource.Field{{Name: "assigneeId"}, {Name: "priority"}})
	mutationSrc.SetAPIKeyFn(func() string { return appsettings.Load().DataToken() })
	mutationSrc.SetAuthFailFn(authstate.Fail)

	page, _ := core.FindByID(s, "tickets").(*Tickets)
	deps := ticketcmd.Deps{
		Exec: ticketcmd.FuncExecutor{
			Update: mutationSrc.Update,
		},
		Context: provider.Context,
		OpenTicket: func(id string) {
			if page != nil {
				page.selectTicket(id)
			}
		},
		OpenQueue: func(actor string) {
			// v1: raise the queue tab. Actor-scoped filtering rides the
			// Tickets filter chips (already bound); driving them
			// programmatically is a follow-up, so the actor only
			// disambiguates "my" queue, it doesn't filter it yet.
			_ = actor
			ShellSelectWhere(s.shell, func(w core.Widget) bool {
				_, ok := w.(*Tickets)
				return ok
			})
		},
		Notify: notifyFn,
	}
	ticketcmd.RegisterMVP(s.commands, deps)
	if page != nil {
		page.SubscribeTicketSelected(func(id string) {
			if id == "" {
				provider.SetTickets(nil)
				return
			}
			provider.SetTickets([]string{id})
		})
	}

	store := macros.New()
	macros.NewApplies(s.commands, deps).Sync(store)

	_ = s.commands.Declare(action.Action{ID: "palette.open", Label: "Command palette"})
	_, _ = s.commands.Handle(nil, "palette.open", action.Handler{Run: func(context.Context, action.Args) (action.Result, error) {
		s.openPalette()
		return action.Result{}, nil
	}})
}

// paletteItems returns the palette rows for reg starting from the focused
// widget, leaving palette.open out of its own list. It uses glimmer's
// ActionPaletteItems so menu, palette and shortcut hints never drift apart.
func paletteItems(reg *action.Registry, from core.Widget) []inputs.PaletteItem {
	var out []inputs.PaletteItem
	for _, it := range inputs.ActionPaletteItems(reg, from) {
		if it.ID == "palette.open" {
			continue // the palette never lists itself
		}
		out = append(out, it)
	}
	return out
}

// paletteFocus returns the widget palette rows resolve from: the focused
// widget, or the shell when nothing is focused.
func (s *MainPage) paletteFocus() core.Widget {
	if f := dispatch.Focused(); f != nil {
		return f
	}
	return s
}

// paletteSizeFor caps the palette content size to the host bounds minus
// the screen margin on every side (theme.ScreenMarginUnits, 16px at base
// 4, so the palette never touches the screen edge), with a 200 floor so
// the list stays usable on tiny hosts.
func paletteSizeFor(b render.Rect) (w, h int) {
	margin := theme.Active().Tokens.Space(theme.ScreenMarginUnits)
	w, h = 560, 420
	if b.W-2*margin < w {
		w = b.W - 2*margin
	}
	if b.H-2*margin < h {
		h = b.H - 2*margin
	}
	if w < 200 {
		w = 200
	}
	if h < 200 {
		h = 200
	}
	return w, h
}

// paletteContentSize is paletteSizeFor less the dialog's padding where the
// window has no room for both, so the dialog around the content keeps the
// screen margin too and never scrolls a second time around the list.
func paletteContentSize(screen render.Rect, pad int) (w, h int) {
	margin := theme.Active().Tokens.Space(theme.ScreenMarginUnits)
	w, h = paletteSizeFor(screen)
	return min(w, max(0, screen.W-2*margin-2*pad)), min(h, max(0, screen.H-2*margin-2*pad))
}

// openPalette shows the registry starting from the focused widget. Picks
// run through the registry from that same widget; dismiss closes. Rebuilt
// per open so gating and macro edits apply.
func (s *MainPage) openPalette() {
	s.showPalette("")
}

// openPaletteFromSearch shows the palette seeded with the search field's
// text: the query already on screen becomes the palette's filter. The
// field keeps its text — refining the query is the palette's job now.
func (s *MainPage) openPaletteFromSearch() {
	filter := ""
	if in, ok := core.FindByID(s, topBarInputID).(*inputs.TextInput); ok && in != nil {
		filter = in.Text()
	}
	s.showPalette(filter)
}

// showPalette builds one palette dialog around the registry and shows it:
// the filter seeds the palette's query when it is not empty, and the
// dialog is remembered on the shell because Show detaches it from the
// tree.
func (s *MainPage) showPalette(filter string) {
	modal := dialogs.NewDialog("palette-dialog")
	modal.SetParent(s)
	// The dialog is shown at the window's size, for the backdrop and the
	// centring; the palette's own size is set on its content.
	screenW, screenH := pickerBounds(s)
	w, h := paletteContentSize(render.Rect{W: screenW, H: screenH}, modal.Padding)
	box := newPaletteBox("palette-box", w, h)
	modal.SetContent(box)
	modal.MaxWidthPx = w + 2*modal.Padding
	pal := box.palette()
	from := s.paletteFocus()
	pal.SetItems(paletteItems(s.commands, from))
	pal.SubscribePicked(func(id string) {
		modal.Close()
		_, _ = s.commands.Run(context.Background(), from, id, action.EmptyArgs())
	})
	pal.SubscribeDismissed(modal.Close)
	if filter != "" {
		pal.SetFilter(filter)
	}
	modal.Show(screenW, screenH)
	s.paletteDialog = modal
}
