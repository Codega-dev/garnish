package pages

import (
	"strconv"

	"example.com/garnish/app/models"
	"example.com/garnish/app/models/datasetio"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
)

// Hierarchy step: authors ds.Levels — the chained-levels binding for Tree
// targets (users → memberships → role). Flat datasets (no Levels) render
// one level per table as today; the step only appears for a Tree with a
// query dataset, and everything it edits commits live onto the doc's
// dataset like the Columns and Filter steps do.
//
// The page is the HierarchyStep card, declared once in
// hierarchy_step.glimmer.go: constructed in wire() and inserted/removed by
// refreshHierarchyStep, following the retained-handle precedent of
// columnsStep/filterStep — RemoveStep detaches but never destroys, so
// subscriptions survive prune/restore. The level rows stamp into the
// card's HierarchyHost; each row is a HierarchyLevelRow card whose
// pickers carry per-row option lists a binding cannot feed.

// buildHierarchyStep builds the Hierarchy step card once and wires its
// nav, nest, and done subscriptions. It touches no dataset —
// Configure/Rebuild fill content per target.
func (ct *ConfigureData) buildHierarchyStep() {
	page := NewHierarchyStep()
	page.HierarchyBack.SubscribeClicked(func() { ct.stepper.Back() })
	page.HierarchyNest.SubscribeClicked(ct.seedHierarchyLevels)
	page.HierarchyAdd.SubscribeClicked(ct.addHierarchyLevel)
	page.HierarchyFlatten.SubscribeClicked(ct.flattenHierarchy)
	page.HierarchyDone.SubscribeClicked(func() { ct.finished.Publish(struct{}{}) })
	ct.hierarchyHost = page.HierarchyHost
	ct.hierarchyHelp = page.HierarchyHelp
	ct.hierarchyAdd = page.HierarchyAdd
	ct.hierarchyFlatten = page.HierarchyFlatten
	ct.hierarchyDone = page.HierarchyDone
	ct.hierarchyStep = page.Container
}

// refreshHierarchyStep prunes the Hierarchy step to where chained levels
// mean something: a rows-bound Tree with a query dataset. Every other
// target drops it (levels on a non-Tree error at emit, so the step never
// offers them). Idempotent across source switches.
func (ct *ConfigureData) refreshHierarchyStep() {
	if ct.stepper == nil || ct.hierarchyStep == nil {
		return
	}
	want := ct.cx.kind == bindRows && ct.cx.targetType == "Tree" && ct.dataset() != nil
	present := ct.stepPresent("Hierarchy")
	switch {
	case want && !present:
		ct.stepper.InsertStep(ct.stepInsertIndex("Hierarchy"), "Hierarchy", ct.hierarchyStep)
	case !want && present:
		ct.removeStepByLabel("Hierarchy")
	}
}

// rebuildHierarchy re-stamps the level rows from ds.Levels: one
// HierarchyLevelRow per depth, or the flat-state prompt with a Nest action
// while the dataset has no levels yet.
func (ct *ConfigureData) rebuildHierarchy(ds *models.Dataset) {
	if ct.hierarchyHost == nil || !ct.stepPresent("Hierarchy") {
		return
	}
	flat := ds == nil || len(ds.Levels) == 0
	page := ct.hierarchyHost.Parent()
	if w := core.FindByID(page, "HierarchyFlat"); w != nil {
		w.Base().SetVisible(flat)
	}
	if w := core.FindByID(page, "HierarchyNest"); w != nil {
		w.Base().SetVisible(flat)
	}
	ct.hierarchyHost.SetVisible(!flat)
	if flat {
		ct.hierarchyHost.SetSource(nil, nil)
	} else {
		suffixes := make([]string, 0, len(ds.Levels))
		for i := range ds.Levels {
			suffixes = append(suffixes, strconv.Itoa(i))
		}
		next := 0
		ct.hierarchyHost.SetSource(data.NewStringsRows(data.NewStrings(suffixes...)), func() (core.Widget, func(data.Row)) {
			if next >= len(suffixes) {
				return nil, nil
			}
			depth := next
			next++
			row := ct.levelRow(ds, depth)
			return row.Container, nil
		})
	}
	if ct.hierarchyAdd != nil {
		ct.hierarchyAdd.SetVisible(ds != nil && len(ds.Levels) > 0 && len(ds.Levels) < 4)
	}
	if ct.hierarchyFlatten != nil {
		ct.hierarchyFlatten.SetVisible(ds != nil && len(ds.Levels) > 0)
	}
	if ct.hierarchyHelp != nil {
		ct.hierarchyHelp.SetText(hierarchyHelpText(ds, ct.cx.columnsFor))
	}
}

// hierarchyHelpText explains the step or surfaces the structural error:
// the wizard shows why levels don't validate before anything emits.
func hierarchyHelpText(ds *models.Dataset, fieldsOf func(string) []string) string {
	if ds == nil || len(ds.Levels) == 0 {
		return "Each level queries its own table; a level below the root filters its foreign-key column to the parent row."
	}
	if err := datasetio.ValidateLevelsWith(*ds, fieldsOf); err != nil {
		return "Levels incomplete: " + err.Error()
	}
	return "Expanding a row queries the next level filtered to it — children load when their parent opens."
}

// levelRow builds one depth's editor card and wires its declared children:
// position, table picker, parent-link picker (hidden at the root), label
// picker, column picker, read-only toggle, and remove. Every pick mutates
// ds.Levels live and commits, so the canvas preview and save see it.
func (ct *ConfigureData) levelRow(ds *models.Dataset, depth int) *HierarchyLevelRow {
	row := NewHierarchyLevelRow("HierarchyLevel" + strconv.Itoa(depth))
	row.Pos().SetText(strconv.Itoa(depth + 1))

	tables := ct.cx.tables()
	table := row.Table()
	table.SetOptions(tables)
	if depth < len(ds.Levels) {
		table.SetValue(ds.Levels[depth].Table)
	}
	table.SubscribeChanged(func(ev inputs.ComboChangeEvent) {
		dds := ct.dataset()
		if dds == nil || depth >= len(dds.Levels) {
			return
		}
		if dds.Levels[depth].Table == ev.Value {
			return
		}
		dds.Levels[depth].Table = ev.Value
		// A new table's fields differ — drop picks that can't survive it.
		dds.Levels[depth].ParentField = ""
		dds.Levels[depth].Label = ""
		dds.Levels[depth].Extra = nil
		dds.Levels[depth].Columns = nil
		ct.commit()
	})

	fields := ct.cx.columnsFor(ds.Levels[depth].Table)
	parent := row.ParentField()
	parent.SetOptions(fields)
	parent.SetValue(ds.Levels[depth].ParentField)
	parent.SetVisible(depth > 0)
	parent.SubscribeChanged(func(ev inputs.ComboChangeEvent) {
		dds := ct.dataset()
		if dds == nil || depth >= len(dds.Levels) {
			return
		}
		if dds.Levels[depth].ParentField == ev.Value {
			return
		}
		dds.Levels[depth].ParentField = ev.Value
		ct.commit()
	})

	label := row.Label()
	label.SetOptions(fields)
	label.SetValue(ds.Levels[depth].Label)
	label.SubscribeChanged(func(ev inputs.ComboChangeEvent) {
		dds := ct.dataset()
		if dds == nil || depth >= len(dds.Levels) {
			return
		}
		if dds.Levels[depth].Label == ev.Value {
			return
		}
		dds.Levels[depth].Label = ev.Value
		ct.commit()
	})

	// Columns: this level's fields in column order, so each depth shows its own
	// table's fields under the Tree's shared headers. Column order follows
	// the picker's field order. Empty keeps the default (the label alone in column 0).
	cols := row.Columns()
	cols.SetOptions(fields)
	cols.SetValues(ds.Levels[depth].Columns)
	cols.SubscribeChanged(func(inputs.ComboChangeEvent) { ct.setLevelColumns(depth, cols.Values()) })

	// Read-only hides the Add affordance (and edit/delete) at this depth: the
	// generated binding installs no mutations for the level.
	ro := row.ReadOnly()
	ro.SetChecked(ds.Levels[depth].ReadOnly)
	ro.SubscribeChanged(func(sel []int) { ct.setLevelReadOnly(depth, len(sel) > 0) })

	row.Remove().SubscribeClicked(func() { ct.removeHierarchyLevel(depth) })
	return row
}

// removeHierarchyLevel drops one depth, closing the gap — neighbours keep
// their table and field picks.
func (ct *ConfigureData) removeHierarchyLevel(depth int) {
	ds := ct.dataset()
	if ds == nil || depth >= len(ds.Levels) {
		return
	}
	ds.Levels = append(ds.Levels[:depth], ds.Levels[depth+1:]...)
	ct.commit()
}

// seedHierarchyLevels starts a chain from the dataset's own table: L0 takes
// the query table with the first bound column as its label, so Nest rows
// never discards what Source and Bind already chose.
func (ct *ConfigureData) seedHierarchyLevels() {
	ds := ct.dataset()
	if ds == nil || len(ds.Levels) > 0 {
		return
	}
	label := ""
	if len(ds.Columns) > 0 {
		label = ds.Columns[0].Field
	}
	table := ""
	if lq, ok := ds.Op.(interface{ QueryField() string }); ok {
		table = lq.QueryField()
	}
	if table == "" {
		table = ct.currentTable()
	}
	ds.Levels = []models.LevelBinding{{Table: table, Label: label}}
	ct.commit()
}

// addHierarchyLevel appends one depth below the current leaves, inheriting
// the previous level's table as a starting pick.
func (ct *ConfigureData) addHierarchyLevel() {
	ds := ct.dataset()
	if ds == nil || len(ds.Levels) == 0 || len(ds.Levels) >= 4 {
		return
	}
	table := ds.Levels[len(ds.Levels)-1].Table
	ds.Levels = append(ds.Levels, models.LevelBinding{Table: table})
	ct.commit()
}

// flattenHierarchy drops the chain: the dataset returns to its flat
// single-table binding with Source/Filter/Bind untouched.
func (ct *ConfigureData) flattenHierarchy() {
	ds := ct.dataset()
	if ds == nil || len(ds.Levels) == 0 {
		return
	}
	ds.Levels = nil
	ct.commit()
}

// setLevelColumns stores a level's column picks (field order) and commits.
func (ct *ConfigureData) setLevelColumns(depth int, cols []string) {
	ds := ct.dataset()
	if ds == nil || depth >= len(ds.Levels) {
		return
	}
	ds.Levels[depth].Columns = append([]string(nil), cols...)
	ct.commit()
}

// setLevelReadOnly flips a level's read-only flag and commits when it changed.
func (ct *ConfigureData) setLevelReadOnly(depth int, on bool) {
	ds := ct.dataset()
	if ds == nil || depth >= len(ds.Levels) || ds.Levels[depth].ReadOnly == on {
		return
	}
	ds.Levels[depth].ReadOnly = on
	ct.commit()
}
