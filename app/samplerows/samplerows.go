package samplerows

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// Rows are the rows by widget id, each a string per column in column order.
type Rows map[string][][]string

// Parse reads the JSON object that Rows is.
func Parse(raw []byte) (Rows, error) {
	var data Rows
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, err
	}
	if data == nil {
		return nil, errors.New("top-level value must be an object keyed by widget id")
	}
	return data, nil
}

// Show gives tree a source with rows. A row shorter than the columns is padded with empty
// texts; a longer one is an error, and then tree is as it was.
func Show(tree *inputs.Tree, id string, rows [][]string) error {
	cols := tree.Columns()
	items := make([]inputs.Row, 0, len(rows))
	for i, row := range rows {
		if len(row) > len(cols) {
			return fmt.Errorf("row %d of %q has %d cells, the tree has %d columns", i+1, id, len(row), len(cols))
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
		items = append(items, inputs.Row{Key: inputs.RowKey("sample#" + strconv.Itoa(i)), Label: label, Texts: texts, Cells: cells})
	}
	tree.SetSource(&inputs.SliceSource[inputs.Row]{
		Items: items,
		Key:   func(r inputs.Row) inputs.RowKey { return r.Key },
		Row:   func(r inputs.Row) inputs.Row { return r },
	})
	return nil
}
