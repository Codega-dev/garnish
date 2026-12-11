package cards

import (
	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
)

// DiagramBindPanel is a UML Diagram's Bind step ("Classes · Associations") in
// the binding dialog: which record fields fill each class box (name,
// attributes, package, stereotype — classes render from typed data, so the
// mapping is fields, not a template widget) and which rows connect which
// classes with what UML edge kind. Carved out of the diagram wizard's Bind
// step.
//
// Methods are deprecated: no slot offers them, but a stored spec keeps
// parsing and rendering (umlSlotValue still reads MethodsField).
//
// **invariant:** the slot pickers never apply while the panel mirrors the
// dataset onto them, so opening the dialog can't replace the author's
// mapping before anyone picks.
// **invariant:** switching the associations table clears every association
// field — they named the old table's columns and would resolve to nothing.
type DiagramBindPanel struct {
	*core.BaseWidget

	env BindEnv
	ds  *models.Dataset

	classSlot   SlotPicker
	attrsSlot   SlotPicker
	packageSlot SlotPicker
	stereoSlot  SlotPicker
	classesHint *inputs.Label

	assocTable  *inputs.ComboBox
	assocTables *data.Strings
	assocFrom   SlotPicker
	assocTo     SlotPicker
	assocKind   SlotPicker
	assocLabel  SlotPicker
	assocsHint  *inputs.Label

	// seeding suppresses the associations-table combo's change events while
	// SetDataset mirrors the dataset onto it.
	seeding bool

	changed core.Publisher[BindChange]
}

// NewDiagramBindPanel builds the panel over env. Not nullary: a panel needs
// the host's services, so it is mounted by the binding dialog rather than
// dropped from the palette.
func NewDiagramBindPanel(env BindEnv) *DiagramBindPanel {
	p := &DiagramBindPanel{BaseWidget: core.NewBaseWidget("diagram-bind-panel"), env: env}
	p.Build()
	p.classSlot = env.slotFor(p, "UmlClass", "Class name", true)
	p.attrsSlot = env.slotFor(p, "UmlAttrs", "Attributes", false)
	p.packageSlot = env.slotFor(p, "UmlPackage", "Package", false)
	p.stereoSlot = env.slotFor(p, "UmlStereo", "Stereotype", false)
	p.classesHint, _ = core.FindByID(p, "ClassesHint").(*inputs.Label)
	p.assocTable, _ = core.FindByID(p, "AssocTable").(*inputs.ComboBox)
	p.assocTables = data.NewStrings()
	if p.assocTable != nil {
		p.assocTable.SetSource(p.assocTables)
	}
	p.assocFrom = env.slotFor(p, "AssocFrom", "From field", true)
	p.assocTo = env.slotFor(p, "AssocTo", "To field", true)
	p.assocKind = env.slotFor(p, "AssocKind", "Kind field", false)
	p.assocLabel = env.slotFor(p, "AssocLabel", "Edge label", false)
	p.assocsHint, _ = core.FindByID(p, "AssocsHint").(*inputs.Label)

	for slot, name := range map[SlotPicker]string{
		p.classSlot: "class", p.attrsSlot: "attrs", p.packageSlot: "package", p.stereoSlot: "stereo",
	} {
		name := name
		onSlotPick(slot, func(v string) { p.applyClassSlot(name, v) })
	}
	for slot, name := range map[SlotPicker]string{
		p.assocFrom: "from", p.assocTo: "to", p.assocKind: "kind", p.assocLabel: "label",
	} {
		name := name
		onSlotPick(slot, func(v string) { p.applyAssocField(name, v) })
	}
	if p.assocTable != nil {
		p.assocTable.SubscribeChanged(func(ev inputs.ComboChangeEvent) {
			if !p.seeding {
				p.applyAssocTable(ev.Index)
			}
		})
	}
	return p
}

// SubscribeChanged registers fn for every edit; returns an unsubscribe.
func (p *DiagramBindPanel) SubscribeChanged(fn func(BindChange)) func() {
	return p.changed.Subscribe(fn)
}

func (p *DiagramBindPanel) dataset() *models.Dataset { return p.env.dataset(p.ds) }

func (p *DiagramBindPanel) structural() { p.changed.Publish(BindChange{Structural: true}) }

// SetDataset rebuilds the class slots and the associations from ds.
func (p *DiagramBindPanel) SetDataset(ds *models.Dataset) {
	p.ds = ds
	p.rebuildClasses(ds)
	p.rebuildAssocs(ds)
}

// Seed guesses a fresh diagram's class mapping from the source's fields so
// the Bind step opens populated: a name-ish field titles each class.
// Idempotent — an existing spec is left alone.
func (p *DiagramBindPanel) Seed(ds *models.Dataset) {
	if ds == nil || ds.UML != nil {
		return
	}
	fields := p.env.sourceFields()
	if len(fields) == 0 {
		return
	}
	ds.UML = &models.UMLSpec{ClassField: guessSlotField(fields, []string{"name", "title", "label"})}
}

// Snap records the pre-seed slot values so the slot rows can tell an authored
// pick from a fresh seed.
func (p *DiagramBindPanel) Snap(ds *models.Dataset) {
	spec := umlSpec(ds)
	snapSlot(p.classSlot, umlSlotValue(spec, "class"))
	snapSlot(p.attrsSlot, umlSlotValue(spec, "attrs"))
	snapSlot(p.packageSlot, umlSlotValue(spec, "package"))
	snapSlot(p.stereoSlot, umlSlotValue(spec, "stereo"))
	edges := umlEdges(ds)
	snapSlot(p.assocFrom, umlEdgeField(edges, "from"))
	snapSlot(p.assocTo, umlEdgeField(edges, "to"))
	snapSlot(p.assocKind, umlEdgeField(edges, "kind"))
	snapSlot(p.assocLabel, umlEdgeField(edges, "label"))
}

func umlSpec(ds *models.Dataset) *models.UMLSpec {
	if ds == nil {
		return nil
	}
	return ds.UML
}

func umlEdges(ds *models.Dataset) *models.UMLEdge {
	if ds == nil {
		return nil
	}
	return ds.UMLEdges
}

// umlSlotValue reads one slot's current field from the spec.
func umlSlotValue(spec *models.UMLSpec, slot string) string {
	if spec == nil {
		return ""
	}
	switch slot {
	case "class":
		return spec.ClassField
	case "attrs":
		return spec.AttrsField
	// Deprecated: methods are no longer offered or authored (unified dialog
	// ruling), but stored specs keep parsing and rendering — the preview
	// mapping still reads MethodsField. May return if methods come back.
	case "methods":
		return spec.MethodsField
	case "package":
		return spec.PackageField
	case "stereo":
		return spec.StereoField
	}
	return ""
}

// umlEdgeField reads one association field from the spec.
func umlEdgeField(edges *models.UMLEdge, which string) string {
	if edges == nil {
		return ""
	}
	switch which {
	case "from":
		return edges.FromField
	case "to":
		return edges.ToField
	case "kind":
		return edges.KindField
	case "label":
		return edges.LabelField
	}
	return ""
}

// rebuildClasses refills the class slots from the source's fields. The class
// name is required; the rest may stay empty — an empty slot hides its class
// compartment.
func (p *DiagramBindPanel) rebuildClasses(ds *models.Dataset) {
	fields := p.env.sourceFields()
	spec := umlSpec(ds)
	chips := p.env.chips(p.env.table())
	rebuildSlot(p.classSlot, umlSlotValue(spec, "class"), fields, chips)
	rebuildSlot(p.attrsSlot, umlSlotValue(spec, "attrs"), fields, chips)
	rebuildSlot(p.packageSlot, umlSlotValue(spec, "package"), fields, chips)
	rebuildSlot(p.stereoSlot, umlSlotValue(spec, "stereo"), fields, chips)
	switch {
	case ds == nil:
		setLabel(p.classesHint, "Pick a data source first — its fields appear here.")
	case spec == nil:
		setLabel(p.classesHint, "Pick the fields each class shows.")
	case spec.ClassField == "":
		setLabel(p.classesHint, "Classes need a name — the field each box is titled by.")
	default:
		setLabel(p.classesHint, "A class shows its name plus whatever member slots are picked.")
	}
}

// applyClassSlot stores a class slot pick.
func (p *DiagramBindPanel) applyClassSlot(slot, field string) {
	ds := p.dataset()
	if ds == nil {
		return
	}
	if ds.UML == nil {
		ds.UML = &models.UMLSpec{}
	}
	switch slot {
	case "class":
		ds.UML.ClassField = field
	case "attrs":
		ds.UML.AttrsField = field
	case "package":
		ds.UML.PackageField = field
	case "stereo":
		ds.UML.StereoField = field
	}
	p.structural()
}

// assocTableName returns the associations table, or "" for
// self-associations off the class rows.
func (p *DiagramBindPanel) assocTableName() string {
	if edges := umlEdges(p.dataset()); edges != nil {
		return edges.Table
	}
	return ""
}

// assocFields returns the fields the association pickers offer: the
// associations table's columns, or the class fields for self-associations.
func (p *DiagramBindPanel) assocFields() []string {
	if t := p.assocTableName(); t != "" {
		return p.env.tableFields(t)
	}
	return p.env.sourceFields()
}

// rebuildAssocs refills the Associations section: the table combo (a leading
// "Same table" entry reads associations off the class rows), the
// from/to/kind/label pickers, and the hint.
func (p *DiagramBindPanel) rebuildAssocs(ds *models.Dataset) {
	edges := umlEdges(ds)
	if p.assocTable != nil {
		p.seeding = true
		opts := append([]string{"Same table"}, inclusive(p.env.tables(), p.assocTableName())...)
		sel := 0
		if edges != nil && edges.Table != "" {
			sel = indexOf(opts, edges.Table)
		}
		p.assocTables.SetAll(opts)
		p.assocTable.Selected = sel
		p.seeding = false
	}
	fields := p.assocFields()
	// Chips resolve against the associations table, or the class table for
	// self-associations.
	chipTable := p.assocTableName()
	if chipTable == "" {
		chipTable = p.env.table()
	}
	chips := p.env.chips(chipTable)
	rebuildSlot(p.assocFrom, umlEdgeField(edges, "from"), fields, chips)
	rebuildSlot(p.assocTo, umlEdgeField(edges, "to"), fields, chips)
	rebuildSlot(p.assocKind, umlEdgeField(edges, "kind"), fields, chips)
	rebuildSlot(p.assocLabel, umlEdgeField(edges, "label"), fields, chips)
	switch {
	case ds == nil:
		setLabel(p.assocsHint, "Pick a data source first — associations connect its classes.")
	case edges == nil:
		setLabel(p.assocsHint, "Associations connect the stamped classes.")
	case edges.FromField == "" || edges.ToField == "":
		setLabel(p.assocsHint, "Name the fields carrying each association's endpoints — or leave all four blank for classes without edges.")
	case edges.Table == "":
		setLabel(p.assocsHint, "Associations read off the class rows. A blank kind reads as an association; an unknown kind never connects.")
	default:
		setLabel(p.assocsHint, "Each association row connects two stamped classes with a typed edge; unknown endpoints and kinds are skipped.")
	}
}

// applyAssocTable stores the associations-table pick.
func (p *DiagramBindPanel) applyAssocTable(idx int) {
	ds := p.dataset()
	if ds == nil {
		return
	}
	if ds.UMLEdges == nil {
		ds.UMLEdges = &models.UMLEdge{}
	}
	table := ""
	if idx > 0 && p.assocTable != nil {
		if opts := p.assocTable.Options(); idx < len(opts) {
			table = opts[idx]
		}
	}
	if table == "Same table" {
		table = ""
	}
	if table != ds.UMLEdges.Table {
		ds.UMLEdges.Table = table
		ds.UMLEdges.FromField, ds.UMLEdges.ToField = "", ""
		ds.UMLEdges.KindField, ds.UMLEdges.LabelField = "", ""
	}
	p.structural()
}

// applyAssocField stores one association-field pick.
func (p *DiagramBindPanel) applyAssocField(which, field string) {
	ds := p.dataset()
	if ds == nil {
		return
	}
	if ds.UMLEdges == nil {
		ds.UMLEdges = &models.UMLEdge{}
	}
	switch which {
	case "from":
		ds.UMLEdges.FromField = field
	case "to":
		ds.UMLEdges.ToField = field
	case "kind":
		ds.UMLEdges.KindField = field
	case "label":
		ds.UMLEdges.LabelField = field
	}
	p.structural()
}
