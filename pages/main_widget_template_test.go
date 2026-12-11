package pages

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/projectwidgets"
)

// TestScaffoldTemplatesParse confirms every New Project shell template
// parses in goread: the scaffold once emitted AddTab("Home",
// inputs.NewLabel(…)) with an inline constructor, which goread rejects
// ("second arg must be a bare identifier"), so no scaffolded project
// could be opened in the designer.
func TestScaffoldTemplatesParse(t *testing.T) {
	for _, kind := range AllShellKinds {
		src := shellGlimmerTemplate(kind, nil)
		path := filepath.Join(t.TempDir(), "main_widget.glimmer.go")
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		reg := catalog.New()
		projectwidgets.RegisterAll(reg)
		if _, err := goread.Parse(path, reg); err != nil {
			t.Errorf("shell %q template does not parse: %v", string(kind), err)
		}
	}
}

// TestScaffoldPluginTabsAreBareIdentifiers confirms the plugin-tab splice
// keeps goread's bare-identifier shape: the plugin constructors
// (NewPluginXxxPage) are unknown to the test registry, so this checks the
// source shape instead of parsing.
func TestScaffoldPluginTabsAreBareIdentifiers(t *testing.T) {
	bare := regexp.MustCompile(`^\s*\w+\.AddTab\("[^"]*", [A-Za-z_][A-Za-z0-9_]*\)$`)
	for _, kind := range []ShellKind{ShellRail, ShellTopTabs, ShellSearch} {
		src := shellGlimmerTemplate(kind, []string{"hello-world"})
		found := false
		for _, line := range strings.Split(src, "\n") {
			if !strings.Contains(line, ".AddTab(") {
				continue
			}
			found = true
			if !bare.MatchString(line) {
				t.Errorf("shell %q plugin tab not a bare identifier: %q", string(kind), strings.TrimSpace(line))
			}
		}
		if !found {
			t.Errorf("shell %q template has no AddTab lines", string(kind))
		}
	}
}
