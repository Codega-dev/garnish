package pages

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// The binding wizards (ConfigureData for rows, ConfigureSeries for charts) are
// separate pages on purpose — a table's columns and a chart's channels are
// different questions, and folding both into one stepper is what made the
// original wizard sprawl. What they genuinely share is the chrome around them,
// and that lives here so neither page carries a copy.
//
// A shown dialog is detached from the widget tree, so it gets no per-frame
// Update: a wizard's async fetches are pumped off the Designer's OnUpdate while
// it is open, and a step whose content changed size re-measures through a
// guarded Hide/Show (Show is the only thing that sizes an open dialog).

// wizardShell is the modal chrome hosting one binding wizard.
//
// **invariant:** while the shell is open the Designer's OnUpdate calls the
// wizard's poll; dismissing restores the previous OnUpdate exactly once, and a
// relayout's internal Hide/Show does not count as a dismissal.
type wizardShell struct {
	d     *Designer
	modal *dialogs.Dialog

	// reopening suppresses the dismissed teardown for the Hide/Show cycle
	// relayout performs, which is a re-measure rather than a close.
	reopening  bool
	prevUpdate func()
}

// newWizardShell wraps content in the designer's binding-wizard modal and
// installs the async pump. It does not show the dialog: a wizard is configured
// first (Configure needs the relayout hook this returns), then shown.
func newWizardShell(d *Designer, id, title string, content core.Widget, poll func()) *wizardShell {
	s := &wizardShell{d: d, modal: dialogs.NewDialog(id)}
	s.modal.Title = title
	s.modal.MaxWidthVariant = dialogs.DialogMaxWidthMD
	s.modal.FullWidth = true
	s.modal.SetContent(content)
	s.modal.SetParent(d)

	// Close affordance in the title band (M3 / MUI) — a wizard has no footer:
	// every control commits live, so there is nothing to "apply".
	closeBtn := inputs.NewButton(id+"-close", "")
	closeBtn.SetVariant(theme.ButtonIcon)
	closeBtn.SetFlat(true)
	closeBtn.SetIconName(theme.IconClose)
	closeBtn.SubscribeClicked(func() { s.modal.Close() })
	s.modal.AddHeaderAction(closeBtn)

	s.prevUpdate = d.OnUpdate
	d.OnUpdate = func() {
		if s.prevUpdate != nil {
			s.prevUpdate()
		}
		if poll != nil {
			poll()
		}
	}
	s.modal.SubscribeDismissed(func() {
		if !s.reopening {
			d.OnUpdate = s.prevUpdate
		}
	})
	return s
}

// relayout re-measures the dialog after a structural change to a step.
func (s *wizardShell) relayout() {
	if !s.modal.IsOpen() {
		return
	}
	s.reopening = true
	s.modal.Close()
	s.reopening = false
	s.show()
}

// show opens the dialog at the host's picker size.
func (s *wizardShell) show() {
	w, h := pickerBounds(s.d)
	s.modal.Show(w, h)
}

// closeWhenFinished dismisses the shell when the wizard's terminal button ends
// the flow. subscribe is the wizard's own SubscribeFinished.
func (s *wizardShell) closeWhenFinished(subscribe func(func()) func()) {
	subscribe(func() { s.modal.Close() })
}
