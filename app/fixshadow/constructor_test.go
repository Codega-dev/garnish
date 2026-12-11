package fixshadow

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/garnish/app/fixset"
	"example.com/garnish/app/review"
)

// Most real constructors take more than an id — NewButton(id, text),
// NewAccordion(id, title) — which under the old rule meant NO instant preview
// for most of the queue: the toggle silently degraded to "(restarts)", which
// is the regression the user called out. The registrar's New closure is a
// working func(id string) core.Widget for exactly this widget, so it becomes
// the preview constructor.
func TestGenerate_AdaptsARegistrarClosureWhenTheConstructorNeedsMoreThanAnID(t *testing.T) {
	glimmer := t.TempDir()
	dir := filepath.Join(glimmer, "inputs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, dir, "button.go", "package inputs\n\nfunc NewButton(id, text string) *Button { return &Button{} }\n\ntype Button struct{}\n")
	write(t, dir, "catalog_register.go", "package inputs\n\nimport (\n\t\"github.com/ricochet2200/glimmer/catalog\"\n\t\"github.com/ricochet2200/glimmer/core\"\n)\n\nfunc init() {\n\tcatalog.Register(catalog.Widget{\n\t\tName: \"Button\",\n\t\tNew:  func(id string) core.Widget { return NewButton(id, \"\") },\n\t})\n}\n")
	for _, args := range [][]string{
		{"init"}, {"config", "user.email", "t@example.com"}, {"config", "user.name", "T"},
		{"add", "."}, {"commit", "-m", "init"},
	} {
		git(t, glimmer, args...)
	}

	roots := map[string]string{"glimmer": glimmer, "garnish": t.TempDir()}
	fix := fixset.Fix{BugID: "bug-btn", Repo: "glimmer",
		Path: "inputs/button.go", Component: "glimmer/inputs/button"}

	shadows, skips, err := Generate(roots, roots, []fixset.Fix{fix})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if len(shadows) != 1 {
		t.Fatalf("shadows = %+v, skips = %+v; want the adapted preview", shadows, skips)
	}
	if shadows[0].Call != adapterName+"(id)" {
		t.Fatalf("Call = %q, want the registrar adapter", shadows[0].Call)
	}

	gen := filepath.Join(roots["garnish"], "internal", "fixshadow", "gen", "fix_bug_btn", "inputs")
	adapter, err := os.ReadFile(filepath.Join(gen, "fixshadow_ctor_gen.go"))
	if err != nil {
		t.Fatalf("no adapter file written: %v", err)
	}
	for _, want := range []string{"FixshadowBefore", `NewButton(id, "")`, "core.Widget"} {
		if !strings.Contains(string(adapter), want) {
			t.Errorf("adapter lacks %q:\n%s", want, adapter)
		}
	}
	if strings.Contains(string(adapter), "glimmer/catalog") {
		t.Errorf("adapter drags in the catalog import, which the shadow must never touch:\n%s", adapter)
	}
	// The registrar itself must still be gone — a shadow that registers panics
	// the catalog on the duplicate name.
	if _, err := os.Stat(filepath.Join(gen, "catalog_register.go")); !os.IsNotExist(err) {
		t.Error("the registrar file survived; its init would panic the catalog")
	}
	// And the registry calls through the adapter.
	registry, err := os.ReadFile(filepath.Join(roots["garnish"], "internal", "fixshadow", "gen", "registry_gen.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(registry), "."+adapterName+"(id)") {
		t.Errorf("registry does not call the adapter:\n%s", registry)
	}
}

// Garnish project widgets construct with no arguments at all (NewFontCard()),
// so that form previews too — the id the registry hands over is unused.
func TestGenerate_AcceptsANoArgConstructor(t *testing.T) {
	review.RegisterProjectWidget("FontCard")
	garnishSrc := t.TempDir()
	dir := filepath.Join(garnishSrc, "widgets")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, dir, "font_card.go", "package widgets\n\nfunc NewFontCard() *FontCard { return &FontCard{} }\n\ntype FontCard struct{}\n")
	for _, args := range [][]string{
		{"init"}, {"config", "user.email", "t@example.com"}, {"config", "user.name", "T"},
		{"add", "."}, {"commit", "-m", "init"},
	} {
		git(t, garnishSrc, args...)
	}

	roots := map[string]string{"garnish": t.TempDir(), "garnish-src": garnishSrc}
	// The fix lives in the garnish repo itself; roots keys are fixset repo
	// labels, so wire the source checkout under its label.
	roots["garnish"] = garnishSrc

	fix := fixset.Fix{BugID: "bug-fc", Repo: "garnish",
		Path: "widgets/font_card.go", Component: "garnish/widgets/font_card"}

	shadows, skips, err := Generate(roots, roots, []fixset.Fix{fix})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if len(shadows) != 1 {
		t.Fatalf("shadows = %+v, skips = %+v; want the no-arg preview", shadows, skips)
	}
	if shadows[0].Call != "NewFontCard()" {
		t.Fatalf("Call = %q, want NewFontCard()", shadows[0].Call)
	}
}
