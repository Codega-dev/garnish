package canvasedit

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	_ "github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

func TestCheckRefusesUnknownWidget(t *testing.T) {
	reg := catalog.New()
	doc := models.New()
	err := Check(reg, doc, []Edit{{Op: OpInsert, Widget: "NopeWidget", Parent: doc.Root.ID}})
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "NopeWidget") {
		t.Fatalf("error does not name widget: %v", err)
	}
	if !strings.Contains(err.Error(), "Button") {
		t.Fatalf("error does not list allowed widgets: %v", err)
	}
}

func TestCheckRefusesUnknownVariant(t *testing.T) {
	reg := catalog.New()
	doc := models.New()
	err := Check(reg, doc, []Edit{{Op: OpSetVariant, Node: doc.Root.ID, Variant: "NopeVariant"}})
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "NopeVariant") {
		t.Fatalf("error does not name variant: %v", err)
	}
	if !strings.Contains(err.Error(), "Filled") {
		t.Fatalf("error does not list allowed variants: %v", err)
	}
}

func TestCheckRefusesUndeclaredField(t *testing.T) {
	reg := catalog.New()
	doc := models.New()
	err := Check(reg, doc, []Edit{{Op: OpSetField, Node: doc.Root.ID, Field: "NopeField", Value: "x"}})
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "NopeField") {
		t.Fatalf("error does not name field: %v", err)
	}
	if !strings.Contains(err.Error(), "Fill") {
		t.Fatalf("error does not list allowed fields: %v", err)
	}
}

func TestNearestVariantKeepsEffectiveValues(t *testing.T) {
	reg := catalog.New()
	node := &models.NodeJSON{Type: "Button", ID: "b", Props: map[string]interface{}{"Variant": theme.ButtonVariant(7)}}
	before := EffectiveFields(reg, node)
	NearestVariant(reg, node)
	after := EffectiveFields(reg, node)
	if node.Props["VariantName"] != "Close" {
		t.Fatalf("variant = %v, want Close", node.Props["VariantName"])
	}
	if _, ok := node.Props["Variant"]; ok {
		t.Fatal("repeated own value was not removed")
	}
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("effective values changed: before=%v after=%v", before, after)
	}
}

func TestStyleValueWithoutVariantNeedsVariant(t *testing.T) {
	reg := catalog.New()
	doc := models.New()
	_, err := Apply(reg, doc, []Edit{{Op: OpSetField, Node: doc.Root.ID, Field: "Fill", Value: ""}}, ApplyOptions{})
	if err == nil {
		t.Fatal("expected error")
	}
	var target ErrNeedsVariant
	if !errors.As(err, &target) {
		t.Fatalf("error is not ErrNeedsVariant: %v", err)
	}
	if target.Node != doc.Root.ID || target.Widget != "Container" || target.Field != "Fill" {
		t.Fatalf("ErrNeedsVariant = %+v", target)
	}
}

func TestCheckRefusesStyleField(t *testing.T) {
	reg := catalog.New()
	doc := models.New()
	err := Check(reg, doc, []Edit{{Op: OpSetField, Node: doc.Root.ID, Field: "style", Value: "{}"}})
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "style") {
		t.Fatalf("error does not name style: %v", err)
	}
}
