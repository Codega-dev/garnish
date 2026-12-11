package goread

import (
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
)

// radioCardDoc builds a document whose root hosts a Card-variant RadioButton
// whose option 1 owns a Container holding a ComboBox — the shape the designer
// produces when you drop a dropdown into the second radio card (each card is a
// real Container; the drop lands inside it).
func radioCardDoc() *models.Document {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{
		Type: "RadioButton",
		ID:   "radio",
		Props: map[string]interface{}{
			"Options": []interface{}{"Table", "View", "Query"},
			"Variant": "RadioCard",
		},
	})
	doc.AddChild("radio", models.NodeJSON{
		Type:  "Container",
		ID:    "card1",
		Props: map[string]interface{}{"cardIndex": 1},
	})
	doc.AddChild("card1", models.NodeJSON{Type: "ComboBox", ID: "picker"})
	return doc
}

// TestRadioCard_EmitsAddCardChild: a Card radio emits each option's Container as
// radio.AddCardChild(i, container), after the container (and its content) is
// declared and populated.
func TestRadioCard_EmitsAddCardChild(t *testing.T) {
	got := string(writeViaCatalog(t, radioCardDoc()))
	if !strings.Contains(got, "AddCardChild(1, card1)") {
		t.Errorf("emitted source missing AddCardChild(1, card1)\n--- emitted ---\n%s", got)
	}
	if !strings.Contains(got, "SetVariant(inputs.RadioCard)") {
		t.Errorf("emitted source missing SetVariant(inputs.RadioCard)\n%s", got)
	}
	// The container's content is wired before the container is added to the card.
	iContent := strings.Index(got, "card1.AddChild(picker)")
	iWire := strings.Index(got, "AddCardChild(1, card1)")
	if iContent < 0 || iWire < 0 || iContent > iWire {
		t.Errorf("expected card1.AddChild(picker) before AddCardChild(1, card1) (content@%d wire@%d)\n%s", iContent, iWire, got)
	}
}

// TestRadioCard_RoundTripsViaParse: emit then parse must reconstruct the radio,
// its Card variant, the option-1 Container, and the ComboBox inside it.
func TestRadioCard_RoundTripsViaParse(t *testing.T) {
	src := writeViaCatalog(t, radioCardDoc())
	doc, err := ParseSource("rt.glimmer.go", src, catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v\n%s", err, src)
	}
	if len(doc.Root.Children) != 1 {
		t.Fatalf("root should have one child (the radio), got %d", len(doc.Root.Children))
	}
	radio := doc.Root.Children[0]
	if radio.Type != "RadioButton" {
		t.Fatalf("expected RadioButton, got %s", radio.Type)
	}
	// The Card variant converges onto the unified VariantName (the enum→catalog
	// migration), retiring the legacy Props["Variant"] key — just like Button.
	if radio.Props["VariantName"] != "Card" {
		t.Errorf("VariantName = %v, want Card", radio.Props["VariantName"])
	}
	if _, stillEnum := radio.Props["Variant"]; stillEnum {
		t.Errorf("legacy Props[Variant] should be retired after converge, got %v", radio.Props["Variant"])
	}
	if len(radio.Children) != 1 {
		t.Fatalf("radio should have one card Container, got %d", len(radio.Children))
	}
	card := radio.Children[0]
	if card.Type != "Container" {
		t.Errorf("card child type = %s, want Container", card.Type)
	}
	if idx, _ := card.Props["cardIndex"].(int); idx != 1 {
		t.Errorf("cardIndex = %v (%T), want 1", card.Props["cardIndex"], card.Props["cardIndex"])
	}
	if len(card.Children) != 1 || card.Children[0].Type != "ComboBox" {
		t.Errorf("card should hold the ComboBox, got %+v", card.Children)
	}

	// Re-emit the parsed (converged) doc: Card-ness is now carried by VariantName,
	// so the AddCardChild host wiring must still fire — else a save-after-reopen
	// silently drops the card's content.
	if got := string(writeViaCatalog(t, doc)); !strings.Contains(got, "AddCardChild(1, card1)") {
		t.Errorf("re-emit after convergence dropped AddCardChild(1, card1)\n--- emitted ---\n%s", got)
	}
}

// TestRadioRing_EmitsNoChildren: a Ring-variant radio is not a container — any
// stray child must not be emitted as AddCardChild (Ring has no card slots).
func TestRadioRing_EmitsNoChildren(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{
		Type:  "RadioButton",
		ID:    "radio",
		Props: map[string]interface{}{"Options": []interface{}{"a", "b"}}, // no Variant → Ring
	})
	doc.AddChild("radio", models.NodeJSON{
		Type:  "ComboBox",
		ID:    "picker",
		Props: map[string]interface{}{"cardIndex": 0},
	})
	got := string(writeViaCatalog(t, doc))
	if strings.Contains(got, "AddCardChild") {
		t.Errorf("Ring radio must not emit AddCardChild\n--- emitted ---\n%s", got)
	}
}
