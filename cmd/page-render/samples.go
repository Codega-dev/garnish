package main

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strconv"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// applySamples reads a -samples JSON file and fills each named Tree, Table or
// List with the rows given for it. The file is a JSON object keyed by widget
// id; each value is an array of rows, each row an array of strings, one per
// column in column order:
//
//	{"people-tree": [["Sam Iyer", "Editor", "Entra sync"], ["Lee Park", "Viewer", "Request 412"]]}
//
// Rows with fewer strings than the Tree has columns are padded with empty
// strings. It runs before core.PreviewTree, so the filled Trees already hold
// a source and Preview leaves them alone. A malformed file, an id that names
// no Tree, Table or List, or a row wider than the Tree's columns is an error
// prefixed "samples: " — main exits non-zero and writes no picture.
func applySamples(root core.Widget, path string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("samples: %w", err)
	}
	var data map[string][][]string
	// Decode with UseNumber-style strictness via a second pass: plain
	// Unmarshal into [][]string already rejects non-string cells and
	// non-array rows, but it accepts a top-level array or other shapes
	// only when they fail to fit map[string][][]string — which they do.
	// A nil result (JSON null) is not the required object shape either.
	if err := json.Unmarshal(raw, &data); err != nil {
		return fmt.Errorf("samples: %v", err)
	}
	if data == nil {
		return fmt.Errorf("samples: top-level value must be an object keyed by widget id")
	}
	// Deterministic error order when several ids are bad.
	ids := make([]string, 0, len(data))
	for id := range data {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		tree, ok := core.FindByID(root, id).(*inputs.Tree)
		if !ok {
			return fmt.Errorf("samples: no Tree, Table or List with id %q", id)
		}
		if err := fillSampleTree(tree, id, data[id]); err != nil {
			return err
		}
	}
	return nil
}

// fillSampleTree gives tree a SliceSource[inputs.Row] holding one Row per
// given row: Label the first string, Texts the strings, Cells one
// inputs.NewLabel per string. Rows shorter than the column count are padded
// with empty strings; a row longer than the column count is refused.
func fillSampleTree(tree *inputs.Tree, id string, rows [][]string) error {
	cols := tree.Columns()
	items := make([]inputs.Row, 0, len(rows))
	for i, row := range rows {
		if len(row) > len(cols) {
			return fmt.Errorf("samples: row %d of %q has %d cells, the tree has %d columns", i+1, id, len(row), len(cols))
		}
		texts := make([]string, len(cols))
		cells := make([]core.Widget, len(cols))
		copy(texts, row)
		for j := range cols {
			cells[j] = inputs.NewLabel(fmt.Sprintf("%s-sample-%d-%d", id, i, j), texts[j])
		}
		label := ""
		if len(texts) > 0 {
			label = texts[0]
		}
		items = append(items, inputs.Row{
			Key:   inputs.RowKey("sample#" + strconv.Itoa(i)),
			Label: label,
			Texts: texts,
			Cells: cells,
		})
	}
	tree.SetSource(&inputs.SliceSource[inputs.Row]{
		Items: items,
		Key:   func(r inputs.Row) inputs.RowKey { return r.Key },
		Row:   func(r inputs.Row) inputs.Row { return r },
	})
	return nil
}
