package datasetio

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"example.com/garnish/app/models"
)

// actionColumns returns the indices of ds's unbound action columns (a nil-Field
// column carrying a ColumnAction), in ascending order.
func actionColumns(ds models.Dataset) []int {
	var out []int
	for i := range ds.Columns {
		if ds.Columns[i].Action != nil {
			out = append(out, i)
		}
	}
	sort.Ints(out)
	return out
}

// funcColumns returns the indices of ds's function-computed columns (a
// nil-Field column carrying a FuncCall), in ascending order. Like action
// columns they render through the cell factory, never a pre-populated text
// cell — the source selects the args, the factory computes the display.
func funcColumns(ds models.Dataset) []int {
	var out []int
	for i := range ds.Columns {
		if ds.Columns[i].Func != nil {
			out = append(out, i)
		}
	}
	sort.Ints(out)
	return out
}

// validateFuncColumn rejects a func column that also carries another cell
// behaviour, or names no usable function. One column, one behaviour — the
// factory switch below has exactly one case per column either way.
func validateFuncColumn(ds models.Dataset, col int, pageType string) error {
	c := ds.Columns[col]
	if c.Field != "" {
		return fmt.Errorf("column %d: Func and Field are mutually exclusive", col)
	}
	if c.Action != nil || c.Dropdown != "" || c.FilterSource != nil {
		return fmt.Errorf("column %d: Func is mutually exclusive with Action, Dropdown, and FilterSource", col)
	}
	if c.Values != nil {
		return fmt.Errorf("column %d: Func and Values are mutually exclusive", col)
	}
	if err := ValidateFuncCallForPage("string", c.Func, pageType); err != nil {
		return fmt.Errorf("column %d: %w", col, err)
	}
	return nil
}

// validateValueNote rejects a design-time Values note on a column that has no
// value list to be provenance for: a func column computes its values and an
// action column renders a button, so neither carries a list the note could
// describe. Reported wherever a column's other cell behaviours are checked.
func validateValueNote(ds models.Dataset, col int) error {
	c := ds.Columns[col]
	if c.Values == nil {
		return nil
	}
	if c.Func != nil || c.Action != nil {
		return fmt.Errorf("column %d: Values is mutually exclusive with Func and Action", col)
	}
	return nil
}

// dropdownColumns returns the indices of ds's in-cell dropdown columns (Dropdown
// != ""), in ascending order.
func dropdownColumns(ds models.Dataset) []int {
	var out []int
	for i := range ds.Columns {
		if ds.Columns[i].Dropdown != "" {
			out = append(out, i)
		}
	}
	sort.Ints(out)
	return out
}

// hasDropdownColumns reports whether ds has any in-cell dropdown column — the
// signal that a non-Editable table still needs a mutator so the dropdown's pick
// can commit through UpdateCell.
func hasDropdownColumns(ds models.Dataset) bool { return len(dropdownColumns(ds)) > 0 }

// writeFieldFor is the GraphQL field a cell edit in column c commits to: nothing
// for an action column, the relation dropdown's foreign-key field (a relation
// column displays a dotted label path but commits the FK id), else the column's
// own field.
func writeFieldFor(c models.ColumnBinding) string {
	if c.Field == "" {
		return ""
	}
	if c.Dropdown != "" && c.FilterSource != nil && c.FilterSource.Kind == "relation" && c.FilterSource.FKField != "" {
		return c.FilterSource.FKField
	}
	return c.Field
}

// displayPathsFor returns, per column, the path a committed edit has to refresh
// in addition to the field it writes — the dotted label path of a relation
// dropdown, which is what the cell displays while the FK id is what it commits.
// Nil when no column has one: only a relation dropdown displays a different
// field from the one it writes, so every other dataset needs no second write.
func displayPathsFor(ds models.Dataset) []string {
	out := make([]string, len(ds.Columns))
	any := false
	for i, c := range ds.Columns {
		if w := writeFieldFor(c); w != "" && w != c.Field {
			out[i] = c.Field
			any = true
		}
	}
	if !any {
		return nil
	}
	return out
}

// emitActionCells renders an action column's presentation into bindData: a
// Designer.CellFromType factory that builds each row's Button, firing the
// widget's RowAction signal on click. Function-computed columns share the
// same factory (one assignment, one switch — two assignments would
// clobber): each renders one Label per row computed by its registry
// function. Empty when the dataset has neither.
func emitActionCells(ds models.Dataset, targetVar, recvVar, pageType string) (string, error) {
	acts := actionColumns(ds)
	funcs := funcColumns(ds)
	for _, col := range funcs {
		if err := validateFuncColumn(ds, col, pageType); err != nil {
			return "", err
		}
	}
	for _, col := range acts {
		if err := validateValueNote(ds, col); err != nil {
			return "", err
		}
	}
	if len(acts) == 0 && len(funcs) == 0 {
		return "", nil
	}
	var b strings.Builder
	// Button factory: each action column renders one Button per row, whose click
	// fires RowAction (recording the row for an actionRow binding and publishing
	// to whatever cased wire Build() attached).
	fmt.Fprintf(&b, "\t%s.Designer.CellFromType = func(n *inputs.TreeNode, col int, typeName string) core.Widget {\n", targetVar)
	b.WriteString("\t\tswitch col {\n")
	for _, col := range acts {
		a := ds.Columns[col].Action
		label := a.Label
		if label == "" {
			label = "Action"
		}
		fmt.Fprintf(&b, "\t\tcase %d:\n", col)
		fmt.Fprintf(&b, "\t\t\tb := inputs.NewButton(%s.ID()+%s+string(%s.RowKeyOf(n)), %s)\n",
			targetVar, strconv.Quote(fmt.Sprintf("-act%d-", col)), targetVar, strconv.Quote(label))
		b.WriteString("\t\t\tb.SetVariant(theme.ButtonText)\n")
		if a.Icon != "" {
			fmt.Fprintf(&b, "\t\t\tb.SetStartIcon(%s)\n", strconv.Quote(a.Icon))
		}
		fmt.Fprintf(&b, "\t\t\tb.SubscribeClicked(func() { %s.FireRowAction(%d, n) })\n", targetVar, col)
		b.WriteString("\t\t\treturn b\n")
	}
	// Computed factory: each func column renders one Label per row, computed
	// by its registry function from the row's record. No handler is emitted
	// here — like action buttons, behaviour rides a wire, not the dataset.
	for _, col := range funcs {
		c := ds.Columns[col]
		def := LookupFunc(c.Func.Func)
		call, err := emitFuncCall(def, recvVar, "n.Record", c.Func.Args)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&b, "\t\tcase %d:\n", col)
		fmt.Fprintf(&b, "\t\t\treturn inputs.NewLabel(%s.ID()+%s+string(%s.RowKeyOf(n)), %s)\n",
			targetVar, strconv.Quote(fmt.Sprintf("-func%d-", col)), targetVar, call)
	}
	b.WriteString("\t\t}\n\t\treturn nil\n\t}\n")
	// No handler is emitted here: the button's behaviour is a cased RowAction
	// wire in doc.Wires, emitted into Build() with the page's other handlers.
	// bindData renders the button and fires the signal; Build() answers it.
	return b.String(), nil
}

// emitDropdownCells renders the in-cell dropdown wiring into bindData: a
// Designer.CellDropdownFor factory over the dropdown columns, the per-row
// workflow-transition cache for any "transitions" column, and a per-frame pump
// that rebuilds cells as async options (relation rows, transitions) arrive.
// optsVar is the base ColumnOptions var emitColumnOptions declared (enum /
// relation options); it exists whenever the dataset has any option-backed
// column, which every enum/relation dropdown column is.
func emitDropdownCells(ds models.Dataset, base, targetVar string) string {
	cols := dropdownColumns(ds)
	if len(cols) == 0 {
		return ""
	}
	optsVar := base + "ColumnOptions"
	transVar := base + "Transitions"

	var transCols, relCols []int
	for _, col := range cols {
		c := ds.Columns[col]
		switch {
		case c.Dropdown == "transitions":
			transCols = append(transCols, col)
		case c.FilterSource != nil && c.FilterSource.Kind == "relation":
			relCols = append(relCols, col)
		}
	}

	var b strings.Builder
	if len(transCols) > 0 {
		fmt.Fprintf(&b, "\t%s := gqlsource.NewTransitionOptions(cfg.ServerURL, cfg.DataToken(), nil)\n", transVar)
	}
	fmt.Fprintf(&b, "\t%s.Designer.CellDropdownFor = func(n *inputs.TreeNode, col int) *inputs.CellDropdown {\n", targetVar)
	b.WriteString("\t\tswitch col {\n")
	for _, col := range cols {
		c := ds.Columns[col]
		fmt.Fprintf(&b, "\t\tcase %d:\n", col)
		switch {
		case c.Dropdown == "transitions":
			// Options are the legal human transitions out of the row's current
			// state (per-row, so keyed on the current state id); Value is that id,
			// Display the state's shown name — through StateLabel, so the cell reads
			// the same way as the states offered in its dropdown — and the cell is
			// read-only until the transitions land.
			fkPath := ""
			if c.FilterSource != nil {
				fkPath = c.FilterSource.FKField
			}
			fmt.Fprintf(&b, "\t\t\tcur := gqlsource.FormatRecordValue(n.Record, %s)\n", strconv.Quote(fkPath))
			fmt.Fprintf(&b, "\t\t\topts := gqlsource.AllowedMoves(n.Record, %s.For(cur))\n", transVar)
			fmt.Fprintf(&b, "\t\t\treturn &inputs.CellDropdown{Options: gqlsource.ComboOptions(opts), Value: cur, Display: gqlsource.StateLabel(gqlsource.FormatRecordValue(n.Record, %s)), Disabled: opts == nil}\n",
				strconv.Quote(c.Field))
		case c.FilterSource != nil && c.FilterSource.Kind == "relation":
			// A relation column shows the dotted label path but commits the FK id.
			fmt.Fprintf(&b, "\t\t\treturn &inputs.CellDropdown{Options: gqlsource.ComboOptions(%s.For(%d)), Value: gqlsource.FormatRecordValue(n.Record, %s), Display: gqlsource.FormatRecordValue(n.Record, %s)}\n",
				optsVar, col, strconv.Quote(c.FilterSource.FKField), strconv.Quote(c.Field))
		default:
			// Enum column: the displayed value IS the machine value.
			fmt.Fprintf(&b, "\t\t\treturn &inputs.CellDropdown{Options: gqlsource.ComboOptions(%s.For(%d)), Value: gqlsource.FormatRecordValue(n.Record, %s)}\n",
				optsVar, col, strconv.Quote(c.Field))
		}
	}
	b.WriteString("\t\t}\n\t\treturn nil\n\t}\n")

	if len(transCols) > 0 || len(relCols) > 0 {
		b.WriteString(emitDropdownPump(base, targetVar, transVar, optsVar, transCols, relCols))
	}
	return b.String()
}

// emitDropdownPump subscribes a per-frame hook on the target's update signal
// (alongside the binding's Poll subscription) that rebuilds dropdown cells
// as their async options arrive: transitions cells when the cache drains,
// relation cells the first time their options warm. Runs on the UI
// goroutine, so InvalidateColumnCells is safe.
func emitDropdownPump(base, targetVar, transVar, optsVar string, transCols, relCols []int) string {
	var b strings.Builder
	if len(relCols) > 0 {
		fmt.Fprintf(&b, "\t%sDropReady := map[int]bool{}\n", base)
	}
	fmt.Fprintf(&b, "\t%s.SubscribeUpdate(func() {\n", targetVar)
	if len(transCols) > 0 {
		fmt.Fprintf(&b, "\t\tif %s.Drain() {\n", transVar)
		for _, col := range transCols {
			fmt.Fprintf(&b, "\t\t\t%s.InvalidateColumnCells(%d)\n", targetVar, col)
		}
		b.WriteString("\t\t}\n")
	}
	if len(relCols) > 0 {
		b.WriteString("\t\tfor _, col := range []int{")
		parts := make([]string, len(relCols))
		for i, col := range relCols {
			parts[i] = strconv.Itoa(col)
		}
		b.WriteString(strings.Join(parts, ", "))
		b.WriteString("} {\n")
		fmt.Fprintf(&b, "\t\t\tif !%sDropReady[col] && len(%s.For(col)) > 0 {\n", base, optsVar)
		fmt.Fprintf(&b, "\t\t\t\t%sDropReady[col] = true\n", base)
		fmt.Fprintf(&b, "\t\t\t\t%s.InvalidateColumnCells(col)\n", targetVar)
		b.WriteString("\t\t\t}\n\t\t}\n")
	}
	b.WriteString("\t})\n")
	return b.String()
}
