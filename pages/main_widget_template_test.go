package pages

import (
	"os"
	"path/filepath"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/projectwidgets"
)

// TestScaffoldTemplatesParse confirms every New Project shell template
// parses in goread: the scaffold once emitted AddTab("Home",
// inputs.NewLabel(…)) with an inline constructor, which goread rejects
// ("second arg must be a bare identifier"), so no scaffolded project
// could be opened in the designer.
func TestScaffoldTemplatesParse(t *testing.T) {
	for _, v := range models.AppShellVariants() {
		kind := v.Kind
		src := shellGlimmerTemplate(kind)
		path := filepath.Join(t.TempDir(), "main_widget.glimmer.go")
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		reg := catalog.New()
		projectwidgets.RegisterAll(reg)
		if _, err := goread.Parse(path, reg); err != nil {
			t.Errorf("shell %q template does not parse: %v", kind, err)
		}
	}
}
