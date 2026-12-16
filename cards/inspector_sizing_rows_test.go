package cards

import (
	"strings"
	"testing"

	"example.com/garnish/app/models"
)

// sizingLabels returns the Size section's row labels for the current selection.
func sizingLabels(in *Inspector) []string {
	var out []string
	for _, r := range in.layoutRows() {
		if strings.HasPrefix(string(r.Key), "size:") {
			out = append(out, r.Label)
		}
	}
	return out
}

// TestSizingRows_EditorOffersRowsNotFixedHeight guards the one-control rule: an
// Editor sizes its height in rows (Min rows / Max rows in the Fields table), and
// a Fixed Height is the same control in pixels — which silently wins over the
// row policy. Offering both would let an author set rows that do nothing, so
// the Size section drops Fixed Height and keeps Stretch V (the deliberate
// "fill the parent" override).
func TestSizingRows_EditorOffersRowsNotFixedHeight(t *testing.T) {
	in := NewInspector()
	in.SetSelection(&models.NodeJSON{Type: "Editor", ID: "notes"})

	labels := strings.Join(sizingLabels(in), ",")
	if strings.Contains(labels, "Fixed Height") {
		t.Errorf("Editor Size section still offers Fixed Height: %s", labels)
	}
	for _, want := range []string{"Fixed Width", "Stretch H", "Stretch V"} {
		if !strings.Contains(labels, want) {
			t.Errorf("Editor Size section missing %q: %s", want, labels)
		}
	}
}

// TestSizingRows_ContainerKeepsFixedHeight is the control case: a widget with no
// row policy keeps the full pixel-sizing set.
func TestSizingRows_ContainerKeepsFixedHeight(t *testing.T) {
	in := NewInspector()
	in.SetSelection(&models.NodeJSON{Type: "Container", ID: "box"})

	labels := strings.Join(sizingLabels(in), ",")
	for _, want := range []string{"Fixed Width", "Fixed Height", "Stretch H", "Stretch V"} {
		if !strings.Contains(labels, want) {
			t.Errorf("Container Size section missing %q: %s", want, labels)
		}
	}
}

// TestSizingRows_LegacyFixedHeightStaysVisible covers the other half of the
// dead-controls rule: a height pinned before the widget had a row policy still
// applies at load, so the row must stay on screen for the author to clear —
// hiding it would strand the editor at that height.
func TestSizingRows_LegacyFixedHeightStaysVisible(t *testing.T) {
	in := NewInspector()
	in.SetSelection(&models.NodeJSON{Type: "Editor", ID: "notes", Props: map[string]interface{}{
		"hints": map[string]interface{}{"fixedH": 300},
	}})

	labels := strings.Join(sizingLabels(in), ",")
	if !strings.Contains(labels, "Fixed Height") {
		t.Errorf("a pinned editor must keep its Fixed Height row to clear it: %s", labels)
	}
}
