package gowrite

import (
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/goread"
)

// TestRoundTrip_EditorRowBounds guards the inspector's Min rows / Max rows
// controls on an Editor: the values must reach the emitted source and parse
// back into the node's props. They were dropped before — the editors package is
// curated in genwidgetschema, so a field missing from that allow-list is
// inspector-editable but invisible to emit and parse, and every edit vanished
// on the next load.
func TestRoundTrip_EditorRowBounds(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Editor", ID: "notes", Props: map[string]interface{}{
		"MinRows": 6,
		"MaxRows": 20,
	}})

	src, err := EmitFile(catalog.New(), doc, "pages", "Board")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	got := string(src)
	for _, want := range []string{"notes.MinRows = 6", "notes.MaxRows = 20"} {
		if !strings.Contains(got, want) {
			t.Errorf("emitted file missing %q:\n%s", want, got)
		}
	}

	parsed, err := goread.ParseSource("board.glimmer.go", src, catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v\n--- emitted ---\n%s", err, got)
	}
	node, ok := findNodeByID(parsed.Root, "notes")
	if !ok {
		t.Fatalf("editor node not found after parse")
	}
	if v, _ := node.Props["MinRows"].(int); v != 6 {
		t.Errorf("MinRows = %v (%T), want 6", node.Props["MinRows"], node.Props["MinRows"])
	}
	if v, _ := node.Props["MaxRows"].(int); v != 20 {
		t.Errorf("MaxRows = %v (%T), want 20", node.Props["MaxRows"], node.Props["MaxRows"])
	}
}

func findNodeByID(n models.NodeJSON, id string) (models.NodeJSON, bool) {
	if n.ID == id {
		return n, true
	}
	for _, c := range n.Children {
		if got, ok := findNodeByID(c, id); ok {
			return got, true
		}
	}
	return models.NodeJSON{}, false
}

// TestRoundTrip_EditorVariant guards the chrome picker. The variant is not just
// paint: the row bounds and the stretch weight both default from it, so a Page
// that reloaded as a Field would come back boxed AND capped at 12 rows. It is a
// curated schema field for that reason.
func TestRoundTrip_EditorVariant(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Editor", ID: "body", Props: map[string]interface{}{
		"Variant": "EditorPage",
	}})

	src, err := EmitFile(catalog.New(), doc, "pages", "Board")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	got := string(src)
	if want := "body.SetVariant(theme.EditorPage)"; !strings.Contains(got, want) {
		t.Errorf("emitted file missing %q:\n%s", want, got)
	}

	parsed, err := goread.ParseSource("board.glimmer.go", src, catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v", err)
	}
	node, ok := findNodeByID(parsed.Root, "body")
	if !ok {
		t.Fatal("editor node not found after parse")
	}
	if v, _ := node.Props["Variant"].(string); v != "EditorPage" {
		t.Errorf("Variant = %v, want EditorPage", node.Props["Variant"])
	}
}
