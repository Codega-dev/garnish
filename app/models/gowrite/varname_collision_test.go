package gowrite_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/gowrite"
	"example.com/garnish/app/projectwidgets"
)

// buildPage emits doc as a page in the pages package and returns the source.
func buildPage(t *testing.T, doc *models.Document, reg *catalog.Registry) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "host.glimmer.go")
	if err := os.WriteFile(path, []byte("package pages\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := gowrite.Build(path, doc, reg, "pages")
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	return string(out)
}

// declaredLocals returns every `name := …` declared inside the emitted Build().
func declaredLocals(src string) []string {
	var out []string
	for _, line := range strings.Split(src, "\n") {
		line = strings.TrimSpace(line)
		if i := strings.Index(line, " := "); i > 0 && !strings.Contains(line[:i], " ") {
			out = append(out, line[:i])
		}
	}
	return out
}

// Widget ids are the author's to choose and only have to be unique as STRINGS.
// The Go local each one becomes is a lossy normalisation of it — every rune
// that can't appear in an identifier folds to '_' — so a page holding "my-btn"
// and "my_btn" used to emit `my_btn := …` twice. That file parses (a redeclared
// short variable is a type error, not a syntax one), so the designer reported a
// clean save and the page simply stopped building.
func TestGowrite_DistinctIDsGetDistinctLocals(t *testing.T) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)

	for _, tc := range []struct{ name, a, b string }{
		{"hyphen vs underscore", "my-btn", "my_btn"},
		{"space vs hyphen", "my btn", "my-btn"},
		{"digit-leading vs underscore-leading", "1a", "_1a"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := models.New()
			doc.AddChild(doc.Root.ID, models.NodeJSON{Type: "Label", ID: tc.a})
			doc.AddChild(doc.Root.ID, models.NodeJSON{Type: "Label", ID: tc.b})

			src := buildPage(t, doc, reg)
			seen := map[string]bool{}
			for _, name := range declaredLocals(src) {
				if seen[name] {
					t.Fatalf("local %q declared twice — the page will not compile:\n%s", name, src)
				}
				seen[name] = true
			}
			// Both widgets still carry their authored ids, so the next
			// goread.Parse recovers them unchanged.
			for _, id := range []string{tc.a, tc.b} {
				if !strings.Contains(src, `"`+id+`"`) {
					t.Errorf("id %q missing from the emitted source:\n%s", id, src)
				}
			}
		})
	}
}

// Two nodes sharing one id would emit one Go local twice — a file that
// parses and does not compile, reported only when the author reopened the
// page (training.glimmer.go's two "dataset-type" widgets). The emitter
// refuses instead of writing the broken file.
func TestGowrite_DuplicateIDsError(t *testing.T) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)

	doc := models.New()
	doc.AddChild(doc.Root.ID, models.NodeJSON{Type: "Label", ID: "dataset-type"})
	doc.AddChild(doc.Root.ID, models.NodeJSON{Type: "ComboBox", ID: "dataset-type"})

	dir := t.TempDir()
	path := filepath.Join(dir, "host.glimmer.go")
	if err := os.WriteFile(path, []byte("package pages\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := gowrite.Build(path, doc, reg, "pages"); err == nil {
		t.Fatal("Build with duplicate widget ids should fail")
	} else if !strings.Contains(err.Error(), "duplicate widget id") {
		t.Fatalf("error should name the duplicate id, got: %v", err)
	}
}

// A wire must reference the same local the node was constructed under —
// otherwise the renamed sibling's subscription points at the wrong widget, or
// at an undefined name.
func TestGowrite_WiresUseTheDedupedLocal(t *testing.T) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)

	doc := models.New()
	doc.AddChild(doc.Root.ID, models.NodeJSON{Type: "Label", ID: "my-btn"})
	doc.AddChild(doc.Root.ID, models.NodeJSON{Type: "Button", ID: "my_btn"})
	doc.Wires = []models.Wire{{
		SenderID: "my_btn", SenderType: "Button", SignalName: "Clicked",
		ReceiverID: "", Method: "doThing",
	}}

	src := buildPage(t, doc, reg)
	// The Button is the second claimant, so it holds my_btn_2 — and the wire
	// must say so.
	if !strings.Contains(src, "my_btn_2 := ") {
		t.Fatalf("expected the second claimant to take a suffixed local:\n%s", src)
	}
	if !strings.Contains(src, "my_btn_2.Subscribe") {
		t.Errorf("the wire did not use the deduped local:\n%s", src)
	}
}
