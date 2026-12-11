package cards

import (
	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// StepperStepsView is what the shell shows in a stepper's Steps step: the
// resolved-states preview, the explicit-workflow override, and the note.
// The shell resolves workflows (it owns the registry and the providers); the
// panel only renders and reports the override pick.
type StepperStepsView struct {
	// Preview counts the resolved states ("3 states: A, B, C. …").
	Preview string
	// Note captions the preview: what resolves and what Done keeps.
	Note string
	// OverrideOptions lists every drawable workflow's display name.
	OverrideOptions []string
	// OverrideSelected is the explicit pick's display name, or "".
	OverrideSelected string
	// OverrideVisible reports whether the override combo shows: only while
	// a table is bound, nothing auto-resolves, and workflows exist.
	OverrideVisible bool
}

// StepperStepsPanel is a Stepper's Steps step ("Rail & record") in the
// binding dialog: the resolved workflow states plus what syncing changes,
// and the explicit workflow picker when nothing auto-resolves. The record
// scope itself (which ticket table the steps read) lives on the Source step.
//
// Carved out of the stepper wizard's Steps step; the shell seeds the steps
// from the resolved states and owns the workflow providers.
//
// **invariant:** the override pick publishes a structural change; the shell
// reseeds from it. Mirroring a view publishes nothing.
type StepperStepsPanel struct {
	*core.BaseWidget

	env BindEnv
	ds  *models.Dataset

	preview  *inputs.Label
	override *inputs.ComboBox
	note     *inputs.Label

	view StepperStepsView

	seeding bool
	onPick  func(display string)
	changed core.Publisher[BindChange]
}

// NewStepperStepsPanel builds the panel over env. Not nullary: a panel needs
// the host's services, so it is mounted by the binding dialog rather than
// dropped from the palette.
func NewStepperStepsPanel(env BindEnv) *StepperStepsPanel {
	p := &StepperStepsPanel{BaseWidget: core.NewBaseWidget("stepper-steps-panel"), env: env}
	p.Build()
	p.SetStretch(1, 1)
	p.preview, _ = core.FindByID(p, "StepsPreview").(*inputs.Label)
	p.override, _ = core.FindByID(p, "StepsWorkflow").(*inputs.ComboBox)
	p.note, _ = core.FindByID(p, "StepsNote").(*inputs.Label)
	if p.override != nil {
		p.override.SubscribeChanged(func(ev inputs.ComboChangeEvent) {
			if p.seeding {
				return
			}
			p.ApplyOverride(ev.Value)
		})
	}
	return p
}

// SubscribeChanged registers fn for every edit; returns an unsubscribe.
func (p *StepperStepsPanel) SubscribeChanged(fn func(BindChange)) func() {
	return p.changed.Subscribe(fn)
}

// OnOverride installs the shell's explicit-workflow follower.
func (p *StepperStepsPanel) OnOverride(fn func(display string)) { p.onPick = fn }

// ApplyOverride records an explicit-workflow pick: the shell reseeds from
// it. The combo's change event reaches here; tests call it directly.
func (p *StepperStepsPanel) ApplyOverride(display string) {
	if p.onPick != nil {
		p.onPick(display)
	}
	p.changed.Publish(BindChange{Structural: true})
}

// SetView mirrors the shell's resolved view onto the controls.
func (p *StepperStepsPanel) SetView(v StepperStepsView) {
	p.view = v
	p.seeding = true
	defer func() { p.seeding = false }()
	setLabel(p.preview, v.Preview)
	setLabel(p.note, v.Note)
	if p.override != nil {
		p.override.SetOptions(v.OverrideOptions)
		p.override.SetValue(v.OverrideSelected)
		p.override.SetVisible(v.OverrideVisible)
	}
}

// View reports the last view the shell set (tests).
func (p *StepperStepsPanel) View() StepperStepsView { return p.view }

// SetDataset keeps the BindPanel contract; a stepper binds a record scope,
// not a dataset, so ds only refreshes the view's visibility of nothing.
func (p *StepperStepsPanel) SetDataset(ds *models.Dataset) {
	p.ds = ds
}
