package cards

import (
	"strconv"
	"strings"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// columnEditorKinds is the Editor picker's option list; the index is the
// inputs.EditKind value (None, Text, Number, Choice, Bool).
var columnEditorKinds = []string{"None (read-only)", "Text", "Number", "Choice", "Checkbox"}

// ColumnEditorForm is the Editing card: it edits one column's
// inputs.CellEditor (kind, static options, number bounds, message, Required)
// and emits the whole value on every edit. Its layout lives in the glimmer
// file column_editor_form.glimmer.go; this sibling resolves the controls by
// their authored IDs. It knows nothing of garnish's props model.
//
// **invariant:** SetEditor never emits a change (the loading guard), so
// seeding the card cannot be mistaken for an edit.
// **invariant:** a blank Min / Max box writes HasMin / HasMax false, never a
// zero bound; a bound of 0 is typed.
// **invariant:** the card draws no Static / Data source switch: only a static
// list exists, and a one-segment switch would be a dead control.
type ColumnEditorForm struct {
	*core.BaseWidget

	kind       *inputs.ComboBox
	noEditor   hideableWidget
	optCard    hideableWidget
	options    *inputs.ChipInput
	fromCap    hideableWidget
	fromBox    *inputs.Container
	optionStrs *data.Strings
	optionRows *data.StringsRows
	hasList    bool // the column carries a value list: Choice options are read-only
	numCard    hideableWidget
	minIn      *inputs.TextInput
	maxIn      *inputs.TextInput
	stepIn     *inputs.TextInput
	message    *inputs.TextInput
	required   *inputs.Checkbox

	cur      inputs.CellEditor
	loading  bool
	changed  core.Publisher[inputs.CellEditor]
	onChange func(inputs.CellEditor)
}

// NewColumnEditorForm builds the card under id and resolves its controls.
func NewColumnEditorForm(id string) *ColumnEditorForm {
	f := &ColumnEditorForm{BaseWidget: core.NewBaseWidget(id)}
	f.Build()
	f.wire()
	return f
}

// SubscribeChanged registers fn for every edit; it receives the whole editor.
func (f *ColumnEditorForm) SubscribeChanged(fn func(inputs.CellEditor)) func() {
	return f.changed.Subscribe(fn)
}

// SetOnChange installs the one callback a host that embeds the card takes edits
// by (the column display form), beside the SubscribeChanged publisher.
func (f *ColumnEditorForm) SetOnChange(fn func(inputs.CellEditor)) { f.onChange = fn }

// publish tells the subscribers and the host callback about e.
func (f *ColumnEditorForm) publish(e inputs.CellEditor) {
	f.changed.Publish(e)
	if f.onChange != nil {
		f.onChange(e)
	}
}

// SetValueList tells the card whether the column carries a value list. With
// one, a Choice's options show read-only as chips with the caption "From the
// column's values" (the host keeps Options equal to the list); without one the
// static ChipInput edits them. It never emits a change.
func (f *ColumnEditorForm) SetValueList(has bool) {
	f.hasList = has
	f.syncOptions()
}

// syncOptions shows the read-only chips or the ChipInput; the chips follow the
// source, reloaded from the current options.
func (f *ColumnEditorForm) syncOptions() {
	if f.options != nil {
		f.options.SetVisible(!f.hasList)
	}
	if f.fromCap != nil {
		f.fromCap.SetVisible(f.hasList)
	}
	if w, ok := core.FindByID(f, "OptionsCaption").(hideableWidget); ok {
		w.SetVisible(!f.hasList)
	}
	if f.fromBox == nil {
		return
	}
	f.fromBox.SetVisible(f.hasList)
	f.OptionsFromSource()
	if f.hasList {
		f.optionStrs.SetAll(f.cur.Options)
	} else {
		f.optionStrs.SetAll(nil)
	}
}

// OptionsFromSource serves the read-only option chips: one row per option of the
// column's value list. The source is created on first use (Build's bindData asks
// for it before wire runs) and then only reloaded, so the chips follow the options.
func (f *ColumnEditorForm) OptionsFromSource() data.PagedSource[data.Row] {
	if f.optionRows == nil {
		f.optionStrs = data.NewStrings()
		f.optionRows = data.NewStringsRows(f.optionStrs)
	}
	return f.optionRows
}

// Editor is the card's current value.
func (f *ColumnEditorForm) Editor() inputs.CellEditor { return f.cur }

func (f *ColumnEditorForm) wire() {
	f.kind, _ = core.FindByID(f, "EditorKindCombo").(*inputs.ComboBox)
	f.noEditor, _ = core.FindByID(f, "NoEditorCaption").(hideableWidget)
	f.optCard, _ = core.FindByID(f, "OptionsCard").(hideableWidget)
	f.options, _ = core.FindByID(f, "OptionsChips").(*inputs.ChipInput)
	f.fromCap, _ = core.FindByID(f, "OptionsFromCaption").(hideableWidget)
	f.fromBox, _ = core.FindByID(f, "OptionsFromBox").(*inputs.Container)
	f.numCard, _ = core.FindByID(f, "NumberCard").(hideableWidget)
	f.minIn, _ = core.FindByID(f, "MinInput").(*inputs.TextInput)
	f.maxIn, _ = core.FindByID(f, "MaxInput").(*inputs.TextInput)
	f.stepIn, _ = core.FindByID(f, "StepInput").(*inputs.TextInput)
	f.message, _ = core.FindByID(f, "MessageInput").(*inputs.TextInput)
	f.required, _ = core.FindByID(f, "RequiredBox").(*inputs.Checkbox)

	if f.kind != nil {
		f.kind.Trigger().SetSize(theme.TextInputSizeSmall)
	}
}

// The handlers below are connected as wires in Build().

func (f *ColumnEditorForm) onKindPicked(ev inputs.ComboChangeEvent) { f.PickKind(ev.Index) }

func (f *ColumnEditorForm) onMinTyped(s string) {
	v, has := parseBound(s)
	f.edit(func(e *inputs.CellEditor) { e.Min, e.HasMin = v, has })
}

func (f *ColumnEditorForm) onMaxTyped(s string) {
	v, has := parseBound(s)
	f.edit(func(e *inputs.CellEditor) { e.Max, e.HasMax = v, has })
}

func (f *ColumnEditorForm) onStepTyped(s string) {
	v, has := parseBound(s)
	f.edit(func(e *inputs.CellEditor) {
		if has && v > 0 {
			e.Step = v
		} else {
			e.Step = 0
		}
	})
}

func (f *ColumnEditorForm) onMessageTyped(s string) {
	f.edit(func(e *inputs.CellEditor) { e.Message = s })
}

func (f *ColumnEditorForm) onRequiredToggled() {
	f.edit(func(e *inputs.CellEditor) { e.Required = f.required.Checked() })
}

// PickKind picks the editor kind as a user pick does: the settings of the old kind are dropped,
// so a column never keeps bounds under a Choice.
func (f *ColumnEditorForm) PickKind(i int) {
	if f.loading {
		return
	}
	next := inputs.CellEditor{Kind: inputs.EditKind(i)}
	f.SetEditor(next)
	f.publish(next)
}

// setOptions is the chip list's edit.
func (f *ColumnEditorForm) setOptions(vs []string) {
	f.edit(func(e *inputs.CellEditor) { e.Options = append([]string(nil), vs...) })
}

// parseBound reads a bound box: blank (or not a number) is no bound.
func parseBound(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

// edit applies fn to the working editor, refreshes the message preview and
// publishes the result unless the card is being seeded.
func (f *ColumnEditorForm) edit(fn func(*inputs.CellEditor)) {
	if f.loading {
		return
	}
	fn(&f.cur)
	f.syncPreview()
	f.publish(f.cur)
}

// SetEditor loads e into the controls without emitting a change.
func (f *ColumnEditorForm) SetEditor(e inputs.CellEditor) {
	f.loading = true
	defer func() { f.loading = false }()
	f.cur = e
	if f.kind != nil {
		f.kind.Selected = int(e.Kind)
	}
	if f.options != nil {
		f.options.SetValues(e.Options)
	}
	if f.minIn != nil {
		f.minIn.SetText(boundText(e.Min, e.HasMin))
	}
	if f.maxIn != nil {
		f.maxIn.SetText(boundText(e.Max, e.HasMax))
	}
	if f.stepIn != nil {
		f.stepIn.SetText(boundText(e.Step, e.Step > 0))
	}
	if f.message != nil {
		f.message.SetText(e.Message)
	}
	if f.required != nil {
		f.required.SetChecked(e.Required)
	}
	f.syncRows()
	f.syncOptions()
	f.syncPreview()
}

func boundText(v float64, has bool) string {
	if !has {
		return ""
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// syncRows shows the rows the current kind uses.
func (f *ColumnEditorForm) syncRows() {
	k := f.cur.Kind
	show := func(w hideableWidget, on bool) {
		if w != nil {
			w.SetVisible(on)
		}
	}
	show(f.noEditor, k == inputs.EditNone)
	show(f.optCard, k == inputs.EditChoice)
	show(f.numCard, k == inputs.EditNumber)
	if f.message != nil {
		f.message.SetVisible(k != inputs.EditNone && k != inputs.EditBool)
	}
	if f.required != nil {
		f.required.SetVisible(k != inputs.EditNone && k != inputs.EditBool)
	}
}

// syncPreview sets the message box's placeholder to the default refusal
// CellEditor.Check would show for the current settings.
func (f *ColumnEditorForm) syncPreview() {
	if f.message != nil {
		f.message.SetPlaceholder(defaultEditorMessage(f.cur))
	}
}

// defaultEditorMessage is the message Check shows with no custom Message: the
// bound or step refusal for a Number, the list refusal for a Choice,
// "Required" otherwise when Required is set.
func defaultEditorMessage(e inputs.CellEditor) string {
	probe := e
	probe.Message = ""
	switch e.Kind {
	case inputs.EditNumber:
		var bad []string
		if e.HasMin {
			bad = append(bad, strconv.FormatFloat(e.Min-1, 'f', -1, 64))
		}
		if e.HasMax {
			bad = append(bad, strconv.FormatFloat(e.Max+1, 'f', -1, 64))
		}
		if e.Step > 0 {
			base := 0.0
			if e.HasMin {
				base = e.Min
			}
			bad = append(bad, strconv.FormatFloat(base+e.Step/2, 'f', -1, 64))
		}
		for _, b := range bad {
			if msg, ok := probe.Check(b); !ok {
				return msg
			}
		}
		if msg, ok := probe.Check("x"); !ok {
			return msg
		}
	case inputs.EditChoice:
		if msg, ok := probe.Check("\x00"); !ok {
			return msg
		}
	}
	if e.Required {
		msg, _ := probe.Check("")
		return msg
	}
	return ""
}
