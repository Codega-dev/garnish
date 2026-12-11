package models

import (
	"testing"

	"github.com/ricochet2200/glimmer/catalog"
)

// TestDocument_CloneIsIndependent confirms the deep-copy guarantee:
// editing the clone's Root fields (ID, Children, Props) never bleeds back
// to the original. This is the load-bearing property the undo stack
// relies on — every history snapshot is a Clone, so a stale snapshot
// must not change when the live doc changes.
func TestDocument_CloneIsIndependent(t *testing.T) {
	d := New()
	d.Root.Props["spacing"] = 8
	d.Root.Children = append(d.Root.Children, NodeJSON{
		Type:  "Button",
		ID:    "btn-1",
		Props: map[string]interface{}{"text": "OK"},
	})

	clone := d.Clone()
	clone.Root.ID = "mutated-root"
	clone.Root.Children = nil
	clone.Root.Props["spacing"] = 999

	if got := d.Root.ID; got != "root" {
		t.Errorf("original root id mutated: got %q, want root", got)
	}
	if got := len(d.Root.Children); got != 1 {
		t.Errorf("original children mutated: got %d, want 1", got)
	}
	if got := d.Root.Props["spacing"]; got != 8 {
		t.Errorf("original spacing mutated: got %v, want 8", got)
	}
}

// TestCloneVariants_CopiesDescendants pins that variant duplication
// carries the Descendants list as an independent copy: mutating the
// clone's rule overrides must not bleed back into the source variant.
func TestCloneVariants_CopiesDescendants(t *testing.T) {
	src := []catalog.Variant{{
		Base: "RuleEditor", Name: "Full",
		Descendants: []catalog.DescendantRule{{
			Role: "rule-field", Base: "ComboBox",
			Overrides: []catalog.FieldOverride{{Field: "Variant", Value: 1}},
		}},
	}}
	got := cloneVariants(src)
	if len(got) != 1 || len(got[0].Descendants) != 1 {
		t.Fatalf("clone dropped the Descendants list: %+v", got)
	}
	got[0].Descendants[0].Overrides[0].Value = 2
	got[0].Descendants[0].Role = "mutated"
	if src[0].Descendants[0].Overrides[0].Value != 1 || src[0].Descendants[0].Role != "rule-field" {
		t.Errorf("clone shares descendant state with source: %+v", src[0].Descendants)
	}
}

// TestCloneDatasets_CopiesColumnValues pins that a column's design-time
// Values note is deep-copied, not aliased: mutating the clone's note must not
// bleed back into the source document (an undo snapshot would rewrite the
// live provenance).
func TestCloneDatasets_CopiesColumnValues(t *testing.T) {
	in := []Dataset{{
		Name: "tasks",
		Columns: []ColumnBinding{
			{Field: "status", Values: &ColumnValues{Source: "data", At: "2026-11-27", Rows: 3}},
		},
	}}
	got := cloneDatasets(in)
	if len(got) != 1 || got[0].Columns[0].Values == nil {
		t.Fatalf("clone dropped the Values note: %+v", got)
	}
	got[0].Columns[0].Values.At = "1999-01-01"
	got[0].Columns[0].Values.Rows = 0
	if in[0].Columns[0].Values.At != "2026-11-27" || in[0].Columns[0].Values.Rows != 3 {
		t.Errorf("clone aliases the source Values note: %+v", in[0].Columns[0].Values)
	}
}
