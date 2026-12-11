package widgetembed

import (
	"testing"

	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

func TestWidgetEmbed_MaterializesButtonFromAttrs(t *testing.T) {
	we := New("btn-1", map[string]any{
		AttrTypeName: "*inputs.Button",
		AttrProps:    map[string]interface{}{"text": "Go"},
	})
	if we.Widget() == nil {
		t.Fatal("Widget() returned nil — sourcetrip.Construct should have built a Button")
	}
	b, ok := we.Widget().(*inputs.Button)
	if !ok {
		t.Fatalf("Widget() returned %T, want *inputs.Button", we.Widget())
	}
	if b.Text != "Go" {
		t.Errorf("Button.Text = %q, want %q", b.Text, "Go")
	}
}

func TestWidgetEmbed_WidgetIdentityIsStable(t *testing.T) {
	// InteractiveEmbed contract: Widget() must return the same pointer
	// on every call. The editor relies on identity for focus tracking
	// and hit-test caching.
	we := New("btn-2", map[string]any{
		AttrTypeName: "*inputs.Button",
		AttrProps:    map[string]interface{}{"text": "Hi"},
	})
	w1 := we.Widget()
	w2 := we.Widget()
	if w1 != w2 {
		t.Errorf("Widget() identity unstable: %p vs %p", w1, w2)
	}
}

func TestWidgetEmbed_KindIsWidget(t *testing.T) {
	we := New("any", nil)
	if we.Kind() != "widget" {
		t.Errorf("Kind() = %q, want %q", we.Kind(), "widget")
	}
}

func TestWidgetEmbed_NilAttrsIsSafe(t *testing.T) {
	we := New("any", nil)
	if we.Widget() != nil {
		t.Error("nil attrs should leave widget unmaterialised")
	}
	if got := we.Measure(); got.W != 0 || got.H != 0 {
		t.Errorf("nil widget Measure: got %+v, want zero", got)
	}
	// Paint must not panic on nil widget.
	we.Paint(nil, render.Point{})
}

func TestWidgetEmbed_UnknownTypeNameIsSafe(t *testing.T) {
	we := New("any", map[string]any{
		AttrTypeName: "*nonexistent.Thing",
	})
	if we.Widget() != nil {
		t.Error("unknown typeName should leave widget unmaterialised")
	}
}

func TestWidgetEmbed_ExposesTypeNameAndProps(t *testing.T) {
	props := map[string]interface{}{"text": "Click"}
	we := New("btn-3", map[string]any{
		AttrTypeName: "*inputs.Button",
		AttrProps:    props,
	})
	if we.TypeName() != "*inputs.Button" {
		t.Errorf("TypeName() = %q, want *inputs.Button", we.TypeName())
	}
	if got := we.Props(); got == nil || got["text"] != "Click" {
		t.Errorf("Props() = %v, want map with text=Click", got)
	}
}
