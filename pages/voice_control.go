package pages

// Voice control lives on the rail: a mic action entry that records while
// the hold key is down, a caption toast for what each command said, and a
// history popover opened from the entry. The status line carries no voice
// text — the entry's selected treatment is the listening indicator and
// the toast is the outcome.

import (
	"context"
	"log"

	"example.com/garnish/app/session"
	"example.com/garnish/app/voicecmd"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/action"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

const (
	// voiceEntryButtonID is the rail action button's id — the id
	// AddActionTab synthesises from the entry's label — so the Voice entry
	// is found by identity, never by rail position.
	voiceEntryButtonID = "main-rail_action_Voice"
	// voiceHistoryWidth and voiceHistoryHeight are the history popover's
	// paper in theme grid units: wide enough for a chat transcript, tall
	// enough for a few turns.
	voiceHistoryWidth  = 80
	voiceHistoryHeight = 88
	// voiceEmptyHistory is the caption the entry toasts while the project
	// has no voice session — the history popover only opens on a session.
	voiceEmptyHistory = "No voice commands yet. Hold F8 and speak."
)

// wireVoiceControl binds the rail's Voice entry and the caption toast
// list. The entry is resolved by button id at boot and hidden until a
// controller exists (updateVoiceHotkey shows it with the controller's
// lifetime); the toast list's action tap is a wire in Build(), while the
// entry's click keeps no wire form — TabView members are outside the
// wire model's ButtonGroup-member path.
func (s *MainPage) wireVoiceControl() {
	s.voiceEntryIdx = -1
	if rail := s.railTabView(); rail != nil {
		for i := 0; i < rail.RailLen(); i++ {
			if !rail.IsAction(i) {
				continue
			}
			if btn := rail.HeaderButton(i); btn != nil && btn.ID() == voiceEntryButtonID {
				s.voiceEntryIdx = i
				break
			}
		}
	}
	if nl, ok := core.FindByID(s, "voice-toasts").(*inputs.NotificationList); ok && nl != nil {
		s.voiceToasts = nl
	}
	if s.voiceEntryIdx < 0 {
		return
	}
	// Hidden at boot: the entry lives and dies with the controller, and
	// the first applyPresence delivery (wirePresence, right after this)
	// is what shows it.
	s.setVoiceEntryShown(false)
	if btn := s.railTabView().HeaderButton(s.voiceEntryIdx); btn != nil {
		// conformance:ignore hand-wiring the rail's Voice entry is a TabView member; the wire model's member form addresses ButtonGroup buttons only and TabView exposes no click signal
		btn.SubscribeClicked(s.toggleVoiceHistory)
	}
}

// setVoiceEntryShown shows or hides the rail's Voice entry with the
// controller's lifetime, clearing the listening treatment and refreshing
// the tooltip on the way down. A hidden entry takes no space, gets no
// input and is skipped by keyboard navigation.
func (s *MainPage) setVoiceEntryShown(shown bool) {
	rail := s.railTabView()
	if rail == nil || s.voiceEntryIdx < 0 {
		return
	}
	rail.SetTabHidden(s.voiceEntryIdx, !shown)
	if !shown {
		rail.SetActionOn(s.voiceEntryIdx, false)
	}
	s.setVoiceTooltip()
}

// setVoiceListening lights the entry while a recording is in flight —
// the rail's selected treatment on the mic is the surface's "listening"
// answer now that the status line carries no voice text.
func (s *MainPage) setVoiceListening(on bool) {
	rail := s.railTabView()
	if rail == nil || s.voiceEntryIdx < 0 {
		return
	}
	rail.SetActionOn(s.voiceEntryIdx, on)
}

// setVoiceTooltip names the keys that talk and what a click opens. The
// system hotkey joins the text where the platform has one.
func (s *MainPage) setVoiceTooltip() {
	rail := s.railTabView()
	if rail == nil || s.voiceEntryIdx < 0 {
		return
	}
	keys := "F8"
	if s.hotkey != nil {
		if combo := s.hotkey.ActiveCombo(); combo != "" {
			keys = "F8 or " + combo
		}
	}
	rail.SetTabTooltip(s.voiceEntryIdx, "Voice commands: hold "+keys+" to talk, click for history")
}

// voiceEvent maps one controller event onto the rail surface: the entry
// lights while the command records and thinks, and the outcome arrives as
// a caption toast — the edits kind carrying the Undo action. The
// controller publishes through RunOnUI, so this runs on the UI goroutine
// and may touch widgets directly.
func (s *MainPage) voiceEvent(ev voicecmd.Event) {
	switch ev.State {
	case voicecmd.Listening, voicecmd.Thinking:
		s.setVoiceListening(true)
		return
	}
	s.setVoiceListening(false)
	if ev.Said == "" && ev.Err == nil {
		return
	}
	s.postVoiceToast(ev)
}

// postVoiceToast shows one command's caption: the sentence the controller
// said, at error severity when the command failed. The edits kind carries
// the Undo action and the canvas watch that retires the toast once the
// document moves — the watch is registered after the edit's own mutation
// has landed, so it only ever sees later changes.
func (s *MainPage) postVoiceToast(ev voicecmd.Event) {
	if s.voiceToasts == nil {
		return
	}
	s.dismissVoiceToast()
	body := ev.Said
	if body == "" {
		body = ev.Err.Error()
	}
	nd := inputs.NoticeData{Title: "Voice", Body: body, Dismissible: true}
	if ev.Err != nil {
		nd.Severity = inputs.NoticeError
	}
	if ev.Kind == "edits" {
		nd.ActionLabel = "Undo"
	}
	s.voiceToastKey = s.voiceToasts.Post(nd)
	if ev.Kind == "edits" {
		s.watchVoiceUndoToast()
	}
}

// dismissVoiceToast retires the showing toast: the undo watch goes first
// (the dismissal itself must not re-trigger it), then the posted item
// leaves the list.
func (s *MainPage) dismissVoiceToast() {
	s.unwatchVoiceUndoToast()
	if s.voiceToastKey != "" && s.voiceToasts != nil {
		s.voiceToasts.Remove(s.voiceToastKey)
	}
	s.voiceToastKey = ""
}

// watchVoiceUndoToast retires the Undo toast on the next canvas change:
// the undo running is the change, and a document moved by any hand has
// ended the offer.
func (s *MainPage) watchVoiceUndoToast() {
	s.unwatchVoiceUndoToast()
	if s.designer == nil {
		return
	}
	canvas := s.designer.ActiveCanvas()
	if canvas == nil {
		return
	}
	// conformance:ignore hand-wiring the active canvas is a runtime selection; no designer wire can target it
	s.voiceUndoUnsub = canvas.SubscribeMutated(func() { s.dismissVoiceToast() })
}

func (s *MainPage) unwatchVoiceUndoToast() {
	if s.voiceUndoUnsub != nil {
		s.voiceUndoUnsub()
		s.voiceUndoUnsub = nil
	}
}

// voiceToastTapped runs the toast's action. Voice toasts carry exactly
// one — Undo — and it runs through the same edit.undo verb Ctrl+Z uses,
// so a focus-aware handler resolves it the same way. The canvas mutation
// the undo lands retires the toast through its watch.
func (s *MainPage) voiceToastTapped(ev inputs.RowActivated) {
	if s.voiceToastKey == "" || string(ev.Key) != s.voiceToastKey {
		return
	}
	from := dispatch.Focused()
	if from == nil {
		from = core.Widget(s)
	}
	if _, err := s.commands.Run(context.Background(), from, "edit.undo", action.EmptyArgs()); err != nil {
		log.Printf("voice: undo failed: %v", err)
	}
}

// toggleVoiceHistory opens and closes the history popover on the entry.
// A hidden entry takes no input — the group's own click path refuses it,
// and this guard keeps a programmatic TriggerClick from opening history
// for a controller that is not there. With no voice session the entry
// toasts the empty state instead: the popover only ever opens on a
// session's chat.
func (s *MainPage) toggleVoiceHistory() {
	rail := s.railTabView()
	if rail == nil || s.voiceEntryIdx < 0 {
		return
	}
	btn := rail.HeaderButton(s.voiceEntryIdx)
	if btn == nil || !btn.IsVisible() {
		return
	}
	if s.voiceHistoryOpen && s.voiceHistory != nil {
		s.voiceHistory.Dismiss()
		return
	}
	if s.voiceSessionID() == "" {
		s.postNoSessionToast()
		return
	}
	s.ensureVoiceHistory(btn)
	s.refreshVoiceHistory()
	s.voiceHistoryOpen = true
	s.voiceHistory.Show()
	s.voiceHistory.Layout(render.Rect{})
}

// postNoSessionToast posts the empty-state caption on the toast list,
// retiring whatever toast is showing first — one caption at a time, the
// list's own discipline.
func (s *MainPage) postNoSessionToast() {
	if s.voiceToasts == nil {
		return
	}
	s.dismissVoiceToast()
	s.voiceToastKey = s.voiceToasts.Post(inputs.NoticeData{Title: "Voice", Body: voiceEmptyHistory})
}

// ensureVoiceHistory builds the popover once: the session's chat panel is
// its content — a self-contained card, so the paper composes nothing by
// hand — opened beside the entry (the rail's submenu placement). The panel
// takes the popover's fixed size.
func (s *MainPage) ensureVoiceHistory(anchor core.Widget) {
	if s.voiceHistory != nil {
		return
	}
	if s.voiceHistoryPanel == nil {
		tk := theme.Active().Tokens
		s.voiceHistoryPanel = cards.NewTicketChatPanel("voice-history-panel")
		s.voiceHistoryPanel.SetFixedSize(tk.Space(voiceHistoryWidth), tk.Space(voiceHistoryHeight))
	}
	pop := inputs.NewPopover("voice-history-pop", anchor, s.voiceHistoryPanel)
	pop.Placement = inputs.PopoverEnd
	pop.Fixed = true
	pop.SetOnDismiss(func() { s.voiceHistoryOpen = false })
	s.voiceHistory = pop
}

// refreshVoiceHistory binds the popover's panel to the project's voice
// session: the panel opens the session when its id changed (or a previous
// bind was refused — the panel's presence probe lands asynchronously, and
// an unoffered harness keeps TicketID empty until the next open retries).
// Runs on the UI goroutine, from the entry's click and while the popover
// is open.
func (s *MainPage) refreshVoiceHistory() {
	if s.voiceHistoryPanel == nil {
		return
	}
	id := s.voiceSessionID()
	if id != "" && id != s.voiceHistoryPanel.TicketID() {
		s.voiceHistoryPanel.OpenHarnessSession(id)
	}
}

// voiceSessionID is the ticket id of the current project's voice session,
// remembered in the session state; "" while the project has none.
func (s *MainPage) voiceSessionID() string {
	if s.designer == nil {
		return ""
	}
	return session.Load().ForProject(s.designer.ProjectRoot()).VoiceChat
}
