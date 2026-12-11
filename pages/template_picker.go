package pages

import (
	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
)

// rowWidgetChoice is one template candidate: a project widget type that can
// show a row, and the single Go type its bindable input accepts — the "one
// type of resource" the widget takes. A choice with no input can't display a
// value, so it is never offered (see compatRowWidgets).
type rowWidgetChoice struct {
	Type      string // project widget type name, e.g. "Bug"
	InputType string // primary bindable input Go type ("string", "float64", …)
}

// label is the combo display: the type plus the resource it accepts.
func (c rowWidgetChoice) label() string {
	if c.InputType == "" {
		return c.Type
	}
	return c.Type + " (" + c.InputType + ")"
}

// templatePickerHost supplies what the shared row-widget picker needs beyond
// the combo itself. Both stamping wizards (container rows, graph nodes)
// configure it; the picker owns the compat filter, the seeding guard, and
// the template stamping, so a new stamping flow arrives with its picker
// already working.
type templatePickerHost struct {
	// Doc returns the live document the template child is stamped into.
	Doc func() *models.Document
	// RowWidgets lists the project widgets offerable as the template, in a
	// stable order.
	RowWidgets func() []rowWidgetChoice
	// SourceColumns returns the current source's columns: the typed schema
	// when the host has it (typed=true, and compat filtering applies), else
	// the bare names (typed=false — the schema is unreachable, so every
	// widget stays offered rather than none).
	SourceColumns func() ([]schemaColumn, bool)
	// Commit runs after every edit (persist + re-stamp the canvas preview).
	Commit func()
	// HelpText is the caption under the combo, computed from the rebuilt
	// state. Each wizard words its own: stamping rows vs stamping nodes.
	HelpText func(ds *models.Dataset, cols []schemaColumn, typed bool, nChoices int) string
}

// templatePicker is the shared "which widget shows each row?" step: the
// compat-filtered row-widget combo plus its help line, and the template
// stamping the pick performs. The container wizard embeds it in its Widget
// step (alongside its func picker and Actions step); the graph wizard
// embeds it as its whole Widget step.
type templatePicker struct {
	combo *inputs.ComboBox
	opts  *data.Strings
	help  *inputs.Label

	target string
	host   templatePickerHost

	// choices is the combo's current option list (compat-filtered), so a
	// pick reads the chosen row widget by index.
	choices []rowWidgetChoice

	// seeding suppresses the combo's change events while Rebuild sets its
	// options and selection — a programmatic seed must not read as the user
	// picking a new row widget.
	seeding bool
}

// Attach resolves the picker's controls. Called once from the host wizard's
// wire(), after Build().
func (p *templatePicker) Attach(combo *inputs.ComboBox, opts *data.Strings, help *inputs.Label) {
	p.combo = combo
	p.opts = opts
	p.help = help
}

// Wire subscribes the combo. Called once from the host wizard's wire();
// Rebuild fills the options later per Configure.
func (p *templatePicker) Wire() {
	if p.combo == nil {
		return
	}
	p.combo.SubscribeChanged(func(ev inputs.ComboChangeEvent) {
		if p.seeding {
			return
		}
		if ev.Index >= 0 && ev.Index < len(p.choices) {
			p.ApplyWidget(p.choices[ev.Index].Type)
		}
	})
}

// Bind targets the picker at one widget's template with the host's closures.
func (p *templatePicker) Bind(target string, host templatePickerHost) {
	p.target = target
	p.host = host
}

// Rebuild refills the step: the compat-filtered combo plus its help line.
// The current template (when it is still a candidate) stays selected;
// otherwise the combo sits unselected and the help explains.
func (p *templatePicker) Rebuild(ds *models.Dataset) {
	cols, typed := p.sourceColumns()
	p.choices = compatRowWidgets(p.rowWidgets(), cols, typed)
	if p.combo == nil {
		return
	}
	p.seeding = true
	defer func() { p.seeding = false }()
	labels := make([]string, len(p.choices))
	selected := -1
	current := p.TemplateType()
	for i, c := range p.choices {
		labels[i] = c.label()
		if c.Type == current {
			selected = i
		}
	}
	if p.opts != nil {
		p.opts.SetAll(labels)
	} else {
		p.combo.SetOptions(labels)
	}
	p.combo.Selected = selected
	if p.help != nil && p.host.HelpText != nil {
		p.help.SetText(p.host.HelpText(ds, cols, typed, len(p.choices)))
	}
}

// Choices returns the picker's current compat-filtered options, for host
// steps that read the same pool (the container's func picker matches the
// template input).
func (p *templatePicker) Choices() []rowWidgetChoice { return p.choices }

// TemplateType returns the current template: the target's first authored
// child's type, or "" when it has no children yet.
func (p *templatePicker) TemplateType() string {
	if p.host.Doc == nil {
		return ""
	}
	node := p.host.Doc().FindByID(p.target)
	if node == nil || len(node.Children) == 0 {
		return ""
	}
	return node.Children[0].Type
}

// ApplyWidget stamps the pick as the template — the first authored child
// becomes an instance of that type (kept under its current id so existing
// canvas references survive) — and seeds one field binding: the widget's
// primary input fed by the first source column it can show. Further
// column→field mapping is the inspector's job, where it already works.
func (p *templatePicker) ApplyWidget(typeName string) {
	if p.host.Doc == nil {
		return
	}
	doc := p.host.Doc()
	node := doc.FindByID(p.target)
	if node == nil || typeName == "" {
		return
	}
	var template *models.NodeJSON
	if len(node.Children) == 0 {
		node.Children = append(node.Children, models.NodeJSON{Type: typeName, ID: p.target + "-item"})
		template = &node.Children[0]
	} else {
		node.Children[0].Type = typeName
		template = &node.Children[0]
	}
	ds := datasetForTarget(doc, p.target)
	if ds == nil {
		p.commit()
		return
	}
	// A new template invalidates the old field bindings — they named widgets
	// of whatever the template used to be — so the pick rebuilds them from
	// the one binding the new widget can always honour.
	ds.ItemBindings = nil
	if in, ok := rowWidgetInput(p.choices, typeName); ok {
		if col, found := firstMatchingColumn(p.seedColumns(), in); found {
			ds.ItemBindings = []models.RecordFieldBinding{{Target: template.ID, Column: col, Field: primaryProperty(typeName)}}
		}
	}
	p.commit()
}

// rowWidgets returns the host's row-widget candidates, tolerating a host
// that wires no discovery.
func (p *templatePicker) rowWidgets() []rowWidgetChoice {
	if p.host.RowWidgets == nil {
		return nil
	}
	return p.host.RowWidgets()
}

// sourceColumns returns the host's source columns, tolerating a host that
// wires no discovery.
func (p *templatePicker) sourceColumns() ([]schemaColumn, bool) {
	if p.host.SourceColumns == nil {
		return nil, false
	}
	return p.host.SourceColumns()
}

// seedColumns returns the source columns for seeding: typed schema when the
// host has it, else the bare names (every one a candidate — the schema is
// unreachable, not empty).
func (p *templatePicker) seedColumns() []schemaColumn {
	cols, _ := p.sourceColumns()
	return cols
}

// commit refreshes the host, then runs its commit hook. The host wizard
// rebuilds (its Rebuild re-runs this picker's Rebuild); the picker never
// rebuilds directly, so one edit is one commit.
func (p *templatePicker) commit() {
	if p.host.Commit == nil {
		return
	}
	p.host.Commit()
}

// rowWidgetInput returns the primary bindable input type of the named row
// widget choice, or false when the type is not among the current options.
func rowWidgetInput(choices []rowWidgetChoice, typeName string) (string, bool) {
	for _, c := range choices {
		if c.Type == typeName {
			return c.InputType, c.InputType != ""
		}
	}
	return "", false
}

// firstMatchingColumn returns the first column the input can show. With no
// typed schema every column is a candidate (best effort offline); with one,
// the same gate the inspector applies (columnMatchesInput).
func firstMatchingColumn(cols []schemaColumn, inputType string) (string, bool) {
	untyped := true
	for _, c := range cols {
		if c.Base != "" {
			untyped = false
			break
		}
	}
	for _, c := range cols {
		if c.Name == "" {
			continue
		}
		if untyped || columnMatchesInput(c.Base, inputType) {
			return c.Name, true
		}
	}
	return "", false
}

// templateSourceColumns is the shared typed-or-bare column view both
// stamping wizards offer the picker: the typed schema when the host has it
// (typed=true, and compat filtering applies), else the bare names
// (typed=false — the schema is unreachable, so every widget stays offered
// rather than none).
func templateSourceColumns(columnsMeta func(string) []schemaColumn, table string, columnsFor func(string) []string) ([]schemaColumn, bool) {
	if columnsMeta != nil && table != "" {
		if cols := columnsMeta(table); len(cols) > 0 {
			return cols, true
		}
	}
	var out []schemaColumn
	if table != "" && columnsFor != nil {
		for _, n := range columnsFor(table) {
			out = append(out, schemaColumn{Name: n})
		}
	}
	return out, false
}

// compatRowWidgets keeps the candidates that can show the source: a widget
// with no bindable input is never offered, and with a typed schema only
// widgets whose input fits at least one column stay. Without a typed schema
// (offline) everything with an input stays — an unreachable schema must not
// read as an empty catalogue.
func compatRowWidgets(all []rowWidgetChoice, cols []schemaColumn, typed bool) []rowWidgetChoice {
	var out []rowWidgetChoice
	for _, c := range all {
		if c.InputType == "" {
			continue
		}
		if !typed {
			out = append(out, c)
			continue
		}
		for _, col := range cols {
			if columnMatchesInput(col.Base, c.InputType) {
				out = append(out, c)
				break
			}
		}
	}
	return out
}
