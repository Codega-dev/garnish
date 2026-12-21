package gowrite

import (
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
)

func emitShellDoc(t *testing.T) string {
	t.Helper()
	page := func(id, title, icon string, badge int) models.NodeJSON {
		props := map[string]interface{}{"layout": "Vertical", "pageTitle": title, "pageIcon": icon}
		if badge > 0 {
			props["pageBadge"] = badge
		}
		return models.NodeJSON{Type: "Container", ID: id, Props: props}
	}
	area := func(id, name string) models.NodeJSON {
		return models.NodeJSON{Type: "Button", ID: id, Props: map[string]interface{}{"shellArea": name}}
	}
	doc := models.New()
	doc.Root.Props = map[string]interface{}{"layout": "Vertical"}
	doc.AddChild("root", models.NodeJSON{
		Type:  "AppShell",
		ID:    "shell",
		Props: map[string]interface{}{"Nav": "ShellRail"},
		Children: []models.NodeJSON{
			area("brand", "brand"),
			area("search", "header"),
			area("avatar", "actions"),
			page("home", "Home", "home", 0),
			page("inbox", "Inbox", "mail", 7),
		},
	})
	src, err := EmitFile(catalog.New(), doc, "main", "Page")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	return string(src)
}

func wantLines(t *testing.T, src string, lines ...string) {
	t.Helper()
	for _, line := range lines {
		if !strings.Contains(src, line) {
			t.Errorf("missing %q in:\n%s", line, src)
		}
	}
}

func TestGowrite_AppShellAddPage(t *testing.T) {
	wantLines(t, emitShellDoc(t),
		`shell.AddPage("Home", "home", home)`,
		`shell.AddPage("Inbox", "mail", inbox)`)
}

func TestGowrite_AppShellAreas(t *testing.T) {
	src := emitShellDoc(t)
	wantLines(t, src,
		"shell.Brand().AddChild(brand)",
		"shell.Header().AddChild(search)",
		"shell.Actions().AddChild(avatar)")
	if strings.Contains(src, "shell.AddChild(") {
		t.Errorf("an AppShell child was added outside its areas and pages:\n%s", src)
	}
}

func TestGowrite_AppShellNav(t *testing.T) {
	wantLines(t, emitShellDoc(t), "shell.SetNav(inputs.ShellRail)")
}

// The badge index counts pages, not the area children before them.
func TestGowrite_AppShellPageBadge(t *testing.T) {
	src := emitShellDoc(t)
	wantLines(t, src, "shell.SetPageBadgeCount(1, 7)")
	if n := strings.Count(src, "SetPageBadgeCount"); n != 1 {
		t.Errorf("SetPageBadgeCount lines = %d, want 1:\n%s", n, src)
	}
}
