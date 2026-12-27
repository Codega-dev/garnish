package catalog

import (
	"reflect"
	"testing"

	glimcat "github.com/ricochet2200/glimmer/catalog"
)

func TestDefaultChildrenComeFromGlimmerStarter(t *testing.T) {
	reg := New()
	checkContainer := func(t *testing.T, typ string, seeds []ChildSeed, want int) {
		t.Helper()
		if len(seeds) != want {
			t.Fatalf("%s seeds = %+v, want %d", typ, seeds, want)
		}
		for _, s := range seeds {
			if s.Type != "Container" {
				t.Errorf("%s seed Type = %q, want Container", typ, s.Type)
			}
			if s.Props["layout"] != "Vertical" || s.Props["spacing"] != 8 {
				t.Errorf("%s seed Props = %v, want layout Vertical spacing 8", typ, s.Props)
			}
		}
	}
	checkContainer(t, "Stepper", reg.DefaultChildren("Stepper"), 3)
	for _, typ := range []string{"TabView", "Tabs", "SidebarTabs"} {
		checkContainer(t, typ, reg.DefaultChildren(typ), 1)
	}
	seeds := reg.DefaultChildren("BadgeOverlay")
	if len(seeds) != 1 || seeds[0].Type != "Button" {
		t.Fatalf("BadgeOverlay seeds = %+v, want one Button", seeds)
	}
	if got := seeds[0].Props["VariantName"]; got != "Icon" {
		t.Errorf("BadgeOverlay seed VariantName = %v, want Icon", got)
	}
	if got := seeds[0].Props["IconName"]; got != "notifications" {
		t.Errorf("BadgeOverlay seed IconName = %v, want notifications", got)
	}
	if got := seeds[0].Props["Tooltip"]; got != "Notifications" {
		t.Errorf("BadgeOverlay seed Tooltip = %v, want Notifications", got)
	}
}

func TestDefaultPropsCarryGlimmerStarterFields(t *testing.T) {
	reg := New()
	checked := 0
	for _, w := range glimcat.All() {
		if len(w.Starter.Fields) == 0 {
			continue
		}
		checked++
		dp := reg.DefaultProps(w.Name)
		if dp == nil {
			t.Fatalf("DefaultProps(%s) = nil", w.Name)
		}
		for _, f := range w.Starter.Fields {
			want := starterPropValue(w.Name, f)
			if got := dp[f.Field]; !reflect.DeepEqual(got, want) {
				t.Errorf("DefaultProps(%s)[%s] = %#v, want %#v", w.Name, f.Field, got, want)
			}
		}
	}
	if checked == 0 {
		t.Fatal("no glimmer catalog widget carries Starter.Fields")
	}
}
