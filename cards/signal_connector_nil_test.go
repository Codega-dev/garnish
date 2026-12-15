package cards

import (
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
)

// TestSignalConnectorNilRegistryDoc covers a connector declared in a
// glimmer file: built with nil registry and doc, it must not panic and
// must page no rows; after SetRegistry, UpdateDocument and SetSource the
// source's signals appear.
func TestSignalConnectorNilRegistryDoc(t *testing.T) {
	sc := NewSignalConnector("sc", nil, nil)
	if sc == nil {
		t.Fatal("nil connector")
	}
	if findHeading(sc, "Clicked") != nil {
		t.Error("a connector without registry or doc should page no rows")
	}

	reg := catalog.New()
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Button", ID: "btn"})
	sc.SetRegistry(reg)
	sc.UpdateDocument(doc)
	sc.SetSource("btn", "Button")
	if findHeading(sc, "Clicked") == nil {
		t.Error("after wiring registry + doc + source, the Button's Clicked heading is missing")
	}
}
