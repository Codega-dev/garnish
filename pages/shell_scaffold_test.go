package pages

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestCreateNewProjectWithShell_Variants scaffolds one project per shell kind
// and checks the layout file carries that kind's chrome over the same pages:
// swapping kind must re-skin, never drop pages.
func TestCreateNewProjectWithShell_Variants(t *testing.T) {
	markers := map[ShellKind]string{
		ShellRail:    "NavRail",
		ShellTopTabs: "TabPrimary",
		ShellDrawer:  "NewDrawer",
		ShellSidebar: "DrawerPermanent",
		ShellSearch:  "main-search",
		ShellTopBar:  "main-nav-0",
	}
	for _, kind := range AllShellKinds {
		marker, ok := markers[kind]
		if !ok {
			t.Fatalf("no chrome marker for shell kind %q — extend markers with the new variant", kind)
		}
		dir := filepath.Join(t.TempDir(), "proj")
		if err := CreateNewProjectWithShell(dir, kind); err != nil {
			t.Fatalf("CreateNewProjectWithShell(%s): %v", kind, err)
		}
		src, err := os.ReadFile(filepath.Join(dir, "pages", "main_widget.glimmer.go"))
		if err != nil {
			t.Fatalf("read scaffolded layout (%s): %v", kind, err)
		}
		if !strings.Contains(string(src), marker) {
			t.Errorf("%s layout missing chrome marker %q", kind, marker)
		}
		// Fill contract: the root sets a layout engine and the expanding
		// child stretches, so the shell fills the main widget instead of
		// huddling in the corner at its natural size.
		for _, fill := range []string{"m.SetLayout(layout.", "SetStretch(1, 1)"} {
			if !strings.Contains(string(src), fill) {
				t.Errorf("%s layout missing fill marker %q", kind, fill)
			}
		}
		for _, page := range []string{"home-page", "settings-page"} {
			if !strings.Contains(string(src), page) {
				t.Errorf("%s layout missing shared page %q", kind, page)
			}
		}
	}
}

// TestCreateNewProject_DefaultsToRail keeps the legacy entry point on the
// rail shell.
func TestCreateNewProject_DefaultsToRail(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "proj")
	if err := CreateNewProject(dir); err != nil {
		t.Fatalf("CreateNewProject: %v", err)
	}
	src, err := os.ReadFile(filepath.Join(dir, "pages", "main_widget.glimmer.go"))
	if err != nil {
		t.Fatalf("read scaffolded layout: %v", err)
	}
	if !strings.Contains(string(src), "NavRail") {
		t.Error("default project is not a rail shell")
	}
}

// TestProjectDialog_ShellPicker pins the layout choice: rail by default,
// drawer when the third option is picked, rail when the dialog predates the
// picker and the radio is absent. The radio order matches AllShellKinds.
func TestProjectDialog_ShellPicker(t *testing.T) {
	d := NewProjectDialog()
	if got := d.Shell(); got != ShellRail {
		t.Fatalf("default Shell = %q, want rail", got)
	}
	d.shell.SelectedIndex = 1
	if got := d.Shell(); got != ShellTopTabs {
		t.Fatalf("Shell = %q, want top-tabs", got)
	}
	d.shell.SelectedIndex = 2
	if got := d.Shell(); got != ShellDrawer {
		t.Fatalf("Shell = %q, want drawer", got)
	}
	d.shell.SelectedIndex = 3
	if got := d.Shell(); got != ShellSidebar {
		t.Fatalf("Shell = %q, want sidebar", got)
	}
	d.shell.SelectedIndex = 4
	if got := d.Shell(); got != ShellSearch {
		t.Fatalf("Shell = %q, want search-header", got)
	}
	d.shell.SelectedIndex = 5
	if got := d.Shell(); got != ShellTopBar {
		t.Fatalf("Shell = %q, want top-bar", got)
	}
	d.shell = nil
	if got := d.Shell(); got != ShellRail {
		t.Fatalf("nil-radio Shell = %q, want rail", got)
	}
}
