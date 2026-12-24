package sourcetrip

import (
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/core"
)

// registerVisibleFixture registers a stub project widget under a unique
// name, so the visible-setter tests exercise the project-widget branches of
// ParseWithDrops and EmitInPackage without touching any real card
// registration (RegisterProjectWidget is idempotent and replaces its entry).
func registerVisibleFixture(t *testing.T) string {
	t.Helper()
	const name = "ProjectCardVisibleFixture"
	RegisterProjectWidget(name, ProjectWidget{
		Build: func(id string) core.Widget { return core.NewBaseWidget("fixture") },
		EmitGoCall: func(varName, id, targetPkg string) string {
			return varName + " := NewProjectCardVisibleFixture()"
		},
	})
	return name
}

// TestProjectWidgetHiddenRoundTrips: a declared SetVisible(false) on a
// project card parses into props["Visible"] = false, and emitting that node
// writes back the same two lines — the constructor and the hide setter — so
// a designed file can say the card starts hidden.
func TestProjectWidgetHiddenRoundTrips(t *testing.T) {
	typeName := registerVisibleFixture(t)
	call := parseCtorCall(t, "NewProjectCardVisibleFixture()")
	_, props, drops, err := ParseWithDrops(typeName, call, []SetterCall{
		setterCall(t, "SetVisible", "false", false),
	})
	if err != nil {
		t.Fatalf("ParseWithDrops: %v", err)
	}
	if len(drops) != 0 {
		t.Errorf("drops: got %v, want none", drops)
	}
	if v, ok := props["Visible"].(bool); !ok || v {
		t.Errorf("props[Visible]: got %#v, want false", props["Visible"])
	}

	lines, _, _ := EmitInPackage(typeName, "x", "", "", props)
	want := []string{"x := NewProjectCardVisibleFixture()", "x.SetVisible(false)"}
	if len(lines) != 2 || lines[0] != want[0] || lines[1] != want[1] {
		t.Errorf("emit: got %q, want %q", lines, want)
	}
}

// TestProjectWidgetShownEmitsOneLine: SetVisible(true) is recognised and
// records nothing (shown is the default), so the emitted file stays the one
// constructor line.
func TestProjectWidgetShownEmitsOneLine(t *testing.T) {
	typeName := registerVisibleFixture(t)
	call := parseCtorCall(t, "NewProjectCardVisibleFixture()")
	_, props, drops, err := ParseWithDrops(typeName, call, []SetterCall{
		setterCall(t, "SetVisible", "true", false),
	})
	if err != nil {
		t.Fatalf("ParseWithDrops: %v", err)
	}
	if len(drops) != 0 {
		t.Errorf("drops: got %v, want none", drops)
	}
	if _, ok := props["Visible"]; ok {
		t.Errorf("props[Visible]: got %#v, want no key", props["Visible"])
	}
	lines, _, _ := EmitInPackage(typeName, "x", "", "", props)
	if len(lines) != 1 || lines[0] != "x := NewProjectCardVisibleFixture()" {
		t.Errorf("emit: got %q, want one constructor line", lines)
	}
}

// TestProjectWidgetOtherSetterIsADrop: any other setter on a project card
// is reported as a drop naming the project card, instead of vanishing; the
// declared SetVisible(false) beside it is still kept.
func TestProjectWidgetOtherSetterIsADrop(t *testing.T) {
	typeName := registerVisibleFixture(t)
	call := parseCtorCall(t, "NewProjectCardVisibleFixture()")
	_, props, drops, err := ParseWithDrops(typeName, call, []SetterCall{
		setterCall(t, "SetVisible", "false", false),
		setterCall(t, "SetTitle", `"hello"`, false),
	})
	if err != nil {
		t.Fatalf("ParseWithDrops: %v", err)
	}
	if v, ok := props["Visible"].(bool); !ok || v {
		t.Errorf("props[Visible]: got %#v, want false (kept alongside the drop)", props["Visible"])
	}
	if len(drops) != 1 {
		t.Fatalf("drops: got %v, want one", drops)
	}
	if drops[0].Stmt != "SetTitle(…)" {
		t.Errorf("drop stmt: got %q, want SetTitle(…)", drops[0].Stmt)
	}
	if !strings.Contains(string(drops[0].Reason), "project card") {
		t.Errorf("drop reason: got %q, want a reason naming the project card", drops[0].Reason)
	}
}
