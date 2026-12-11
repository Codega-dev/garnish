package pages

import (
	"strings"
	"testing"

	"example.com/garnish/app/accessrequests"
)

var enableFixtureSummary = &accessrequests.PluginSummary{Name: "mci", Templates: []accessrequests.RoleTemplate{{Name: "mci_user"}, {Name: "mci_executor"}}}

func enableFormFixture() *enableForm {
	groups := []accessrequests.Group{{ID: "g-system", Name: "system"}, {ID: "g-acme", Name: "acme"}}
	return newEnableForm(enableFixtureSummary, groups)
}

// TestEnableForm_SoleGroupIsChosen: with one group there is nothing to
// choose, so it is selected, previewed, and what Enable sends.
func TestEnableForm_SoleGroupIsChosen(t *testing.T) {
	f := newEnableForm(enableFixtureSummary, []accessrequests.Group{{ID: "g-system", Name: "system"}})
	id, ok := f.groupID()
	if !ok || id != "g-system" {
		t.Fatalf("groupID = %q, %v; want the sole group chosen", id, ok)
	}
	if h := f.picker.HelperText(); !strings.HasPrefix(h, "Syncs 2 templates into system") {
		t.Errorf("helper text = %q, want the sync preview", h)
	}
}

// TestEnableForm_StartsWithNoGroup pins the bug the dialog shipped with:
// the picker showed its first group while Enable sent none. With several
// groups it opens with nothing chosen, so the trigger and the request agree.
func TestEnableForm_StartsWithNoGroup(t *testing.T) {
	f := enableFormFixture()
	if v := f.picker.Value(); v != "" {
		t.Fatalf("picker opens with %q chosen; the group must be an explicit choice", v)
	}
	if _, ok := f.groupID(); ok {
		t.Fatal("groupID reported a group with none chosen")
	}
	trigger := f.picker.Trigger()
	if !trigger.Error() || trigger.ErrorText() != "Choose a group" {
		t.Errorf("missing choice: error=%v text=%q, want the picker's own error text", trigger.Error(), trigger.ErrorText())
	}
}

// TestEnableForm_ChoiceClearsErrorAndPreviews: choosing a group clears
// the error, previews the sync as helper text, and is what Enable sends.
func TestEnableForm_ChoiceClearsErrorAndPreviews(t *testing.T) {
	f := enableFormFixture()
	f.groupID() // put the picker in error first
	f.picker.SetSelected(1, true)
	f.syncPicker()
	id, ok := f.groupID()
	if !ok || id != "g-acme" {
		t.Fatalf("groupID = %q, %v; want g-acme", id, ok)
	}
	trigger := f.picker.Trigger()
	if trigger.Error() || trigger.ErrorText() != "" {
		t.Errorf("error state survived a choice: %v %q", trigger.Error(), trigger.ErrorText())
	}
	if h := f.picker.HelperText(); !strings.HasPrefix(h, "Syncs 2 templates into acme") {
		t.Errorf("helper text = %q", h)
	}
}
