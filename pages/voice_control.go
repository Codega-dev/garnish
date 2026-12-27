package pages

// Voice control lives on the top bar: a mic button that records while the
// hold key is down, a caption beside it for what each command said, and a
// history popover opened from the mic. The mic's checked treatment is the
// listening indicator and the caption is the outcome; a failure is a shell
// toast instead, because an error's text is too long for the bar.

import (
	"context"
	"log"
	"strings"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/notify"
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
	// voiceCaptionExpiry is how long a posted caption stays up before it
	// retires on its own: a caption is news, not chrome.
	voiceCaptionExpiry = 10 * time.Second
	// voiceHistoryWidth and voiceHistoryHeight are the history popover's
	// paper in theme grid units: wide enough for a chat transcript, tall
	// enough for a few turns.
	voiceHistoryWidth  = 80
	voiceHistoryHeight = 88
	// voiceEmptyHistory is the history popover's empty state: the caption
	// the popover shows while the project has no voice session.
	voiceEmptyHistory = "No voice commands yet. Hold F8 and speak."
	// voiceMicIcon is the mic button's resting glyph. Thinking swaps in a
	// progress glyph for the duration of the command.
	voiceMicIcon = "mic"
)

// wireVoiceControl binds the top bar's voice surface: the mic button, the
// caption label and the Undo button, resolved by id at boot. The mic and
// the Undo button's clicks are wires in Build(); the surface is hidden
// until a controller exists (updateVoiceHotkey shows it with the
// controller's lifetime).
func (s *MainPage) wireVoiceControl() {
	if mic, ok := core.FindByID(s, topBarMicID).(*inputs.Button); ok {
		s.voiceMic = mic
		// The checked treatment is the listening indicator; Checkable is
		// what lets the button carry one.
		mic.Checkable = true
	}
	if lbl, ok := core.FindByID(s, topBarCaptionID).(*inputs.Label); ok {
		s.voiceCaption = lbl
	}
	if btn, ok := core.FindByID(s, topBarUndoID).(*inputs.Button); ok {
		s.voiceUndo = btn
	}
	// Hidden at boot: the surface lives and dies with the controller, and
	// the first applyPresence delivery (wirePresence, right after this) is
	// what shows it.
	s.setVoiceMicShown(false)
}

// setVoiceMicShown shows or hides the top bar's voice surface with the
// controller's lifetime: the mic, and with it the caption, the Undo button
// and the listening treatment. A hidden mic takes no space, gets no input
// and is skipped by keyboard navigation.
func (s *MainPage) setVoiceMicShown(shown bool) {
	if s.voiceMic == nil {
		return
	}
	s.voiceMic.SetVisible(shown)
	if !shown {
		s.setVoiceListening(false)
		s.setVoiceMicIcon(voiceMicIcon)
		s.dismissVoiceCaption()
	}
	s.setVoiceTooltip(false)
}

// setVoiceListening checks the mic while a recording is in flight — the
// button's checked treatment is the surface's "listening" answer now that
// the status line carries no voice text.
func (s *MainPage) setVoiceListening(on bool) {
	if s.voiceMic == nil {
		return
	}
	s.voiceMic.SetChecked(on)
}

// setVoiceMicIcon swaps the mic's glyph: the mic while idle or recording,
// the sync glyph while the command thinks.
func (s *MainPage) setVoiceMicIcon(name string) {
	if s.voiceMic == nil {
		return
	}
	s.voiceMic.SetIconName(name)
}

// setVoiceTooltip names the keys that talk and what a click opens while
// the mic rests; while a recording is in flight it names the release that
// sends. The system hotkey joins the resting text where the platform has
// one.
func (s *MainPage) setVoiceTooltip(listening bool) {
	if s.voiceMic == nil {
		return
	}
	if listening {
		s.voiceMic.SetTooltip("Listening: release F8 to send")
		return
	}
	keys := "F8"
	if s.hotkey != nil {
		if combo := s.hotkey.ActiveCombo(); combo != "" {
			keys = "F8 or " + combo
		}
	}
	s.voiceMic.SetTooltip("Voice commands: hold " + keys + " to talk, click for history")
}

// voiceEvent maps one controller event onto the bar surface per the state
// table: the mic lights while the command records and thinks — the mic
// glyph while it records, a progress glyph while it thinks, a Heard
// caption with it — and the ended event posts the outcome caption: the
// edits kind carrying its Undo button, chat the sentence sent. An error
// goes to the shell's toasts and stays there until it is closed or the next
// recording starts. The controller publishes through RunOnUI, so this runs on
// the UI goroutine and may touch widgets directly.
func (s *MainPage) voiceEvent(ev voicecmd.Event) {
	switch ev.State {
	case voicecmd.Listening:
		s.setVoiceListening(true)
		s.setVoiceMicIcon(voiceMicIcon)
		s.setVoiceTooltip(true)
		notify.Func(s.showNote).Clear(voiceTopic)
		return
	case voicecmd.Thinking:
		s.setVoiceListening(true)
		s.setVoiceMicIcon(theme.IconSync)
		s.setVoiceTooltip(false)
		if ev.Heard != "" {
			s.showVoiceCaption("Heard: "+ev.Heard, false)
		}
		return
	}
	s.setVoiceListening(false)
	s.setVoiceMicIcon(voiceMicIcon)
	s.setVoiceTooltip(false)
	if ev.Err != nil {
		s.dismissVoiceCaption()
		// The voice package prefixes its errors with its own name; the toast
		// says it once.
		text := strings.TrimPrefix(ev.Err.Error(), "voice: ")
		notify.Func(s.showNote).Error(voiceTopic, "Voice: "+text)
		return
	}
	if ev.Said == "" {
		return
	}
	body := ev.Said
	undo := false
	switch ev.Kind {
	case "edits":
		undo = true
	case "chat":
		body = "Sent to the chat."
	}
	s.showVoiceCaption(body, undo)
}

// showVoiceCaption posts one caption on the bar: the text replaces
// whatever was showing, the Undo button appears only for a caption that
// carries a voice edit, and the expiry timer starts over. One caption at
// a time is the surface's discipline.
func (s *MainPage) showVoiceCaption(body string, undo bool) {
	if s.voiceCaption == nil {
		return
	}
	s.dismissVoiceCaption()
	s.voiceCaption.SetText(body)
	// The caption stands down below the compact breakpoint (the bar's
	// compact watch hides it); the text stays, so the wide shape shows it.
	s.voiceCaption.SetVisible(!s.barCompact)
	if s.voiceUndo != nil {
		s.voiceUndo.SetVisible(undo)
	}
	if undo {
		s.watchVoiceUndo()
	}
	s.armVoiceCaptionExpiry()
}

// dismissVoiceCaption retires the showing caption: the undo watch goes
// first (the dismissal itself must not re-trigger it), the expiry timer is
// stopped, and the caption and its Undo button leave the bar.
func (s *MainPage) dismissVoiceCaption() {
	s.unwatchVoiceUndo()
	if s.voiceCaptionTimer != nil {
		s.voiceCaptionTimer.Stop()
		s.voiceCaptionTimer = nil
	}
	if s.voiceCaption != nil {
		s.voiceCaption.SetText("")
		s.voiceCaption.SetVisible(false)
	}
	if s.voiceUndo != nil {
		s.voiceUndo.SetVisible(false)
	}
}

// armVoiceCaptionExpiry retires the caption on its own after the expiry.
// The timer's closure crosses to the UI goroutine through runVoiceUI,
// which runs it inline once the shell is unmounted, so a pending timer
// never touches a dead UI loop.
func (s *MainPage) armVoiceCaptionExpiry() {
	ttl := s.voiceCaptionTTL
	if ttl <= 0 {
		ttl = voiceCaptionExpiry
	}
	s.voiceCaptionTimer = time.AfterFunc(ttl, func() {
		s.runVoiceUI(s.dismissVoiceCaption)
	})
}

// watchVoiceUndo retires the caption on the next canvas change: the undo
// running is the change, and a document moved by any hand has ended the
// offer.
func (s *MainPage) watchVoiceUndo() {
	s.unwatchVoiceUndo()
	if s.designer == nil {
		return
	}
	canvas := s.designer.ActiveCanvas()
	if canvas == nil {
		return
	}
	// conformance:ignore hand-wiring -- the active canvas is a runtime selection; no designer wire can target it
	s.voiceUndoUnsub = canvas.SubscribeMutated(func() { s.dismissVoiceCaption() })
}

func (s *MainPage) unwatchVoiceUndo() {
	if s.voiceUndoUnsub != nil {
		s.voiceUndoUnsub()
		s.voiceUndoUnsub = nil
	}
}

// voiceUndoTapped runs the caption's Undo: the voice edit back through the
// same edit.undo verb Ctrl+Z uses, so a focus-aware handler resolves it
// the same way; the canvas mutation the undo lands retires the caption
// through its watch. The button is only visible while an undoable caption
// is up, and that visibility is the guard.
func (s *MainPage) voiceUndoTapped() {
	if s.voiceUndo == nil || !s.voiceUndo.IsVisible() {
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

// voiceMicButton is the top bar's mic button, or nil when the mic is not
// there or is hidden — a hidden mic takes no input, and the guard keeps a
// programmatic TriggerClick from acting on a controller that is not there.
func (s *MainPage) voiceMicButton() *inputs.Button {
	if s.voiceMic == nil || !s.voiceMic.IsVisible() {
		return nil
	}
	return s.voiceMic
}

// toggleVoiceHistory closes the history popover when it is open and
// opens it otherwise. Clicking outside closes it through the popover's
// own dismiss path.
func (s *MainPage) toggleVoiceHistory() {
	if s.voiceMicButton() == nil {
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

// openVoiceHistory shows the history popover below the mic: the
// empty-state popover while the project has no voice session, otherwise
// the popover holding the session's chat panel. Opening an already-open
// popover changes nothing — the close half belongs to the toggle.
func (s *MainPage) openVoiceHistory() {
	btn := s.voiceMicButton()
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
// nothing swaps children at runtime. Both open below the mic at the
// history's fixed size.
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
// below the anchor, pinned to the content's fixed size, its dismissal
// clearing the open state.
func (s *MainPage) newVoiceHistoryPopover(id string, anchor, content core.Widget) *inputs.Popover {
	pop := inputs.NewPopover(id, anchor, content)
	pop.Placement = inputs.PopoverBelow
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
// Runs on the UI goroutine, from the mic's click and while the popover is
// open.
func (s *MainPage) refreshVoiceHistory() {
	if s.voiceHistoryPanel == nil {
		return
	}
	id := s.voiceSessionID()
	if id != "" && id != s.voiceHistoryPanel.TicketID() {
		s.voiceHistoryPanel.OpenHarnessSession(id)
	}
}

// voiceSessionID is the ticket id of the voice session that whoever is signed in
// has in the current project, remembered in the session state; "" while there is
// none, or while it is not known who that is. The
// probe substitutes the read in tests.
func (s *MainPage) voiceSessionID() string {
	if s.voiceSessionProbe != nil {
		return s.voiceSessionProbe()
	}
	if s.designer == nil {
		return ""
	}
	who := s.person.of(appsettings.Load().DataToken()).id
	return session.Load().ForProject(s.designer.ProjectRoot()).VoiceChats[who]
}
