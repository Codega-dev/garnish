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
	// voiceEmptyHistory is the history popover's empty state: the caption
	// the popover shows while the project has no voice session.
	voiceEmptyHistory = "No voice commands yet. Hold F8 and speak."
	// voiceEntryIcon is the entry's resting glyph. Thinking swaps in a
	// progress glyph for the duration of the command.
	voiceEntryIcon = "mic"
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
// controller's lifetime, clearing the listening treatment, the progress
// glyph and the tooltip on the way down. A hidden entry takes no space,
// gets no input and is skipped by keyboard navigation.
func (s *MainPage) setVoiceEntryShown(shown bool) {
	rail := s.railTabView()
	if rail == nil || s.voiceEntryIdx < 0 {
		return
	}
	rail.SetTabHidden(s.voiceEntryIdx, !shown)
	if !shown {
		rail.SetActionOn(s.voiceEntryIdx, false)
		s.setVoiceEntryIcon(voiceEntryIcon)
	}
	s.setVoiceTooltip(false)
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

// setVoiceEntryIcon swaps the entry's glyph: the mic while idle or
// recording, the sync glyph while the command thinks.
func (s *MainPage) setVoiceEntryIcon(name string) {
	rail := s.railTabView()
	if rail == nil || s.voiceEntryIdx < 0 {
		return
	}
	rail.SetTabIconByName(s.voiceEntryIdx, name)
}

// setVoiceTooltip names the keys that talk and what a click opens while
// the entry rests; while a recording is in flight it names the release
// that sends. The system hotkey joins the resting text where the
// platform has one.
func (s *MainPage) setVoiceTooltip(listening bool) {
	rail := s.railTabView()
	if rail == nil || s.voiceEntryIdx < 0 {
		return
	}
	if listening {
		rail.SetTabTooltip(s.voiceEntryIdx, "Listening: release F8 to send")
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

// voiceEvent maps one controller event onto the rail surface per the
// state table: the entry lights while the command records and thinks —
// the mic glyph while it records, a progress glyph while it thinks, a
// Heard caption with it — and the ended event posts the outcome toast:
// the edits kind carrying Undo, chat carrying Open, an error carrying
// its own text. The controller publishes through RunOnUI, so this runs
// on the UI goroutine and may touch widgets directly.
func (s *MainPage) voiceEvent(ev voicecmd.Event) {
	switch ev.State {
	case voicecmd.Listening:
		s.setVoiceListening(true)
		s.setVoiceEntryIcon(voiceEntryIcon)
		s.setVoiceTooltip(true)
		return
	case voicecmd.Thinking:
		s.setVoiceListening(true)
		s.setVoiceEntryIcon(theme.IconSync)
		s.setVoiceTooltip(false)
		if ev.Heard != "" {
			s.postVoiceNotice(inputs.NoticeData{Title: "Voice", Body: "Heard: " + ev.Heard})
		}
		return
	}
	s.setVoiceListening(false)
	s.setVoiceEntryIcon(voiceEntryIcon)
	s.setVoiceTooltip(false)
	if ev.Err != nil {
		s.postVoiceNotice(inputs.NoticeData{
			Title:    "Voice",
			Body:     "Voice: " + ev.Err.Error(),
			Severity: inputs.NoticeError,
		})
		return
	}
	if ev.Said == "" {
		return
	}
	nd := inputs.NoticeData{Title: "Voice", Body: ev.Said}
	switch ev.Kind {
	case "edits":
		nd.ActionLabel = "Undo"
	case "chat":
		nd.Body = "Sent to the chat."
		nd.ActionLabel = "Open"
	}
	s.postVoiceNotice(nd)
	if ev.Kind == "edits" {
		s.watchVoiceUndoToast()
	}
}

// postVoiceNotice shows one caption on the toast list, retiring whatever
// toast is showing first — one caption at a time, the list's own
// discipline — and remembers its action label for the tap.
func (s *MainPage) postVoiceNotice(nd inputs.NoticeData) {
	if s.voiceToasts == nil {
		return
	}
	nd.Dismissible = true
	s.dismissVoiceToast()
	s.voiceToastKey = s.voiceToasts.Post(nd)
	s.voiceToastAction = nd.ActionLabel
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
	s.voiceToastAction = ""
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

// voiceToastTapped runs the toast's action — Undo or Open, the two a
// voice toast carries. The row's own label carries the notice's title,
// not the action, so the tap dispatches on the label remembered when the
// toast posted. Undo runs through the same edit.undo verb Ctrl+Z uses,
// so a focus-aware handler resolves it the same way; the canvas mutation
// the undo lands retires the toast through its watch. Open shows the
// history popover.
func (s *MainPage) voiceToastTapped(ev inputs.RowActivated) {
	if s.voiceToastKey == "" || string(ev.Key) != s.voiceToastKey {
		return
	}
	switch s.voiceToastAction {
	case "Undo":
		from := dispatch.Focused()
		if from == nil {
			from = core.Widget(s)
		}
		if _, err := s.commands.Run(context.Background(), from, "edit.undo", action.EmptyArgs()); err != nil {
			log.Printf("voice: undo failed: %v", err)
		}
	case "Open":
		s.openVoiceHistory()
	}
}

// voiceEntryButton is the rail's Voice entry button, or nil when the
// entry is not there or is hidden — a hidden entry takes no input, and
// the guard keeps a programmatic TriggerClick from acting on a
// controller that is not there.
func (s *MainPage) voiceEntryButton() *inputs.Button {
	rail := s.railTabView()
	if rail == nil || s.voiceEntryIdx < 0 {
		return nil
	}
	btn := rail.HeaderButton(s.voiceEntryIdx)
	if btn == nil || !btn.IsVisible() {
		return nil
	}
	return btn
}

// toggleVoiceHistory closes the history popover when it is open and
// opens it otherwise. Clicking outside closes it through the popover's
// own dismiss path.
func (s *MainPage) toggleVoiceHistory() {
	if s.voiceEntryButton() == nil {
		return
	}
	if s.voiceHistoryOpen && s.voiceHistory != nil {
		// The flag clears here as well as through the popover's dismiss
		// hook: the hook only runs when an active popup layer carries the
		// dismissal, and the toggle must close without one.
		s.voiceHistoryOpen = false
		s.voiceHistory.Dismiss()
		return
	}
	s.openVoiceHistory()
}

// openVoiceHistory shows the history popover beside the entry: the
// empty-state popover while the project has no voice session, otherwise
// the popover holding the session's chat panel. Opening an already-open
// popover changes nothing — the close half belongs to the toggle.
func (s *MainPage) openVoiceHistory() {
	btn := s.voiceEntryButton()
	if btn == nil {
		return
	}
	if s.voiceHistoryOpen && s.voiceHistory != nil {
		return
	}
	s.ensureVoiceHistory(btn)
	next := s.voiceEmptyPopover
	if s.voiceSessionID() != "" {
		s.refreshVoiceHistory()
		next = s.voicePanelPopover
	}
	// A popover of the other kind still showing goes first, so only one
	// history paper is ever up.
	if s.voiceHistory != nil && s.voiceHistory != next {
		s.voiceHistory.Dismiss()
	}
	s.voiceHistory = next
	s.voiceHistoryOpen = true
	s.voiceHistory.Show()
	s.voiceHistory.Layout(render.Rect{})
}

// ensureVoiceHistory builds the two history popovers once, one per
// content — the empty-state caption and the session's chat panel, a
// self-contained card — so the paper composes nothing by hand and
// nothing swaps children at runtime. Both open beside the entry (the
// rail's submenu placement) at the history's fixed size.
func (s *MainPage) ensureVoiceHistory(anchor core.Widget) {
	if s.voiceEmptyPopover != nil && s.voicePanelPopover != nil {
		return
	}
	tk := theme.Active().Tokens
	w, h := tk.Space(voiceHistoryWidth), tk.Space(voiceHistoryHeight)
	if s.voiceEmptyLabel == nil {
		s.voiceEmptyLabel = inputs.NewLabel("voice-empty-history", voiceEmptyHistory)
		s.voiceEmptyLabel.SetFixedSize(w, h)
	}
	if s.voiceHistoryPanel == nil {
		s.voiceHistoryPanel = cards.NewTicketChatPanel("voice-history-panel")
		s.voiceHistoryPanel.SetFixedSize(w, h)
	}
	s.voiceEmptyPopover = s.newVoiceHistoryPopover("voice-history-empty", anchor, s.voiceEmptyLabel)
	s.voicePanelPopover = s.newVoiceHistoryPopover("voice-history", anchor, s.voiceHistoryPanel)
}

// newVoiceHistoryPopover builds one history popover around content:
// beside the anchor, pinned to the content's fixed size, its dismissal
// clearing the open state.
func (s *MainPage) newVoiceHistoryPopover(id string, anchor, content core.Widget) *inputs.Popover {
	pop := inputs.NewPopover(id, anchor, content)
	pop.Placement = inputs.PopoverEnd
	pop.Fixed = true
	tk := theme.Active().Tokens
	pop.SetFixedSize(tk.Space(voiceHistoryWidth), tk.Space(voiceHistoryHeight))
	pop.SetOnDismiss(func() { s.voiceHistoryOpen = false })
	return pop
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
// remembered in the session state; "" while the project has none. The
// probe substitutes the read in tests.
func (s *MainPage) voiceSessionID() string {
	if s.voiceSessionProbe != nil {
		return s.voiceSessionProbe()
	}
	if s.designer == nil {
		return ""
	}
	return session.Load().ForProject(s.designer.ProjectRoot()).VoiceChat
}
