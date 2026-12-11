package pages

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"example.com/garnish/app/server/gqlsource"
	"example.com/garnish/app/server/schemaadmin"
	"github.com/ricochet2200/glimmer/inputs"
)

// serverManagedColumns are filled by the server (scope, ownership, audit
// stamps), so an inline edit never writes them.
var serverManagedColumns = map[string]bool{
	"group_id":      true,
	"owner_user_id": true,
	"created_at":    true,
	"updated_at":    true,
}

// fieldWritable reports whether an inline edit may write f: not the primary
// key, not a foreign key, not hidden and not server-managed.
func fieldWritable(f schemaadmin.FieldDesc) bool {
	return fieldRefusal(f) == ""
}

// fieldRefusal explains why f cannot be edited inline, or "" when it can.
func fieldRefusal(f schemaadmin.FieldDesc) string {
	switch {
	case f.PK:
		return f.Name + " is the row's key and cannot be edited."
	case f.FK != nil:
		return f.Name + " links to " + f.FK.Table + " and cannot be edited here."
	case f.Hidden:
		return f.Name + " is hidden and cannot be edited."
	case serverManagedColumns[f.Name]:
		return f.Name + " is set by the server and cannot be edited."
	}
	return ""
}

// editorFor is the in-cell editor a writable field's column gets: a number
// editor for the numeric DSL types, a checkbox for a bool, text otherwise (an
// enum's value is checked on commit by coerceCell). A field the server refuses
// gets none, so its column is read-only.
func editorFor(f schemaadmin.FieldDesc) inputs.CellEditor {
	if fieldRefusal(f) != "" {
		return inputs.CellEditor{}
	}
	base := strings.ToLower(f.Type)
	switch {
	case base == "int" || base == "integer" || base == "bigint" || base == "smallint",
		strings.HasPrefix(base, "decimal"), strings.HasPrefix(base, "numeric"),
		base == "float", base == "double", base == "real":
		return inputs.CellEditor{Kind: inputs.EditNumber}
	case base == "bool" || base == "boolean":
		return inputs.CellEditor{Kind: inputs.EditBool}
	}
	return inputs.CellEditor{Kind: inputs.EditText}
}

// setColumnEditors re-sets the tree's columns with the Editor each of cols'
// fields earns (none when with is false), so editing is declared per column.
func (tb *TableBrowser) setColumnEditors(with bool) {
	treeCols := tb.tree.Columns()
	for i := range treeCols {
		treeCols[i].Editor = inputs.CellEditor{}
		if with && i < len(tb.cols) {
			treeCols[i].Editor = editorFor(tb.cols[i].Field)
		}
	}
	tb.tree.SetColumns(treeCols)
}

// readOnlyReason says why a table of this kind is not editable here, or "" for
// a plain table. File, series and ticket blocks each write under their own
// rules, which a generic create/update/delete would bypass.
func readOnlyReason(td schemaadmin.TableDesc) string {
	switch {
	case td.IsFile:
		return td.Name + " is a file table: its rows change through file uploads, so it is read-only here."
	case td.IsSeries:
		return td.Name + " is a series table: its points are appended by their own API, so it is read-only here."
	case td.IsTicket:
		return td.Name + " is a ticket table: its rows change through workflow transitions, so it is read-only here."
	}
	return ""
}

// coerceCell converts the typed cell text into the JSON value the column's DSL
// type takes. An empty cell on a nullable non-text column is null.
func coerceCell(f schemaadmin.FieldDesc, text string) (any, error) {
	base := strings.ToLower(f.Type)
	trimmed := strings.TrimSpace(text)
	isText := !(base == "int" || base == "integer" || base == "bigint" || base == "smallint" ||
		strings.HasPrefix(base, "decimal") || strings.HasPrefix(base, "numeric") || base == "float" ||
		base == "double" || base == "real" || base == "bool" || base == "boolean" || base == "enum")
	if trimmed == "" && !isText {
		if f.Nullable {
			return nil, nil
		}
		return nil, fmt.Errorf("%s needs a value", f.Name)
	}
	switch {
	case base == "int" || base == "integer" || base == "bigint" || base == "smallint":
		n, err := strconv.ParseInt(trimmed, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("%s must be a whole number, not %q", f.Name, text)
		}
		return n, nil
	case strings.HasPrefix(base, "decimal") || strings.HasPrefix(base, "numeric") || base == "float" || base == "double" || base == "real":
		n, err := strconv.ParseFloat(trimmed, 64)
		if err != nil {
			return nil, fmt.Errorf("%s must be a number, not %q", f.Name, text)
		}
		return n, nil
	case base == "bool" || base == "boolean":
		switch strings.ToLower(trimmed) {
		case "true", "yes", "y", "1":
			return true, nil
		case "false", "no", "n", "0":
			return false, nil
		}
		return nil, fmt.Errorf("%s must be true or false, not %q", f.Name, text)
	case base == "enum":
		for _, v := range f.EnumValues {
			if v == trimmed {
				return v, nil
			}
		}
		return nil, fmt.Errorf("%s must be one of %s, not %q", f.Name, strings.Join(f.EnumValues, ", "), text)
	}
	return text, nil
}

// reloadAfterFailure tells the user why a write did not happen and re-fetches
// the rows so no cell keeps showing the rejected value.
func (tb *TableBrowser) reloadAfterFailure(src *gqlsource.Source, msg string) {
	tb.sayError(msg)
	src.Reload()
}

// configureEditing makes a plain table editable and leaves every other block
// kind read-only with the reason on the alert strip.
func (tb *TableBrowser) configureEditing() {
	if reason := readOnlyReason(tb.table); reason != "" {
		tb.say(reason, inputs.NoticeInfo)
		return
	}
	tb.say("", inputs.NoticeInfo)
	tb.setColumnEditors(true)
	tb.tree.Insertable, tb.tree.Deletable = true, true
	src, cols := tb.src, tb.cols
	// The tree commits by Field; the column index path stays for a caller
	// that has only an index. Both write through commit.
	commit := func(n *inputs.TreeNode, c browserColumn, text string) {
		if msg := fieldRefusal(c.Field); msg != "" {
			tb.reloadAfterFailure(src, msg)
			return
		}
		v, err := coerceCell(c.Field, text)
		if err != nil {
			tb.reloadAfterFailure(src, err.Error())
			return
		}
		id := tb.rowID(n)
		tb.async(func() {
			if err := src.Update(context.Background(), id, map[string]any{c.Key: v}); err != nil {
				tb.reloadAfterFailure(src, "Update failed: "+err.Error())
				return
			}
			tb.say("", inputs.NoticeInfo)
		})
	}
	tb.tree.Mutator = gqlsource.Mutator{
		Update: func(n *inputs.TreeNode, col int, text string) {
			if col >= 0 && col < len(cols) {
				commit(n, cols[col], text)
			}
		},
		UpdateByField: func(n *inputs.TreeNode, field, text string) {
			for _, c := range cols {
				if c.Key == field {
					commit(n, c, text)
					return
				}
			}
		},
		Insert: func(cells []string, done func(ok bool)) {
			fields := map[string]any{}
			for i, c := range cols {
				if i >= len(cells) || !c.Writable || strings.TrimSpace(cells[i]) == "" {
					continue
				}
				v, err := coerceCell(c.Field, cells[i])
				if err != nil {
					tb.sayError(err.Error())
					done(false)
					return
				}
				fields[c.Key] = v
			}
			tb.async(func() {
				if _, err := src.Create(context.Background(), fields); err != nil {
					tb.sayError("Insert failed: " + err.Error())
					done(false)
					return
				}
				tb.say("", inputs.NoticeInfo)
				done(true)
				src.Reload()
			})
		},
		Delete: func(n *inputs.TreeNode) {
			id := tb.rowID(n)
			tb.async(func() {
				if err := src.Delete(context.Background(), id); err != nil {
					tb.reloadAfterFailure(src, "Delete failed: "+err.Error())
					return
				}
				tb.say("", inputs.NoticeInfo)
			})
		},
	}
}

// rowID reports the server id of the tree row n.
func (tb *TableBrowser) rowID(n *inputs.TreeNode) string {
	if tb.rowKey != nil {
		return tb.rowKey(n)
	}
	return string(tb.tree.RowKeyOf(n))
}
