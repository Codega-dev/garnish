package pages

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/icons/material"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// The Connected column reads as a status light: a solid dot in the theme's
// success colour while connected, an empty ring of the same size in the
// neutral outline grey while not. Not connected is the resting state of a
// stopped plugin, not a fault, so it takes no error colour.
func TestPlugins_ConnectedIconsColoured(t *testing.T) {
	p := NewPlugins()
	tree, _ := core.FindByID(p, "Tree1").(*inputs.Tree)
	if tree == nil {
		t.Fatal("no Tree1")
	}
	cols := tree.Columns()
	if len(cols) == 0 || cols[0].Title != "Connected" {
		t.Fatalf("first column = %+v, want Connected", cols)
	}
	want := []inputs.ValueIcon{
		{Value: "true", Icon: "fiber_manual_record_fill", Color: theme.ColorValue{Token: "Success"}},
		{Value: "false", Icon: "fiber_manual_record", Color: theme.ColorValue{Token: "Outline"}},
	}
	got := cols[0].ValueIcons
	if len(got) != len(want) {
		t.Fatalf("Connected value icons = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("Connected value icons = %+v, want %+v", got, want)
		}
	}
	// A name the icon set does not know falls back to the value as text
	// ("true" / "false"), which would pass every check above.
	for _, e := range want {
		if material.Get(e.Icon, 16) == nil {
			t.Errorf("icon %q is not in the bundled icon set; the cell would show %q as text", e.Icon, e.Value)
		}
	}
}

// The Approved column shows the verdict as an icon, like Connected: a green
// check for approved, and distinct marks for the two verdicts that need the
// operator (pending) or were turned away (rejected), so neither reads as
// approved at a glance. The words stay the column's value: filters, the
// RowVisible rule hiding rejected rows, and the hover text all still read
// "approved" / "pending" / "rejected".
func TestPlugins_ApprovedIconsColoured(t *testing.T) {
	p := NewPlugins()
	tree, _ := core.FindByID(p, "Tree1").(*inputs.Tree)
	if tree == nil {
		t.Fatal("no Tree1")
	}
	cols := tree.Columns()
	last := len(cols) - 1
	if last < 0 || cols[last].Title != "Approved" {
		t.Fatalf("last column = %+v, want Approved", cols)
	}
	want := []inputs.ValueIcon{
		{Value: "approved", Icon: "check_circle", Color: theme.ColorValue{Token: "Success"}},
		{Value: "pending", Icon: "schedule", Color: theme.ColorValue{Token: "Warning"}},
		{Value: "rejected", Icon: "close", Color: theme.ColorValue{Token: "Error"}},
	}
	got := cols[last].ValueIcons
	if len(got) != len(want) {
		t.Fatalf("Approved value icons = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("Approved value icons = %+v, want %+v", got, want)
		}
	}
	// The verdict filter keys on the column's field, which an icon must not
	// disturb: the rule hiding rejected rows is still installed.
	if !treeProjectsApproval() {
		t.Error("Tree1 no longer projects the approved field; the rejected filter would hide nothing")
	}
}
