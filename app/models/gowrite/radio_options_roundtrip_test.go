package gowrite

import (
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models/goread"
)

// TestRoundTrip_RadioRingOptions is the real designer open→save→open cycle
// for a ring radio whose options were edited through the header-gear editor:
// the label list (constructor arg), the Ring variant (catalog.ApplyVariant),
// and the parallel Descriptions / Trailing arrays must all survive.
// (The Segmented case moved to goread's legacy-segmented test: a Segmented
// radio now reads as a ButtonGroup.)
func TestRoundTrip_RadioRingOptions(t *testing.T) {
	src := `package pages

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
)

func (rt *Rt) Build() {
	rt.SetLayout(layout.NewVerticalLayout(0))
	r := inputs.NewRadioButton("r", []string{"Left", "Center", "Right"})
	catalog.ApplyVariant(r, "RadioButton", "Ring")
	r.Descriptions = []string{"", "the middle", ""}
	r.Trailing = []string{"a", "b", "c"}
	rt.AddChild(r)
}
`
	reg := catalog.New()
	doc, err := goread.ParseSource("rt.glimmer.go", []byte(src), reg)
	if err != nil {
		t.Fatalf("ParseSource: %v", err)
	}
	out, err := EmitFile(reg, doc, "pages", "Rt")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	s := string(out)
	t.Logf("EMITTED:\n%s", s)

	for _, want := range []string{
		`inputs.NewRadioButton("r", []string{"Left", "Center", "Right"})`,
		`catalog.ApplyVariant(r, "RadioButton", "Ring")`,
		`r.Descriptions = []string{"", "the middle", ""}`,
		`r.Trailing = []string{"a", "b", "c"}`,
	} {
		if !strings.Contains(s, want) {
			t.Errorf("emitted source dropped: %s", want)
		}
	}

	doc2, err := goread.ParseSource("rt.glimmer.go", out, reg)
	if err != nil {
		t.Fatalf("re-ParseSource: %v\n--- emitted ---\n%s", err, s)
	}
	r := findChild(&doc2.Root, "r")
	if r == nil {
		t.Fatalf("radio node missing after round-trip")
	}
	if got, _ := r.Props["VariantName"].(string); got != "Ring" {
		t.Errorf("VariantName = %q after round-trip, want Ring", got)
	}
	assertStrProp(t, r.Props, "Options", []string{"Left", "Center", "Right"})
	assertStrProp(t, r.Props, "Descriptions", []string{"", "the middle", ""})
	assertStrProp(t, r.Props, "Trailing", []string{"a", "b", "c"})
}

func assertStrProp(t *testing.T, props map[string]interface{}, key string, want []string) {
	t.Helper()
	raw, ok := props[key].([]interface{})
	if !ok {
		t.Errorf("%s: not present as a slice after round-trip (%#v)", key, props[key])
		return
	}
	if len(raw) != len(want) {
		t.Errorf("%s = %#v after round-trip, want %v", key, raw, want)
		return
	}
	for i := range want {
		if got, _ := raw[i].(string); got != want[i] {
			t.Errorf("%s[%d] = %q after round-trip, want %q", key, i, got, want[i])
		}
	}
}
