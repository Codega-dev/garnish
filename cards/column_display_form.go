package cards

import (
	"fmt"
	"sort"
	"strings"

	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// ColumnValueIcon is one per-value entry the form edits: the cell value it
// stands in for, the icon name drawn in its place ("" = no icon, the cell
// shows its text), the optional colour tinting it (Icon cells), the words
// shown for it (Label, "" = the value) and its status Tone (chip cells). From
// is the marker the row shows for where the entry came from ("schema", "data",
// "suggested", ...) and Unmapped marks a value the file lacks: such a row
// shows no editors, only its Map / Add to list button. Pure data — the form
// never imports the designer's document types.
type ColumnValueIcon struct {
	Value    string
	Icon     string
	Color    theme.ColorValue // zero = the column's text tone
	Label    string
	Tone     inputs.Tone
	From     string
	Unmapped bool
}

// ColumnValuesReadout is the Values card's "Values from" read-out the host
// computes from the column's field kind: one line, an optional notice under
// it, and the buttons that apply. The form shows it and nothing else; it owns
// no rule about which source a column has.
type ColumnValuesReadout struct {
	Visible         bool   // the column has a value source at all (false hides the card)
	ReadoutOnly     bool   // a relation: the read-out shows for every cell type, with no rows
	Line            string // the text after "Values from"
	Notice          string // a caption under the line ("" = none)
	Suggest         bool   // "Suggest from data"
	SuggestDisabled bool   // a scan is running
	Confirm         bool   // "Confirm N values"
	ConfirmLabel    string
	Discard         bool
	Rescan          bool
	Removable       bool // rows carry "Remove from list" (the confirmed list is the author's)
}

// iconCellType is the CellType pick that draws an icon per value instead of
// text. It is a choice in the wizard, not a CellType stored on the column:
// glimmer draws the icons from ValueIcons alone.
const iconCellType = "Icon"

// statusChipCellType is the CellType pick that draws each value as a status chip
// (TreeColumn.ValueStyle Chip). A wizard choice like Icon, never stored.
const statusChipCellType = "Status chip"

// richTextCellType is the CellType pick that draws several row fields on one
// line (TreeColumn.TextParts). Like "Icon" it is a choice in the wizard, not a
// stored CellType: the parts alone make the cell.
const richTextCellType = "Rich text"

// textPartStyleOptions is the Style picker's option list; the index is the
// glimmer inputs.TextPartStyle value.
var textPartStyleOptions = []string{"Body", "Strong", "Muted", "Caption"}

// ColumnTextPart is one run of a Rich text cell the form edits. Style is the
// option name ("Body" / "Strong" / "Muted" / "Caption"). Pure data.
type ColumnTextPart struct {
	Field     string
	Style     string
	Separator string
}

// ColumnDisplayValues seeds a ColumnDisplayForm with a column's current display
// settings. AlignmentRadio is 0=Auto / 1=Left / 2=Center / 3=Right. Sizing is
// one of "Auto" / "Content" / "Fixed" / "Stretch" (empty reads as "Auto").
type ColumnDisplayValues struct {
	Binding        string // read-only "feeds from" field name; "" = unbound
	Header         string
	CellType       string
	CellTypes      []string          // the cell-type options the picker offers
	IconValues     []string          // the known values to list one row per value, in order
	ValueIcons     []ColumnValueIcon // the current per-value entries
	AlignmentRadio int
	Sizing         string
	Aggregate      string // one of columnAggregateOptions; "" reads as "None"
	Width          int
	Flex           int
	MinWidth       int
	MaxWidth       int
	Sortable       bool
	Resizable      bool
	ShowHeader     bool // false hides the column's header cell (TreeColumn.HideTitle)
	RowIcon        bool // true paints the value icons as each row's leading icon (TreeColumn.RowIcon)

	// OptionScopeFields are the fields this column's option list can be narrowed
	// by; empty means the column has no narrowable option list (it isn't a
	// relation, or the related table classifies nothing), and the whole control
	// hides. OptionScopeValues are the values of the currently chosen field.
	// OptionScopeField/OptionScopeValue are the current pick; both empty = offer
	// every row.
	OptionScopeFields []string
	OptionScopeField  string
	OptionScopeValues []string
	OptionScopeValue  string

	// CellWidget names the catalog widget the column's cells render when
	// CellType is "Widget" ("" = none chosen yet); CellWidgets are the names
	// the picker offers (empty reads as the catalog offer — every widget with
	// at least one bindable field). CellProps maps one of the widget's
	// bindable fields to a row field; CellPropNames are the widget's bindable
	// fields (empty reads them from the catalog) and CellFields are the row
	// fields a prop can map to.
	CellWidget    string
	CellWidgets   []string
	CellProps     map[string]string
	CellPropNames []string
	CellFields    []string

	// TextParts are the Rich text cell's runs, in order. PartFields are the row
	// fields a part can read, and PartSample is the first preview row (field →
	// display string; nil = none, the preview shows field names instead).
	TextParts  []ColumnTextPart
	PartFields []string
	PartSample map[string]string

	// Editor is the column's cell editor; the zero value is read-only.
	Editor inputs.CellEditor

	// Readout is the Values card's "Values from" read-out; nil keeps the
	// legacy card (rows only, shown for the Icon cell type).
	Readout *ColumnValuesReadout
	// HasValueList reports that the column carries a value list, so the
	// Editing card shows a Choice's options read-only.
	HasValueList bool
}

// optionScopeAny is the option-scope field picker's first entry: no restriction.
// It is a real choice in the list rather than a cleared control, so "every row"
// reads as a decision instead of an empty box.
const optionScopeAny = "(all rows)"

// widgetCellType is the CellType pick that renders the column through a
// catalog widget bound to row fields (models.ColumnBinding.CellTemplate)
// instead of a CellType hook cell. The widget picker and its prop → field
// mapping list show only for this pick — any other cell type has no widget
// whose props could be mapped.
const widgetCellType = "Widget"

// ColumnDisplayChange is one field edit the form emits. Field is the semantic
// name ("Header" / "CellType" / "AlignmentRadio" / "Sizing" / "Aggregate" /
// "Width" / "Flex" / "MinWidth" / "MaxWidth" / "Sortable" / "Resizable" / "ShowHeader" / "RowIcon" /
// "CellWidget" / "CellProps" / "ValueIcons" / "TextParts" / "Editor" (an inputs.CellEditor, the whole value)); Value is a string, an int (AlignmentRadio 0..3,
// Width, Flex, MinWidth, MaxWidth), a bool, or (for CellProps) the full
// prop → field map, or (for ValueIcons) the full []ColumnValueIcon list, or (for TextParts) the full []ColumnTextPart list.
// The host maps these onto its own persistence.
type ColumnDisplayChange struct {
	Field string
	Value any
}

// columnSizingOptions is the Sizing picker's option list, in the order the
// combo shows them. Index maps to the string value the form emits.
var columnSizingOptions = []string{"Auto", "Content", "Fixed", "Stretch"}

// columnAggregateOptions is the Total picker's option list, in the order the
// combo shows them. Index maps to the string value the form emits; "None" is
// the stored absence of an aggregate (TreeColumn.Aggregate == AggregateNone).
var columnAggregateOptions = []string{"None", "Sum", "Count", "Average", "Min", "Max"}

// hideableWidget is a form field the form shows or hides as the chosen cell
// type changes.
type hideableWidget interface {
	core.Widget
	SetVisible(bool)
}

// ColumnDisplayForm is the per-column display-settings form shown in the
// Display step's popover. Its layout lives in the hand-editable glimmer file
// column_display_form.glimmer.go; this sibling resolves the controls by their
// authored IDs and turns each edit into a ColumnDisplayChange. It knows nothing
// about garnish's props model — it emits generic changes — so it can be lifted
// into glimmer unchanged (rename the package).
//
// **invariant:** SetValues never emits a ColumnDisplayChange (the loading guard
// suppresses the controls' change events), so seeding the form can't be mistaken
// for a user edit.
type ColumnDisplayForm struct {
	*core.BaseWidget

	header         *inputs.TextInput
	cellType       *inputs.ComboBox
	cellTypes      *data.Strings
	cellWidgetCard hideableWidget
	cellWidget     *inputs.ComboBox
	cellPropsBox   *inputs.Container
	cellPropsAdd   *inputs.Button
	cellWidgets    []string          // picker options, parallel to the widget combo
	cellPropNames  []string          // bindable fields of the picked widget
	cellFields     []string          // row fields a prop can map to
	cellProps      map[string]string // prop → field, the working copy
	valueIconCard  hideableWidget
	rowIconCard    hideableWidget
	rowIconCheck   *inputs.Checkbox
	valueIconsBox  *inputs.Container
	valuesFrom     []core.Widget // the read-out's title, line and notice
	valuesLine     *inputs.Label
	valuesNotice   *inputs.Label
	valuesButtons  hideableWidget
	valuesSuggest  *inputs.Button
	valuesConfirm  *inputs.Button
	valuesDiscard  *inputs.Button
	valuesRescan   *inputs.Button
	readout        *ColumnValuesReadout
	cellTypeName   string                  // the cell type the card last followed
	chipStyle      bool                    // the rows draw a Status chip (no colour swatch)
	rowIcon        bool                    // the value icons lead each row (no colour swatch)
	previews       map[string]*inputs.Chip // each row's preview chip, by value
	iconValues     []string                // known values, in the order the wizard gives them
	valueIcons     []ColumnValueIcon       // working copy, known first then stored-unknown
	textPartsCard  hideableWidget
	textPartsBox   *inputs.Container
	textPartsAdd   *inputs.Button
	partsPreview   *inputs.Tree
	textParts      []ColumnTextPart  // working copy
	partFields     []string          // row fields a part can read
	partSample     map[string]string // the preview row, nil = none
	binding        string            // the column's bound field
	scopeCard      hideableWidget
	scopeField     *inputs.ComboBox
	scopeValue     *inputs.ComboBox
	scopeFields    []string // parallel to scopeField's options, minus the leading "any"

	align     *inputs.ButtonGroup
	sizing    *inputs.ComboBox
	total     *inputs.ComboBox
	width     *inputs.NumberInput
	flex      *inputs.NumberInput
	minWidth  *inputs.NumberInput
	maxWidth  *inputs.NumberInput
	sortable  *inputs.ButtonGroup
	resizable *inputs.ButtonGroup
	showHdr   *inputs.ButtonGroup

	editor *ColumnEditorForm

	loading bool
	changed core.Publisher[ColumnDisplayChange]
}

// NewColumnDisplayForm builds the form and resolves its controls.
func NewColumnDisplayForm() *ColumnDisplayForm {
	f := &ColumnDisplayForm{BaseWidget: core.NewBaseWidget("column-display-form")}
	f.Build()
	f.wire()
	return f
}

// SubscribeChanged registers fn for every field edit; returns an unsubscribe.
func (f *ColumnDisplayForm) SubscribeChanged(fn func(ColumnDisplayChange)) func() {
	return f.changed.Subscribe(fn)
}

func (f *ColumnDisplayForm) emit(field string, val any) {
	if f.loading {
		return
	}
	f.changed.Publish(ColumnDisplayChange{Field: field, Value: val})
}

// wire resolves the controls Build() created (by their authored IDs) and
// subscribes each to publish a ColumnDisplayChange.
func (f *ColumnDisplayForm) wire() {
	f.header, _ = core.FindByID(f, "HeaderInput").(*inputs.TextInput)
	f.cellType, _ = core.FindByID(f, "CellTypeCombo").(*inputs.ComboBox)
	f.cellTypes = data.NewStrings()
	if f.cellType != nil {
		f.cellType.SetSource(f.cellTypes)
	}
	f.cellWidgetCard, _ = core.FindByID(f, "CellWidgetCard").(hideableWidget)
	f.cellWidget, _ = core.FindByID(f, "CellWidgetCombo").(*inputs.ComboBox)
	f.cellPropsBox, _ = core.FindByID(f, "CellPropsBox").(*inputs.Container)
	f.cellPropsAdd, _ = core.FindByID(f, "CellPropsAdd").(*inputs.Button)
	f.valueIconCard, _ = core.FindByID(f, "ValueIconCard").(hideableWidget)
	f.rowIconCard, _ = core.FindByID(f, "RowIconCard").(hideableWidget)
	f.rowIconCheck, _ = core.FindByID(f, "RowIconCheck").(*inputs.Checkbox)
	f.valueIconsBox, _ = core.FindByID(f, "ValueIconBox").(*inputs.Container)
	f.wireValues()
	f.textPartsCard, _ = core.FindByID(f, "TextPartsCard").(hideableWidget)
	f.textPartsBox, _ = core.FindByID(f, "TextPartsBox").(*inputs.Container)
	f.textPartsAdd, _ = core.FindByID(f, "TextPartsAdd").(*inputs.Button)
	// The live preview is declared in Build(); resolve it here.
	f.partsPreview, _ = core.FindByID(f, "TextPartsPreview").(*inputs.Tree)
	// The Editing card is a widget of its own, declared in Build().
	f.editor, _ = core.FindByID(f, "column-editor-form").(*ColumnEditorForm)
	if f.editor != nil {
		f.editor.SetStyle(nil)
		f.editor.Hints.Min.W, f.editor.Hints.Max.W = 0, 0 // the host's width rules
		f.editor.SetOnChange(func(e inputs.CellEditor) { f.emit("Editor", e) })
	}
	if f.textPartsAdd != nil {
		f.textPartsAdd.SubscribeClicked(func() { f.addTextPart() })
	}
	if f.partsPreview != nil {
		f.partsPreview.SetDense(true)
		f.partsPreview.SetFixedSize(0, theme.Active().Tokens.Space(8))
	}
	if f.cellWidget != nil {
		f.cellWidget.Trigger().SetSize(theme.TextInputSizeSmall)
	}
	f.scopeCard, _ = core.FindByID(f, "OptionScopeCard").(hideableWidget)
	f.scopeField, _ = core.FindByID(f, "OptionScopeFieldCombo").(*inputs.ComboBox)
	f.scopeValue, _ = core.FindByID(f, "OptionScopeValueCombo").(*inputs.ComboBox)
	for _, c := range []*inputs.ComboBox{f.scopeField, f.scopeValue} {
		if c != nil {
			c.Trigger().SetSize(theme.TextInputSizeSmall)
		}
	}
	f.align, _ = core.FindByID(f, "AlignmentRadio").(*inputs.ButtonGroup)
	f.sizing, _ = core.FindByID(f, "SizingCombo").(*inputs.ComboBox)
	f.total, _ = core.FindByID(f, "TotalCombo").(*inputs.ComboBox)
	f.width, _ = core.FindByID(f, "WidthInput").(*inputs.NumberInput)
	f.flex, _ = core.FindByID(f, "FlexInput").(*inputs.NumberInput)
	f.minWidth, _ = core.FindByID(f, "MinWidthInput").(*inputs.NumberInput)
	f.maxWidth, _ = core.FindByID(f, "MaxWidthInput").(*inputs.NumberInput)

	// Config the declarative glimmer file can't carry (the round-trip schema
	// drops these on re-emit, so they live here instead): the combo's compact
	// trigger (a chained Trigger().SetSize call), the segmented control's
	// options, and each NumberInput's size + range.
	if f.cellType != nil {
		f.cellType.Trigger().SetSize(theme.TextInputSizeSmall)
	}
	if f.sizing != nil {
		f.sizing.Trigger().SetSize(theme.TextInputSizeSmall)
	}
	if f.total != nil {
		f.total.Trigger().SetSize(theme.TextInputSizeSmall)
	}
	for _, n := range []*inputs.NumberInput{f.width, f.minWidth, f.maxWidth} {
		if n != nil {
			n.SetSize(theme.TextInputSizeSmall)
			n.SetRange(0, 4000)
		}
	}
	if f.flex != nil {
		f.flex.SetSize(theme.TextInputSizeSmall)
		f.flex.SetRange(0, 100)
	}
	f.sortable, _ = core.FindByID(f, "SortableSwitch").(*inputs.ButtonGroup)
	f.resizable, _ = core.FindByID(f, "ResizableSwitch").(*inputs.ButtonGroup)
	f.showHdr, _ = core.FindByID(f, "ShowHeaderSwitch").(*inputs.ButtonGroup)

	if f.header != nil {
		f.header.SubscribeChanged(func(s string) { f.emit("Header", s) })
	}
	if f.cellType != nil {
		f.cellType.SubscribeChanged(func(ev inputs.ComboChangeEvent) {
			f.emit("CellType", ev.Value)
			f.applyCellWidgetVisibility(ev.Value)
			f.applyValueIconVisibility(ev.Value)
			f.applyTextPartsVisibility(ev.Value)
		})
	}
	if f.cellWidget != nil {
		f.cellWidget.SubscribeChanged(func(ev inputs.ComboChangeEvent) {
			f.onCellWidgetPicked(ev.Value)
		})
	}
	if f.cellPropsAdd != nil {
		f.cellPropsAdd.SubscribeClicked(func() { f.addCellPropRow() })
	}
	if f.scopeField != nil {
		f.scopeField.SubscribeChanged(func(ev inputs.ComboChangeEvent) {
			// Picking a different classification invalidates the value beside it,
			// so the pair is cleared and re-offered together — a stale value would
			// name a field the new one doesn't have and filter the list to nothing.
			field := ""
			if ev.Value != optionScopeAny {
				field = ev.Value
			}
			f.emit("OptionScopeField", field)
			f.emit("OptionScopeValue", "")
		})
	}
	if f.scopeValue != nil {
		f.scopeValue.SubscribeChanged(func(ev inputs.ComboChangeEvent) { f.emit("OptionScopeValue", ev.Value) })
	}
	if f.align != nil {
		f.align.SubscribeChanged(func(i int) {
			if i >= 0 {
				f.emit("AlignmentRadio", i)
			}
		})
	}
	if f.sizing != nil {
		f.sizing.SubscribeChanged(func(ev inputs.ComboChangeEvent) {
			f.emit("Sizing", ev.Value)
			f.applySizingVisibility(ev.Value)
		})
	}
	if f.total != nil {
		f.total.SubscribeChanged(func(ev inputs.ComboChangeEvent) { f.onTotalPicked(ev.Value) })
	}
	if f.width != nil {
		f.width.SubscribeChanged(func(v float64) { f.emit("Width", int(v)) })
	}
	if f.flex != nil {
		f.flex.SubscribeChanged(func(v float64) { f.emit("Flex", int(v)) })
	}
	if f.minWidth != nil {
		f.minWidth.SubscribeChanged(func(v float64) { f.emit("MinWidth", int(v)) })
	}
	if f.maxWidth != nil {
		f.maxWidth.SubscribeChanged(func(v float64) { f.emit("MaxWidth", int(v)) })
	}
	if f.sortable != nil {
		f.sortable.SubscribeChanged(func(idx int) { f.emit("Sortable", idx == 1) })
	}
}

// onResizable is the Resizable switch's change: the switch reads Off = 0,
// On = 1, so the emit is the pick's index compared to 1.
func (f *ColumnDisplayForm) onResizable(idx int) {
	f.emit("Resizable", idx == 1)
}

// onShowHeader is the Show header switch's change: the pick emits ShowHeader
// and the Header input's helper text follows the header's visibility.
func (f *ColumnDisplayForm) onShowHeader(idx int) {
	f.emit("ShowHeader", idx == 1)
	f.applyHeaderHelper(idx == 1)
}

// onRowIcon is the Row icon checkbox's change: the tick emits RowIcon and the
// value rows re-stamp, so each row's Colour swatch hides while the icons lead
// the rows (the entry's Tone paints them instead of the swatch).
func (f *ColumnDisplayForm) onRowIcon(on bool) {
	f.rowIcon = on
	f.emit("RowIcon", on)
	f.rebuildValueIconRows()
}

// onRowIconChanged is the Row icon checkbox's change wire: the checkbox emits
// its ticked indices, and the tick's presence is the pick.
func (f *ColumnDisplayForm) onRowIconChanged(v []int) {
	f.onRowIcon(len(v) > 0)
}

// SetValues loads a column's current settings into the controls without
// emitting changes (the loading guard suppresses the change events setters fire).
func (f *ColumnDisplayForm) SetValues(v ColumnDisplayValues) {
	f.loading = true
	defer func() { f.loading = false }()

	if f.header != nil {
		f.header.SetText(v.Header)
	}
	if f.cellType != nil {
		f.cellTypes.SetAll(v.CellTypes)
		idx := indexOfString(v.CellTypes, v.CellType)
		if idx < 0 {
			idx = 0
		}
		f.cellType.Selected = idx
	}
	f.setCellTemplate(v.CellWidgets, v.CellWidget, v.CellPropNames, v.CellFields, v.CellProps)
	f.readout = v.Readout
	f.rowIcon = v.RowIcon
	f.setValueIcons(v.IconValues, v.ValueIcons)
	f.setTextParts(v.Binding, v.PartFields, v.PartSample, v.TextParts)
	if f.editor != nil {
		f.editor.SetValueList(v.HasValueList)
		f.editor.SetEditor(v.Editor)
	}
	// Visibility follows the pick the combo actually shows: a CellType the
	// vocabulary doesn't offer lands on the first option (see above), so an
	// unset type with "Widget" leading the menu still opens the widget card.
	cellType := v.CellType
	if indexOfString(v.CellTypes, cellType) < 0 {
		if len(v.CellTypes) > 0 {
			cellType = v.CellTypes[0]
		} else {
			cellType = ""
		}
	}
	f.applyCellWidgetVisibility(cellType)
	f.applyValueIconVisibility(cellType)
	f.applyTextPartsVisibility(cellType)
	f.SetOptionScope(v.OptionScopeFields, v.OptionScopeValues, v.OptionScopeField, v.OptionScopeValue)
	if f.align != nil {
		f.align.SetActive(v.AlignmentRadio)
	}
	sizing := v.Sizing
	if sizing == "" {
		sizing = "Auto"
	}
	if f.sizing != nil {
		idx := indexOfString(columnSizingOptions, sizing)
		if idx < 0 {
			idx = 0
		}
		f.sizing.Selected = idx
	}
	aggregate := v.Aggregate
	if aggregate == "" {
		aggregate = "None"
	}
	if f.total != nil {
		idx := indexOfString(columnAggregateOptions, aggregate)
		if idx < 0 {
			idx = 0
		}
		f.total.Selected = idx
	}
	if f.width != nil {
		f.width.SetValue(float64(v.Width))
	}
	if f.flex != nil {
		f.flex.SetValue(float64(v.Flex))
	}
	if f.minWidth != nil {
		f.minWidth.SetValue(float64(v.MinWidth))
	}
	if f.maxWidth != nil {
		f.maxWidth.SetValue(float64(v.MaxWidth))
	}
	f.applySizingVisibility(sizing)
	if f.sortable != nil {
		f.sortable.SetSwitchOn(v.Sortable)
	}
	if f.resizable != nil {
		f.resizable.SetSwitchOn(v.Resizable)
	}
	if f.showHdr != nil {
		f.showHdr.SetSwitchOn(v.ShowHeader)
	}
	if f.rowIconCheck != nil {
		f.rowIconCheck.SetChecked(v.RowIcon)
	}
	f.applyHeaderHelper(v.ShowHeader)
}

// hiddenHeaderHelper is the Header input's helper text while the header cell
// is hidden: the text still names the column, in the filter bar.
const hiddenHeaderHelper = "Names the column in filters"

// applyHeaderHelper explains what the Header text is for once its header cell
// is hidden, and clears the note when the header shows.
func (f *ColumnDisplayForm) applyHeaderHelper(shown bool) {
	if f.header == nil {
		return
	}
	if shown {
		f.header.SetHelperText("")
	} else {
		f.header.SetHelperText(hiddenHeaderHelper)
	}
}

// SetOptionScope re-seeds just the option-scope pair — which classifying fields
// are offered, the values of the chosen one, and the current pick — leaving the
// rest of the form alone. The host calls it after a field change, because
// choosing a different classification changes which values exist and only the
// host knows the schema.
//
// The loading guard is saved and restored rather than cleared, so calling this
// from inside SetValues doesn't un-guard the setters that follow it there.
func (f *ColumnDisplayForm) SetOptionScope(fields, values []string, field, value string) {
	prev := f.loading
	f.loading = true
	defer func() { f.loading = prev }()

	f.scopeFields = fields
	if f.scopeField != nil {
		f.scopeField.SetOptions(append([]string{optionScopeAny}, fields...))
		// 0 is "(all rows)", so every real field sits one along; a miss (-1)
		// lands on it, which is the right reading of "narrowed by nothing".
		f.scopeField.Selected = indexOfString(fields, field) + 1
	}
	if f.scopeValue != nil {
		f.scopeValue.SetOptions(values)
		idx := indexOfString(values, value)
		if idx < 0 {
			idx = 0
		}
		f.scopeValue.Selected = idx
	}
	f.applyOptionScopeVisibility(len(fields) > 0, field != "")
}

// applyOptionScopeVisibility hides the option-scope control for a column that
// has no option list to narrow, and hides the value picker until a field is
// chosen — an "is <value>" with nothing on its left is a control that can't
// mean anything yet.
func (f *ColumnDisplayForm) applyOptionScopeVisibility(narrowable, fieldPicked bool) {
	if f.scopeCard != nil {
		f.scopeCard.SetVisible(narrowable)
	}
	if f.scopeValue != nil {
		f.scopeValue.SetVisible(narrowable && fieldPicked)
	}
}

// applySizingVisibility hides the width/flex controls the chosen sizing mode
// doesn't read, rather than showing a field that silently does nothing: Width
// is the basis only for Fixed, and Flex only weights the columns that grow.
// Min/Max clamp every mode, so they always show.
func (f *ColumnDisplayForm) applySizingVisibility(sizing string) {
	if f.width != nil {
		f.width.SetVisible(sizing == "Fixed")
	}
	if f.flex != nil {
		f.flex.SetVisible(sizing == "Auto" || sizing == "Stretch")
	}
}

// applyCellWidgetVisibility shows the widget picker and its prop-mapping list
// only for the "Widget" cell type — any other cell type has no widget whose
// props could be mapped, so the card would be a control that can't mean
// anything yet.
func (f *ColumnDisplayForm) applyCellWidgetVisibility(cellType string) {
	if f.cellWidgetCard != nil {
		f.cellWidgetCard.SetVisible(cellType == widgetCellType)
	}
}

// applyValueIconVisibility shows the Values card for the "Icon" and "Status
// chip" cell types — any other cell type draws text or a widget, so the rows
// would be controls that can't mean anything yet. A relation column's
// read-out shows for every cell type (it says why the value cell types are
// not offered), and a column with no value source hides the card.
func (f *ColumnDisplayForm) applyValueIconVisibility(cellType string) {
	f.cellTypeName = cellType
	chip := cellType == statusChipCellType
	valueCell := cellType == iconCellType || chip
	show, rows := valueCell, true
	if r := f.readout; r != nil {
		show = r.Visible && (r.ReadoutOnly || valueCell)
		rows = !r.ReadoutOnly
	}
	if f.valueIconCard != nil {
		f.valueIconCard.SetVisible(show)
	}
	if f.rowIconCard != nil {
		f.rowIconCard.SetVisible(show && rows)
	}
	if f.valueIconsBox != nil {
		f.valueIconsBox.SetVisible(rows)
	}
	f.applyReadout()
	if chip != f.chipStyle {
		f.chipStyle = chip
		f.rebuildValueIconRows()
	}
}

// wireValues resolves the read-out controls and subscribes the buttons.
func (f *ColumnDisplayForm) wireValues() {
	for _, id := range []string{"ValuesFromTitle", "ValuesFromLine", "ValuesNotice"} {
		if w := core.FindByID(f, id); w != nil {
			f.valuesFrom = append(f.valuesFrom, w)
		}
	}
	f.valuesLine, _ = core.FindByID(f, "ValuesFromLine").(*inputs.Label)
	f.valuesNotice, _ = core.FindByID(f, "ValuesNotice").(*inputs.Label)
	f.valuesButtons, _ = core.FindByID(f, "ValuesButtons").(hideableWidget)
	f.valuesSuggest, _ = core.FindByID(f, "ValuesSuggest").(*inputs.Button)
	f.valuesConfirm, _ = core.FindByID(f, "ValuesConfirm").(*inputs.Button)
	f.valuesDiscard, _ = core.FindByID(f, "ValuesDiscard").(*inputs.Button)
	f.valuesRescan, _ = core.FindByID(f, "ValuesRescan").(*inputs.Button)
}

// The read-out buttons are connected as wires in Build(); each hands the host
// its event (the host owns the list and the scans).
func (f *ColumnDisplayForm) onValuesSuggest() { f.emit("ValuesSuggest", nil) }
func (f *ColumnDisplayForm) onValuesConfirm() { f.emit("ValuesConfirm", nil) }
func (f *ColumnDisplayForm) onValuesDiscard() { f.emit("ValuesDiscard", nil) }
func (f *ColumnDisplayForm) onValuesRescan()  { f.emit("ValuesRescan", nil) }

// SetEditor re-seeds the Editing card (and whether the column has a value
// list) without emitting a change: the host calls it after it rewrote Options.
func (f *ColumnDisplayForm) SetEditor(e inputs.CellEditor, hasList bool) {
	if f.editor == nil {
		return
	}
	f.editor.SetValueList(hasList)
	f.editor.SetEditor(e)
}

// SetValuesReadout replaces the read-out without emitting a change.
func (f *ColumnDisplayForm) SetValuesReadout(r ColumnValuesReadout) {
	f.readout = &r
	f.applyValueIconVisibility(f.cellTypeName)
}

// SetValueRows re-seeds the value rows without emitting a change: known are
// the values the source fixes, in order; rows are the entries (including
// Unmapped ones), listed after the known values when not among them.
func (f *ColumnDisplayForm) SetValueRows(known []string, rows []ColumnValueIcon) {
	was := f.loading
	f.loading = true
	defer func() { f.loading = was }()
	f.setValueIcons(known, rows)
}

// applyReadout draws the read-out: the line, the notice, and only the buttons
// the host named. Without a read-out the whole block is hidden.
func (f *ColumnDisplayForm) applyReadout() {
	r := f.readout
	for _, w := range f.valuesFrom {
		if h, ok := w.(hideableWidget); ok {
			h.SetVisible(r != nil)
		}
	}
	if r == nil {
		if f.valuesButtons != nil {
			f.valuesButtons.SetVisible(false)
		}
		return
	}
	if f.valuesLine != nil {
		f.valuesLine.Text = r.Line
	}
	if f.valuesNotice != nil {
		f.valuesNotice.Text = r.Notice
		f.valuesNotice.SetVisible(r.Notice != "")
	}
	show := func(b *inputs.Button, on bool) {
		if b != nil {
			b.SetVisible(on)
		}
	}
	show(f.valuesSuggest, r.Suggest)
	if f.valuesSuggest != nil {
		f.valuesSuggest.SetEnabled(!r.SuggestDisabled)
	}
	show(f.valuesConfirm, r.Confirm)
	if f.valuesConfirm != nil && r.ConfirmLabel != "" {
		f.valuesConfirm.Text = r.ConfirmLabel
	}
	show(f.valuesDiscard, r.Discard)
	show(f.valuesRescan, r.Rescan)
	if f.valuesButtons != nil {
		f.valuesButtons.SetVisible(r.Suggest || r.Confirm || r.Discard || r.Rescan)
	}
}

// setValueIcons re-seeds just the per-value rows — the known values in the
// source's order, then any stored entry whose value is not known, so it is
// never silently dropped — leaving the rest of the form alone.
func (f *ColumnDisplayForm) setValueIcons(values []string, icons []ColumnValueIcon) {
	f.iconValues = append([]string(nil), values...)
	byValue := map[string]ColumnValueIcon{}
	var unknown []string
	for _, e := range icons {
		if _, seen := byValue[e.Value]; seen {
			continue
		}
		byValue[e.Value] = e
		if indexOfString(values, e.Value) < 0 {
			unknown = append(unknown, e.Value)
		}
	}
	merged := make([]ColumnValueIcon, 0, len(values)+len(unknown))
	for _, v := range values {
		e := byValue[v]
		e.Value = v
		merged = append(merged, e)
	}
	for _, v := range unknown {
		merged = append(merged, byValue[v])
	}
	f.valueIcons = merged
	f.rebuildValueIconRows()
}

// rebuildValueIconRows re-stamps the per-value icon list from the working
// copy, one row per entry in display order (known values first, then stored
// unknowns). The host is stamped: rows arrive through SetSource over the
// ordered values, one template instance per value (see
// valueIconRowTemplate), so this owns no composition.
func (f *ColumnDisplayForm) rebuildValueIconRows() {
	if f.valueIconsBox == nil {
		return
	}
	f.previews = map[string]*inputs.Chip{}
	vals := make([]string, 0, len(f.valueIcons))
	for _, e := range f.valueIcons {
		vals = append(vals, e.Value)
	}
	f.valueIconsBox.SetSource(data.NewStringsRows(data.NewStrings(vals...)), f.valueIconRowTemplate())
}

// valueIconRowTemplate is the ValueIconBox item template: one stamped instance
// per value in display order (the source carries the ordered values, so
// construction order is the row order). A mapped row has two lines: the raw
// value, its Label box, Icon picker, Tone combo (every tone as its own chip)
// and, for an Icon column, a Colour swatch — hidden while the Row icon checkbox
// is on, since the entry's Tone paints the row's leading icon instead; then the
// live preview chip, the From marker and the row's buttons. An Unmapped row has
// no editors: the value, a neutral preview, its From marker and Map / Add to
// list.
func (f *ColumnDisplayForm) valueIconRowTemplate() inputs.ItemTemplate {
	seq := 0
	return func() (core.Widget, func(data.Row)) {
		idx := seq
		seq++
		row := NewColumnValueRow(fmt.Sprintf("ValueIconRow%d", idx))
		done := false
		return row, func(r data.Row) {
			if done {
				return
			}
			done = true
			row.Bind(f, r.Label)
			if f.rowIcon {
				row.swatch.SetVisible(false)
			}
		}
	}
}

// valueIconFor returns the working icon for value, or "" when it has none.
func (f *ColumnDisplayForm) valueIconFor(value string) string {
	for _, e := range f.valueIcons {
		if e.Value == value {
			return e.Icon
		}
	}
	return ""
}

// valueColorFor returns the colour the row's field shows for value: the
// entry's own colour, or — for an entry nobody coloured — the Tree's default
// text tone (the OnSurface token). The fallback only seeds the field; it is
// never written to the entry, so an uncoloured column stays colourless.
func (f *ColumnDisplayForm) valueColorFor(value string) theme.ColorValue {
	for _, e := range f.valueIcons {
		if e.Value == value && !e.Color.IsZero() {
			return e.Color
		}
	}
	return theme.TokenColor(theme.ColorOnSurface)
}

// onValueColorPicked applies the colour a row's field just chose to that
// value's entry (kept even while the value has no icon yet) and emits the
// full list.
func (f *ColumnDisplayForm) onValueColorPicked(value string, cv theme.ColorValue) {
	for i, e := range f.valueIcons {
		if e.Value == value {
			f.valueIcons[i].Color = cv
			f.emitValueIcons()
			return
		}
	}
	f.valueIcons = append(f.valueIcons, ColumnValueIcon{Value: value, Color: cv})
	f.rebuildValueIconRows()
	f.emitValueIcons()
}

// onValueIconPicked applies the icon the row's picker just chose: the row
// keeps its place (clearing to "(none)" empties the icon but keeps the row),
// and the full list emits so the host persists what the rows show.
func (f *ColumnDisplayForm) onValueIconPicked(value, icon string) {
	for i, e := range f.valueIcons {
		if e.Value == value {
			f.valueIcons[i].Icon = icon
			f.refreshPreview(value)
			f.emitValueIcons()
			return
		}
	}
	f.valueIcons = append(f.valueIcons, ColumnValueIcon{Value: value, Icon: icon})
	f.rebuildValueIconRows()
	f.emitValueIcons()
}

// valueEntry returns the working entry for value (a zero entry holding just
// the value when there is none).
func (f *ColumnDisplayForm) valueEntry(value string) ColumnValueIcon {
	for _, e := range f.valueIcons {
		if e.Value == value {
			return e
		}
	}
	return ColumnValueIcon{Value: value}
}

// editValue applies fn to value's working entry, refreshes its preview chip
// and emits the full list. An entry nobody listed yet is appended.
func (f *ColumnDisplayForm) editValue(value string, fn func(*ColumnValueIcon)) {
	for i := range f.valueIcons {
		if f.valueIcons[i].Value == value {
			fn(&f.valueIcons[i])
			f.refreshPreview(value)
			f.emitValueIcons()
			return
		}
	}
	e := ColumnValueIcon{Value: value}
	fn(&e)
	f.valueIcons = append(f.valueIcons, e)
	f.rebuildValueIconRows()
	f.emitValueIcons()
}

// onValueLabelTyped is a row's Label box edit: empty means no Label.
func (f *ColumnDisplayForm) onValueLabelTyped(value, label string) {
	f.editValue(value, func(e *ColumnValueIcon) { e.Label = label })
}

// onValueTonePicked is a row's Tone pick.
func (f *ColumnDisplayForm) onValueTonePicked(value string, tone inputs.Tone) {
	f.editValue(value, func(e *ColumnValueIcon) { e.Tone = tone })
}

// toneOptions is the Tone combo's option list: every tone as its own Status
// chip, so the menu shows what each one looks like.
func toneOptions() []inputs.ComboOption {
	var out []inputs.ComboOption
	for _, t := range inputs.Tones() {
		word := t.String()
		label := "Neutral"
		if word != "" {
			label = strings.ToUpper(word[:1]) + word[1:]
		} else {
			word = "neutral"
		}
		out = append(out, inputs.ComboOption{Value: word, Label: label, Tone: t, Chip: true})
	}
	return out
}

// refreshPreview re-draws value's preview chip from its working entry: the
// label (or the value), the icon and the tone's colour. An Icon column
// previews the icon alone.
func (f *ColumnDisplayForm) refreshPreview(value string) {
	c := f.previews[value]
	if c == nil {
		return
	}
	e := f.valueEntry(value)
	text := e.Label
	if text == "" {
		text = value
	}
	if !f.chipStyle {
		text = ""
	}
	c.Text = text
	c.Icon = e.Icon
	c.Color = e.Tone.WidgetColor()
	c.Repaint()
}

// onValueMap, onValueAdd and onValueRemove are a row's buttons: the host
// owns the list, so each emits the value and the host re-seeds the rows.
func (f *ColumnDisplayForm) onValueMap(value string)    { f.emit("ValueMap", value) }
func (f *ColumnDisplayForm) onValueAdd(value string)    { f.emit("ValueAdd", value) }
func (f *ColumnDisplayForm) onValueRemove(value string) { f.emit("ValueRemove", value) }

// emitValueIcons publishes the working copy's current per-value list. A copy,
// so a host that holds the list can't mutate the form's rows out from under it.
func (f *ColumnDisplayForm) emitValueIcons() {
	f.emit("ValueIcons", append([]ColumnValueIcon(nil), f.valueIcons...))
}

// setCellTemplate re-seeds just the widget-template controls — which widgets
// are offered, the picked one, its bindable props, the row fields a prop can
// map to, and the current mapping — leaving the rest of the form alone.
//
// An empty widgets list reads as the catalog offer (every widget with at
// least one bindable field); an empty propNames list reads them from the
// catalog for the picked widget. A stored widget the catalog no longer knows
// stays selectable so it is never silently dropped — picking anything else
// replaces it.
func (f *ColumnDisplayForm) setCellTemplate(widgets []string, widget string, propNames, fields []string, props map[string]string) {
	f.cellWidgets = append([]string(nil), widgets...)
	if len(f.cellWidgets) == 0 {
		f.cellWidgets = cellTemplateWidgets()
	}
	if widget != "" && indexOfString(f.cellWidgets, widget) < 0 {
		f.cellWidgets = append(f.cellWidgets, widget)
	}
	f.cellPropNames = append([]string(nil), propNames...)
	if len(f.cellPropNames) == 0 && widget != "" {
		f.cellPropNames = cellTemplateProps(widget)
	}
	f.cellFields = append([]string(nil), fields...)
	f.cellProps = copyCellProps(props)
	if f.cellWidget != nil {
		f.cellWidget.Selected = -1 // else losing the last column's pick reads as a pick, which drops props
		f.cellWidget.SetOptions(f.cellWidgets)
		f.cellWidget.Selected = indexOfString(f.cellWidgets, widget)
	}
	f.rebuildCellPropRows()
}

// onCellWidgetPicked applies the widget the picker just chose: it emits the
// pick, then re-vocabularies the mapping list (see pickCellWidget).
func (f *ColumnDisplayForm) onCellWidgetPicked(widget string) {
	f.emit("CellWidget", widget)
	f.pickCellWidget(widget)
}

// pickCellWidget re-vocabularies the mapping list for a new widget: the prop
// vocabulary becomes the new widget's bindable fields, mappings that survive
// keep their row field, and ones the new widget doesn't declare are pruned (a
// prop the widget doesn't register would be skipped at runtime, so keeping it
// would be authoring a mapping that silently does nothing). The pruned map
// emits so the host persists what the rows show.
func (f *ColumnDisplayForm) pickCellWidget(widget string) {
	f.cellPropNames = cellTemplateProps(widget)
	kept := map[string]string{}
	for p, field := range f.cellProps {
		if indexOfString(f.cellPropNames, p) >= 0 {
			kept[p] = field
		}
	}
	f.cellProps = kept
	f.rebuildCellPropRows()
	f.emitCellProps()
}

// onTotalPicked records the Total picker's pick: the form emits the chosen
// aggregate name for the host to persist on the column.
func (f *ColumnDisplayForm) onTotalPicked(aggregate string) {
	f.emit("Aggregate", aggregate)
}

// addCellPropRow appends a mapping for the first still-unmapped bindable
// prop, defaulting to the first row field so the row is immediately
// meaningful. No-op when every prop is already mapped (the add button hides
// then too, so this is the belt to its braces).
func (f *ColumnDisplayForm) addCellPropRow() {
	prop := ""
	for _, p := range f.cellPropNames {
		if _, mapped := f.cellProps[p]; !mapped {
			prop = p
			break
		}
	}
	if prop == "" {
		return
	}
	field := ""
	if len(f.cellFields) > 0 {
		field = f.cellFields[0]
	}
	if f.cellProps == nil {
		f.cellProps = map[string]string{}
	}
	f.cellProps[prop] = field
	f.rebuildCellPropRows()
	f.emitCellProps()
}

// rebuildCellPropRows re-stamps the prop → field mapping list from the working
// copy, one row per mapped prop in name order so a build is deterministic.
//
// The host is stamped: rows arrive through SetSource over the sorted prop
// names, one template instance per prop (see cellPropRowTemplate in
// column_cell_prop_row.glimmer.go), so this owns no composition. Each row
// offers the still-unmapped props beside its own (a prop maps at most
// one field) and the row fields beside its own mapped one — a stored field
// the table no longer offers stays selectable so it is never silently
// dropped.
func (f *ColumnDisplayForm) rebuildCellPropRows() {
	if f.cellPropsBox == nil {
		return
	}
	props := make([]string, 0, len(f.cellProps))
	for p := range f.cellProps {
		props = append(props, p)
	}
	sort.Strings(props)
	f.cellPropsBox.SetSource(data.NewStringsRows(data.NewStrings(props...)), f.cellPropRowTemplate())
	if f.cellPropsAdd != nil {
		f.cellPropsAdd.SetEnabled(len(props) < len(f.cellPropNames))
	}
}

// cellPropRowTemplate is the CellPropsBox item template: one stamped instance
// per mapped prop, in name order (the source carries the sorted prop names,
// so construction order is the row order). The row offers the still-unmapped
// props beside its own (a prop maps at most one field) and the row fields
// beside its own mapped one — a stored field the table no longer offers stays
// selectable so it is never silently dropped. Instances rebuild on every
// reseed, so the updater binds once around the row the source delivers.
func (f *ColumnDisplayForm) cellPropRowTemplate() inputs.ItemTemplate {
	seq := 0
	return func() (core.Widget, func(data.Row)) {
		idx := seq
		seq++
		row := NewColumnCellPropRow(fmt.Sprintf("CellPropRow%d", idx))
		done := false
		return row, func(r data.Row) {
			if done {
				return
			}
			done = true
			row.Bind(f, r.Label)
		}
	}
}

// cellPropRow is one stamped prop → field mapping row: its last committed
// prop key plus the combos that edit it. The key lives here (not just in the
// working map) so a prop re-pick can move the row's field to its new name.
type cellPropRow struct {
	prop       string
	propCombo  *inputs.ComboBox
	fieldCombo *inputs.ComboBox
}

// retargetCellProp moves a row's field to its newly picked prop. The field
// rides along — re-pointing a mapping at a different widget prop shouldn't
// silently unbind the row.
func (f *ColumnDisplayForm) retargetCellProp(r *cellPropRow, newProp string) {
	field := f.cellProps[r.prop]
	delete(f.cellProps, r.prop)
	r.prop = newProp
	if f.cellProps == nil {
		f.cellProps = map[string]string{}
	}
	f.cellProps[newProp] = field
	f.rebuildCellPropRows()
	f.emitCellProps()
}

// remapCellProp re-points a row's prop at its newly picked row field.
func (f *ColumnDisplayForm) remapCellProp(r *cellPropRow, field string) {
	if f.cellProps == nil {
		f.cellProps = map[string]string{}
	}
	f.cellProps[r.prop] = field
	f.emitCellProps()
}

// removeCellProp drops a row's mapping.
func (f *ColumnDisplayForm) removeCellProp(r *cellPropRow) {
	delete(f.cellProps, r.prop)
	f.rebuildCellPropRows()
	f.emitCellProps()
}

// emitCellProps publishes the working copy's current prop → field map. A copy,
// so a host that holds the map can't mutate the form's rows out from under it.
func (f *ColumnDisplayForm) emitCellProps() {
	f.emit("CellProps", copyCellProps(f.cellProps))
}

// copyCellProps copies a prop → field map (nil stays nil — absent, not empty).
func copyCellProps(props map[string]string) map[string]string {
	if props == nil {
		return nil
	}
	out := make(map[string]string, len(props))
	for p, field := range props {
		out[p] = field
	}
	return out
}

// cellTemplateWidgets lists the catalog widgets the cell-template picker
// offers: every registered widget with at least one bindable field, in catalog
// (name) order. A widget with nothing to bind can't be a template and is never
// offered.
func cellTemplateWidgets() []string {
	var out []string
	for _, w := range catalog.All() {
		if len(cellTemplatePropsOf(w)) > 0 {
			out = append(out, w.Name)
		}
	}
	return out
}

// cellTemplateProps lists widget's bindable field names — the registered
// fields the Tree's template builder can set (the same Set-closure gate its
// applyTemplateProps consults, so a picked prop always takes). Sorted, so the
// picker and the rows it stamps are deterministic.
func cellTemplateProps(widget string) []string {
	w, ok := catalog.Get(widget)
	if !ok {
		return nil
	}
	return cellTemplatePropsOf(w)
}

// cellTemplatePropsOf reports the bindable fields of a catalog entry: every
// registered field with a Set closure.
func cellTemplatePropsOf(w catalog.Widget) []string {
	var out []string
	for _, spec := range w.AllFields() {
		if spec.Set != nil {
			out = append(out, spec.Name)
		}
	}
	sort.Strings(out)
	return out
}

// indexOfString reports the first index of want in ss, or -1 when absent.
func indexOfString(ss []string, want string) int {
	for i, s := range ss {
		if s == want {
			return i
		}
	}
	return -1
}

// applyTextPartsVisibility shows the parts card only for the "Rich text" cell
// type — any other cell type draws one value, so the rows would be controls
// that can't mean anything yet.
func (f *ColumnDisplayForm) applyTextPartsVisibility(cellType string) {
	if f.textPartsCard != nil {
		f.textPartsCard.SetVisible(cellType == richTextCellType)
	}
}

// setTextParts re-seeds just the Rich text controls: the bound field, the row
// fields a part can read, the preview's sample row and the working parts.
func (f *ColumnDisplayForm) setTextParts(binding string, fields []string, sample map[string]string, parts []ColumnTextPart) {
	f.binding = binding
	f.partFields = append([]string(nil), fields...)
	f.partSample = sample
	f.textParts = append([]ColumnTextPart(nil), parts...)
	f.rebuildTextPartRows()
}

// rebuildTextPartRows re-stamps one row per working part (the source carries
// the part indexes, so construction order is the row order), refreshes the Add
// button and the preview.
func (f *ColumnDisplayForm) rebuildTextPartRows() {
	if f.textPartsBox != nil {
		idx := make([]string, len(f.textParts))
		for i := range idx {
			idx[i] = fmt.Sprint(i)
		}
		f.textPartsBox.SetSource(data.NewStringsRows(data.NewStrings(idx...)), f.textPartRowTemplate())
	}
	if f.textPartsAdd != nil {
		f.textPartsAdd.SetVisible(len(f.partFields) > 0)
	}
	f.rebuildPartsPreview()
}

// textPartRowTemplate is the TextPartsBox item template: one stamped instance
// per part, in order (the source carries the part indexes, so construction
// order is the row order). Each row offers the table's row fields (a stored
// field the table no longer offers stays selectable), the four text styles, a
// separator, and Move up / Move down / Remove buttons — each hidden where it
// cannot act (no Move up on the first row, no Move down on the last, no Remove
// on the only part, no Separator on the first row, which never draws).
// Instances rebuild on every structural edit, so the updater binds once.
func (f *ColumnDisplayForm) textPartRowTemplate() inputs.ItemTemplate {
	seq := 0
	return func() (core.Widget, func(data.Row)) {
		idx := seq
		seq++
		row := NewColumnTextPartRow(fmt.Sprintf("TextPartRow%d", idx))
		done := false
		return row, func(r data.Row) {
			if done {
				return
			}
			done = true
			row.Bind(f, idx)
		}
	}
}

// rebuildPartsPreview re-seeds the live preview: one column carrying the
// working parts over a one-row source whose record is the sample (field names
// in angle quotes when the host has no sample row).
func (f *ColumnDisplayForm) rebuildPartsPreview() {
	if f.partsPreview == nil {
		return
	}
	rec := map[string]any{}
	for k, v := range f.partSample {
		rec[k] = v
	}
	// A part whose field the sample row lacks (or every part when there is no
	// sample) shows its field name in angle quotes.
	for _, p := range f.textParts {
		if _, ok := rec[p.Field]; !ok {
			rec[p.Field] = "\u2039" + p.Field + "\u203a"
		}
	}
	parts := make([]inputs.TextPart, 0, len(f.textParts))
	for _, p := range f.textParts {
		style := indexOfString(textPartStyleOptions, p.Style)
		if style < 0 {
			style = 0
		}
		parts = append(parts, inputs.TextPart{Field: p.Field, Style: inputs.TextPartStyle(style), Separator: p.Separator})
	}
	first := ""
	if len(parts) > 0 {
		first = parts[0].Field
	}
	cols := []inputs.TreeColumn{{Field: first, TextParts: parts}}
	f.partsPreview.SetSource(&inputs.SliceSource[inputs.Row]{
		Items: []inputs.Row{{Key: "sample", Label: "", Record: rec}},
		Cols:  cols,
		Key:   func(r inputs.Row) inputs.RowKey { return r.Key },
		Row:   func(r inputs.Row) inputs.Row { return r },
	})
	// A List resets its columns on SetSource, so the parts column goes after.
	f.partsPreview.SetColumns(cols)
}

// addTextPart appends a Muted part for the first offered field not yet used
// (the bound field when all are used) and emits the full list.
func (f *ColumnDisplayForm) addTextPart() {
	field := f.binding
	for _, c := range f.partFields {
		used := false
		for _, p := range f.textParts {
			if p.Field == c {
				used = true
				break
			}
		}
		if !used {
			field = c
			break
		}
	}
	f.textParts = append(f.textParts, ColumnTextPart{Field: field, Style: "Muted"})
	f.rebuildTextPartRows()
	f.emitTextParts()
}

// moveTextPart swaps part i with its neighbour delta away (a no-op off the
// ends) and emits.
func (f *ColumnDisplayForm) moveTextPart(i, delta int) {
	j := i + delta
	if i < 0 || i >= len(f.textParts) || j < 0 || j >= len(f.textParts) {
		return
	}
	f.textParts[i], f.textParts[j] = f.textParts[j], f.textParts[i]
	f.rebuildTextPartRows()
	f.emitTextParts()
}

// removeTextPart drops part i, always leaving at least one, and emits.
func (f *ColumnDisplayForm) removeTextPart(i int) {
	if i < 0 || i >= len(f.textParts) || len(f.textParts) <= 1 {
		return
	}
	f.textParts = append(f.textParts[:i], f.textParts[i+1:]...)
	f.rebuildTextPartRows()
	f.emitTextParts()
}

func (f *ColumnDisplayForm) setTextPartField(i int, field string) {
	if i >= 0 && i < len(f.textParts) {
		f.textParts[i].Field = field
		f.rebuildPartsPreview()
		f.emitTextParts()
	}
}

func (f *ColumnDisplayForm) setTextPartStyle(i int, style string) {
	if i >= 0 && i < len(f.textParts) {
		f.textParts[i].Style = style
		f.rebuildPartsPreview()
		f.emitTextParts()
	}
}

func (f *ColumnDisplayForm) setTextPartSeparator(i int, sep string) {
	if i >= 0 && i < len(f.textParts) {
		f.textParts[i].Separator = sep
		f.rebuildPartsPreview()
		f.emitTextParts()
	}
}

// emitTextParts publishes the working parts, always the full list and a copy.
func (f *ColumnDisplayForm) emitTextParts() {
	f.emit("TextParts", append([]ColumnTextPart(nil), f.textParts...))
}
