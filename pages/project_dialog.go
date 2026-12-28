package pages

import (
	"encoding/json"
	"strings"

	"example.com/garnish/app/models"
	"example.com/garnish/app/serverproject"
	glimcat "github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// Project use-case kinds, in the order they appear in the Project step's radio
// list: GUI only, new GUI and server, GUI on an existing server. The kind
// the user picks decides what scaffolding CreateNewProject lays down.
const (
	// ProjectKindGUIOnly is a standalone front-end with no backend; no
	// server config is written.
	ProjectKindGUIOnly = iota
	// ProjectKindBootstrap designs the UI first and connects a server later.
	ProjectKindBootstrap
	// ProjectKindExistingServer targets a backend that already exists; the
	// dialog collects its URL so widgets can bind to its real tables.
	ProjectKindExistingServer
)

// projectKindDescriptions is the teaching copy shown under the radio list,
// indexed by the ProjectKind* constants. It explains the trade-off each use
// case makes so the user understands what the wizard will (and won't) create.
var projectKindDescriptions = []string{
	"A standalone desktop app with no backend. Nothing is generated to talk to — " +
		"design UI that drives its own in-memory state. Best for prototypes, tools, " +
		"and front-ends that don't own data.",
	"Design the interface now and wire up the server when you're ready. " +
		"Scaffolds the GUI shell and provisions its dev server (database, port, " +
		"binding) so `omni dev --all` picks the project up.",
	"Build a new front-end for a backend that already runs. Enter its URL below " +
		"so the project records where its tables live from the first screen.",
}

// ProjectDialog is the root of pages/project_dialog.glimmer.go: the "New
// Project" wizard. Its Build declares a Stepper with one step per question
// (Project, Layout, Theme) plus a Back/Next footer. Designer hosts
// it in a dialogs.Dialog so it gets the backdrop, centering, and
// ESC-to-dismiss for free; OnCreate scaffolds the project and dismisses the
// modal.
//
// The Theme step embeds a full ThemePage: edits apply to the live theme so
// the user sees them instantly, and Create snapshots the result into the
// scaffold. Cancel restores the theme the designer had before the wizard
// opened.
//
// **invariant:** after Wire, the stepper has exactly three steps with the
// first active, exactly one radio option is selected in each group, the
// description matches the use case, the server URL field is visible only for
// ProjectKindExistingServer, the Browse button fills the path field from a
// dirs-only picker, and the theme host holds one ThemePage;
// OnCreate never fires with an empty path or (for the existing-server kind)
// an empty server URL — failures surface in the status alert instead.
type ProjectDialog struct {
	*core.BaseWidget

	stepper   *inputs.Stepper
	kind      *inputs.RadioButton
	desc      *inputs.Label
	serverURL *inputs.TextInput
	path      *inputs.TextInput
	shell     *inputs.RadioButton
	status    *inputs.NotificationList
	back      *inputs.Button
	next      *inputs.Button

	// baselineTheme snapshots the designer's live theme tokens when the
	// wizard opens so Cancel can restore them after Theme-step edits.
	baselineTheme theme.Tokens
	hasBaseline   bool

	// named is set by inRepository.
	named bool

	// pickDir opens the directory picker seeded with the current path input.
	// It defaults to openDirPicker; tests override it to avoid opening a
	// modal.
	pickDir func(current string, onPick func(path string))

	// OnCreate fires when the user confirms with a valid path (and server
	// URL for the existing-server kind). kind is the selected ProjectKind*;
	// path is the chosen project directory. Hosts read Shell, ServerURL,
	// and ThemeTokens for the rest. The host owns
	// scaffolding and dismissing the dialog.
	OnCreate func(kind int, path string)

	// OnCancel fires when the user dismisses the dialog without creating,
	// after the live theme is restored.
	OnCancel func()
}

// NewProjectDialog builds the New Project wizard and wires its controls.
func NewProjectDialog() *ProjectDialog {
	d := &ProjectDialog{BaseWidget: core.NewBaseWidget("projectDialog")}
	d.Build()
	d.Wire()
	return d
}

// Wire binds the stepper to its footer, the kind radio to the description
// and server URL field, snapshots the live theme, and connects the Cancel /
// Create buttons. The Theme step holds its ThemePage from Build().
func (d *ProjectDialog) Wire() {
	d.stepper, _ = core.FindByID(d, "project-dialog-stepper").(*inputs.Stepper)
	d.kind, _ = core.FindByID(d, "project-dialog-kind").(*inputs.RadioButton)
	d.desc, _ = core.FindByID(d, "project-dialog-desc").(*inputs.Label)
	d.serverURL, _ = core.FindByID(d, "project-dialog-server-url").(*inputs.TextInput)
	d.path, _ = core.FindByID(d, "project-dialog-path").(*inputs.TextInput)
	d.shell, _ = core.FindByID(d, "project-dialog-shell").(*inputs.RadioButton)
	d.status, _ = core.FindByID(d, "project-dialog-status").(*inputs.NotificationList)
	d.back, _ = core.FindByID(d, "project-dialog-back").(*inputs.Button)
	d.next, _ = core.FindByID(d, "project-dialog-next").(*inputs.Button)

	if d.status != nil {
		d.status.Hide() // stays hidden until a validation error
	}

	if d.pickDir == nil {
		d.pickDir = func(current string, onPick func(string)) {
			openDirPicker(d, "Choose project directory", current, onPick)
		}
	}
	if b, ok := core.FindByID(d, "project-dialog-browse").(*inputs.Button); ok {
		b.SubscribeClicked(d.browse)
	}

	// Snapshot the live theme before Theme-step edits can touch it.
	d.baselineTheme, d.hasBaseline = snapshotTokens(theme.Active().Tokens)

	// Default to the first use case so the description teaches immediately.
	// SelectedIndex isn't a designer-persisted variant, so it's seeded here
	// rather than in Build().
	if d.kind != nil {
		d.kind.Selected = map[int]bool{ProjectKindGUIOnly: true}
		d.kind.SelectedIndex = ProjectKindGUIOnly
		d.kind.SubscribeChanged(func(ev inputs.RadioChangeEvent) {
			d.showKind(ev.Index)
		})
	}
	d.showKind(ProjectKindGUIOnly)

	// The layout options are glimmer's AppShell variants themselves
	// (catalog.Variants("AppShell")) — the declared radio's labels are only
	// a placeholder — and the default is the side rail. SelectedIndex isn't
	// a designer-persisted variant, so it's seeded here like the use case.
	if d.shell != nil {
		variants := glimcat.Variants("AppShell")
		if len(variants) > 0 {
			d.shell.SetOptions(variants)
		}
		rail := 0
		for i, v := range variants {
			if v == models.LayoutRailName() {
				rail = i
			}
		}
		d.shell.Selected = map[int]bool{rail: true}
		d.shell.SelectedIndex = rail
	}

	if d.stepper != nil {
		d.stepper.SetActiveStep(0)
		d.stepper.SubscribeStepChanged(func(int) { d.refreshNav() })
	}

	if d.back != nil {
		d.back.SubscribeClicked(d.goBack)
	}
	if d.next != nil {
		d.next.SubscribeClicked(d.goNext)
	}
	d.refreshNav()

	if b, ok := core.FindByID(d, "project-dialog-cancel").(*inputs.Button); ok {
		// Cancel's Text variant is declared in Build(); wiring only
		// subscribes here.
		b.SubscribeClicked(d.cancel)
	}
	if b, ok := core.FindByID(d, "project-dialog-create").(*inputs.Button); ok {
		b.SubscribeClicked(d.create)
	}
}

// snapshotTokens deep-copies tokens through JSON (the same encoding
// themestate persists), falling back to a shallow copy when encoding fails.
func snapshotTokens(t theme.Tokens) (theme.Tokens, bool) {
	raw, err := json.Marshal(t)
	if err != nil {
		return t, true
	}
	var out theme.Tokens
	if err := json.Unmarshal(raw, &out); err != nil {
		return t, true
	}
	return out, true
}

// Kind reports the selected project use case, defaulting to GUI-only when
// the dialog predates the picker (nil radio) or names an unknown option.
func (d *ProjectDialog) Kind() int {
	if d.kind == nil {
		return ProjectKindGUIOnly
	}
	switch d.kind.SelectedIndex {
	case ProjectKindBootstrap, ProjectKindExistingServer:
		return d.kind.SelectedIndex
	default:
		return ProjectKindGUIOnly
	}
}

// ServerURL reports the trimmed server URL the user entered for the
// existing-server use case, or "" for the other two kinds or when the field
// is absent.
func (d *ProjectDialog) ServerURL() string {
	if d.serverURL == nil {
		return ""
	}
	return strings.TrimSpace(d.serverURL.Text())
}

// ProjectPath reports the trimmed project directory the user entered.
func (d *ProjectDialog) ProjectPath() string {
	if d.path == nil {
		return ""
	}
	return strings.TrimSpace(d.path.Text())
}

// Shell reports the AppShell variant the user picked for the new project,
// defaulting to Rail when the dialog predates the picker (nil radio) or
// names an unknown option. The options come from glimmer's AppShell
// variant list (catalog.Variants("AppShell")) — there is no garnish copy
// of it — so a new chrome shape extends the picker with no code here.
func (d *ProjectDialog) Shell() string {
	if d.shell == nil {
		return models.LayoutRailName()
	}
	if variants := glimcat.Variants("AppShell"); d.shell.SelectedIndex >= 0 && d.shell.SelectedIndex < len(variants) {
		return variants[d.shell.SelectedIndex]
	}
	return models.LayoutRailName()
}

// ThemeTokens snapshots the currently-live theme tokens (including any
// Theme-step edits) for the scaffold to persist.
func (d *ProjectDialog) ThemeTokens() theme.Tokens {
	tokens, _ := snapshotTokens(theme.Active().Tokens)
	return tokens
}

// ActiveStep reports the stepper's active step index, or 0 when the stepper
// is absent (a pre-stepper dialog).
func (d *ProjectDialog) ActiveStep() int {
	if d.stepper == nil {
		return 0
	}
	return d.stepper.ActiveStep()
}

// StepCount reports the number of wizard steps, or 0 when absent.
func (d *ProjectDialog) StepCount() int {
	if d.stepper == nil {
		return 0
	}
	return d.stepper.Count()
}

// goBack moves one step back, clamping at the first step.
func (d *ProjectDialog) goBack() {
	if d.stepper == nil {
		return
	}
	d.stepper.Back()
	d.refreshNav()
}

// goNext moves one step forward, clamping at the last step.
func (d *ProjectDialog) goNext() {
	if d.stepper == nil {
		return
	}
	d.stepper.Next()
	d.refreshNav()
}

// refreshNav enables Back only past the first step and Next only before the
// last step; Cancel/Create stay always available (Create validates all).
func (d *ProjectDialog) refreshNav() {
	if d.stepper == nil {
		return
	}
	active, count := d.stepper.ActiveStep(), d.stepper.Count()
	if d.back != nil {
		d.back.SetEnabled(active > 0)
	}
	if d.next != nil {
		d.next.SetEnabled(count > 0 && active < count-1)
	}
}

// showKind swaps the description label to the copy for the given use case
// and shows the server URL field only for the existing-server use case.
func (d *ProjectDialog) showKind(kind int) {
	if d.desc != nil && kind >= 0 && kind < len(projectKindDescriptions) {
		d.desc.SetText(projectKindDescriptions[kind])
	}
	if d.serverURL != nil {
		d.serverURL.SetVisible(kind == ProjectKindExistingServer)
	}
}

// browse opens the directory picker and writes the picked directory back
// into the path field. Cancel leaves the typed path untouched.
func (d *ProjectDialog) browse() {
	if d.pickDir == nil || d.path == nil {
		return
	}
	d.pickDir(d.ProjectPath(), func(picked string) {
		if strings.TrimSpace(picked) == "" {
			return
		}
		d.path.SetText(picked)
	})
}

// validate reports the first wizard-wide validation failure, or "" when the
// dialog may create.
func (d *ProjectDialog) validate() string {
	if d.named {
		return serverproject.BadName(d.ProjectPath())
	}
	if d.ProjectPath() == "" {
		return "Choose a directory for the new project."
	}
	if d.Kind() == ProjectKindExistingServer && d.ServerURL() == "" {
		return "Enter the server URL to connect to."
	}
	return ""
}

// create validates the whole wizard and fires OnCreate. Failures are
// reported in the status alert rather than passed through.
func (d *ProjectDialog) create() {
	if msg := d.validate(); msg != "" {
		d.setError(msg)
		return
	}
	if d.OnCreate != nil {
		d.OnCreate(d.Kind(), d.ProjectPath())
	}
}

// cancel restores the pre-wizard live theme and fires OnCancel.
func (d *ProjectDialog) cancel() {
	d.restoreTheme()
	if d.OnCancel != nil {
		d.OnCancel()
	}
}

// restoreTheme puts the designer's live theme back the way the wizard found
// it, discarding Theme-step edits.
func (d *ProjectDialog) restoreTheme() {
	if !d.hasBaseline {
		return
	}
	live := theme.Active()
	if live == nil {
		return
	}
	live.Tokens = d.baselineTheme
	theme.SetTheme(live)
}

// inRepository has the wizard ask for a folder of the server's repository instead of one on
// this machine. The project is for that server, so there is no kind to choose.
func (d *ProjectDialog) inRepository() {
	d.named = true
	for _, id := range []string{"project-dialog-kind", "project-dialog-desc", "project-dialog-browse"} {
		core.FindByID(d, id).Base().SetVisible(false)
	}
	core.FindByID(d, "project-dialog-subtitle").(*inputs.Label).SetText("What is it called?")
	d.path.SetLabel("Name")
	d.path.SetPlaceholder("lab-orders")
	d.path.SetHelperText("The project's folder in the repository of this server.")
}

// setRunning shows that the project is being created, which takes the server a moment.
func (d *ProjectDialog) setRunning(yes bool) {
	btn := core.FindByID(d, "project-dialog-create").(*inputs.Button)
	btn.SetEnabled(!yes)
	btn.SetText("Create")
	if yes {
		btn.SetText("Creating…")
	}
}

// setError surfaces a validation message in the status alert.
func (d *ProjectDialog) setError(msg string) {
	if d.status == nil {
		return
	}
	d.status.SetSeverity(inputs.NoticeError)
	d.status.SetBody(msg)
	d.status.Show()
}
