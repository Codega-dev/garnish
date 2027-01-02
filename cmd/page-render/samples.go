package main

import (
	"fmt"
	"os"
	"sort"

	"example.com/garnish/app/samplerows"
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
	data, err := samplerows.Parse(raw)
	if err != nil {
		return fmt.Errorf("samples: %v", err)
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
		if err := samplerows.Show(tree, id, data[id]); err != nil {
			return fmt.Errorf("samples: %w", err)
		}
	}
	return nil
}
