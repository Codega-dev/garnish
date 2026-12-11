package cards

import (
	"testing"

	"example.com/garnish/app/catalog"
)

// Pointing a detail widget at the clicked row goes through a page wrapper
// (the picker offers page methods only): Tree.RowClicked → page.ShowBug,
// with the row's key projected into the string slot by the wire builder's
// field-projection default. That default is what lets a detail method take
// a plain id and stay ignorant of what selected it.
//
// This drives the matcher default directly, so it fails if that link stops
// holding.

// rowSignal returns the Tree's RowClicked signal entry from the live registry.
func rowSignal(t *testing.T, reg *catalog.Registry) catalog.SignalEntry {
	t.Helper()
	e := reg.Get("Tree")
	if e == nil {
		t.Fatal("Tree is not in the registry")
	}
	for _, s := range e.Signals {
		if s.Name == "RowClicked" {
			return s
		}
	}
	t.Fatal("Tree declares no RowClicked signal")
	return catalog.SignalEntry{}
}

// registerBugWidget puts a project-widget entry carrying SetRecordID in reg,
// the way InstallWireableMethods does after scanning widgets/.
func registerBugWidget(reg *catalog.Registry) {
	reg.Register(&catalog.Entry{
		Type:            "Bug",
		Description:     "Project widget — see widgets/Bug.glimmer.go",
		Constructor:     "NewBug",
		AcceptsChildren: false,
		Methods: []catalog.MethodEntry{
			{Name: "SetRecordID", ParamTypes: []string{"string"}, Doc: "points the record scope at one row id.", File: "bug.glimmer.go"},
		},
	})
}

// The generated setter's own signature is what makes it wireable, so a change
// to what gowrite emits (an extra parameter, a different name shape) has to
// show up here rather than as an empty picker in the designer.
func TestRecordWire_TheGeneratedSetterSignatureIsWireable(t *testing.T) {
	reg := catalog.New()
	registerBugWidget(reg)
	sig := rowSignal(t, reg)

	setter := catalog.MethodEntry{Name: "SetRecordID", ParamTypes: []string{"string"}}
	if !sigMethodMatch(sig, setter) {
		t.Error("SetRecordID(string) no longer matches a row signal — the Key projection is gone")
	}
	// The signal has to keep DECLARING the projection; the match above would
	// still pass on a signal that offered no fields at all if the matcher ever
	// loosened, and then the arg would silently default to a zero constant.
	var keyed bool
	for _, f := range sig.Fields {
		if f.Name == "Key" && f.Type == "string" {
			keyed = true
		}
	}
	if !keyed {
		t.Errorf("RowClicked declares no projectable string Key; fields = %+v", sig.Fields)
	}
}
