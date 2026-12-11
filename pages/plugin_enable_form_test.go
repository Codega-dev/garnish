package pages

import (
	"errors"
	"testing"

	"example.com/garnish/app/accessrequests"
)

// TestPluginEnableFormIsDeclared: the enable dialog's body is a declared
// card; the open-time variability (options, selection, the notice) rides
// the arguments and never changes the declared child set.
func TestPluginEnableFormIsDeclared(t *testing.T) {
	ids := func(f *enableForm) []string {
		out := make([]string, 0, 3)
		for _, c := range f.body.Children() {
			out = append(out, c.ID())
		}
		return out
	}
	want := []string{"plugin-enable-info", "plugin-enable-group-picker", "plugin-enable-failure"}
	eq := func(got, want []string) bool {
		if len(got) != len(want) {
			return false
		}
		for i := range got {
			if got[i] != want[i] {
				return false
			}
		}
		return true
	}

	groups3 := []accessrequests.Group{{ID: "g-a", Name: "a"}, {ID: "g-b", Name: "b"}, {ID: "g-c", Name: "c"}}
	f := newEnableForm(enableFixtureSummary, groups3)
	if got := ids(f); !eq(got, want) {
		t.Fatalf("children = %v, want %v", got, want)
	}
	if f.failure.Base().IsVisible() {
		t.Fatal("failure notice is visible; it must start hidden")
	}
	if got := f.picker.Options(); len(got) != 3 {
		t.Fatalf("picker offers %v, want the 3 groups", got)
	}
	if len(f.picker.Selection()) != 0 || f.picker.Value() != "" {
		t.Fatalf("picker opens with %q chosen; the group must be an explicit choice", f.picker.Value())
	}

	sole := newEnableForm(enableFixtureSummary, []accessrequests.Group{{ID: "g-a", Name: "a"}})
	if got := sole.picker.Selection(); len(got) != 1 || got[0] != 0 {
		t.Fatalf("sole group not selected: %v", got)
	}
	if v := sole.picker.Value(); v != "g-a" {
		t.Fatalf("sole group value = %q, want g-a", v)
	}

	none := newEnableForm(enableFixtureSummary, nil)
	if got := none.picker.Options(); len(got) != 0 {
		t.Fatalf("no groups offered, got %v", got)
	}

	f.fail(errors.New("x"))
	if !f.failure.Base().IsVisible() {
		t.Fatal("failure notice is hidden after fail")
	}
	if got := ids(f); !eq(got, want) {
		t.Fatalf("children after fail = %v, want %v", got, want)
	}
}
