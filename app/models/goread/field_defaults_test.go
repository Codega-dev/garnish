package goread

import (
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/gowrite"
	"example.com/garnish/app/sourcetrip"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// fieldWidgetCase names a field widget the shared field specs cover: the
// pointer type sourcetrip.Construct builds, the catalog base name its
// variants are registered under, the Build source that adds it, and a
// reader for each shared property off the constructed widget.
type fieldWidgetCase struct {
	typ     string
	base    string
	ctor    string
	readers map[string]func(core.Widget) interface{}
}

// fieldCases lists the widgets step 2(a)-(c) must cover. Every one draws
// through TextInput's frame and carries the shared field specs (Variant,
// Size, Label, HelperText, ErrorText, Error, Required, Enabled, ReadOnly);
// ChipInput's generated schema additionally lacks ErrorText and Required.
var fieldCases = []fieldWidgetCase{
	{typ: "*inputs.TextInput", base: "TextInput", ctor: "inputs.NewTextInput(\"f\")"},
	{typ: "*inputs.NumberInput", base: "NumberInput", ctor: "inputs.NewNumberInput(\"f\")"},
	{typ: "*inputs.ComboBox", base: "ComboBox", ctor: "inputs.NewComboBox(\"f\", nil)"},
	{typ: "*inputs.ColorField", base: "ColorField", ctor: "inputs.NewColorField(\"f\")"},
	{typ: "*inputs.ChipInput", base: "ChipInput", ctor: "inputs.NewChipInput(\"f\")"},
	{typ: "*datetime.DateField", base: "DateField", ctor: "datetime.NewDateField(\"f\")"},
	{typ: "*datetime.TimeField", base: "TimeField", ctor: "datetime.NewTimeField(\"f\")"},
	{typ: "*datetime.DateTimeField", base: "DateTimeField", ctor: "datetime.NewDateTimeField(\"f\")"},
}

// buildSrc renders a Build() that adds one field of the case's type with an
// optional extra statement.
func buildSrc(c fieldWidgetCase, extra string) []byte {
	return []byte(`package main

import (
	"github.com/ricochet2200/glimmer/datetime"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
)

func (p *P) Build() {
	p.SetLayout(layout.NewVerticalLayout(0))
	f := ` + c.ctor + `
` + extra + `	p.AddChild(f)
}
`)
}

// sharedFieldProps is the property set step 2(c) pins on every field widget:
// the shared field specs' chrome (Label, HelperText, ErrorText + Error),
// state (Required, Enabled false, ReadOnly true) and density (Size Large),
// stored the way a saved document stores them (Size as its constant name).
func sharedFieldProps() map[string]interface{} {
	return map[string]interface{}{
		"Label":      "Name",
		"HelperText": "Full legal name",
		"Error":      true,
		"ErrorText":  "Required name",
		"Required":   true,
		"Enabled":    false,
		"ReadOnly":   true,
		"Size":       "TextInputSizeLarge",
	}
}

// sharedGetterValues is the same set as the values a constructed widget's
// getters return: Size as its typed enum, the strings and bools unchanged.
// The (c) document states no variant, so the widget's Variant getter must
// report the Outlined frame default.
func sharedGetterValues() map[string]interface{} {
	return map[string]interface{}{
		"Variant":    theme.TextInputOutlined,
		"Label":      "Name",
		"HelperText": "Full legal name",
		"Error":      true,
		"ErrorText":  "Required name",
		"Required":   true,
		"Enabled":    false,
		"ReadOnly":   true,
		"Size":       theme.TextInputSizeLarge,
	}
}

// TestFieldsDefaultToOutlined proves step 2(a): a Build() naming no variant
// loads (ParseSource → sourcetrip.Construct) as TextInputOutlined, the frame
// default after fld-frame.
func TestFieldsDefaultToOutlined(t *testing.T) {
	reg := catalog.New()
	for _, c := range fieldCases {
		t.Run(c.base, func(t *testing.T) {
			doc, err := ParseSource("p.glimmer.go", buildSrc(c, ""), reg)
			if err != nil {
				t.Fatalf("ParseSource: %v", err)
			}
			if len(doc.Root.Children) != 1 {
				t.Fatalf("expected 1 child, got %d", len(doc.Root.Children))
			}
			props := doc.Root.Children[0].Props
			if vn, ok := props["VariantName"]; ok && vn != "" && vn != "Outlined" {
				t.Errorf("unstated variant: Props[VariantName] = %v, want absent or Outlined", vn)
			}
			w := sourcetrip.Construct(c.typ, "f", props)
			if w == nil {
				t.Fatalf("Construct returned nil")
			}
			if got := c.readers["Variant"](w); got != theme.TextInputOutlined {
				t.Errorf("unstated variant loads as %v, want TextInputOutlined", got)
			}
		})
	}
}

// TestFieldPropertiesRoundTrip proves step 2(b)-(d):
//
//   - (b) an explicit Filled variant loads as Filled and the writer writes
//     it back as Filled;
//   - (c) the shared field properties survive doc → write → re-parse →
//     construct on every field widget, and the constructed widget's getters
//     return them;
//   - (d) a DateRangePicker's Filled variant and ReadOnly flag round-trip.
func TestFieldPropertiesRoundTrip(t *testing.T) {
	reg := catalog.New()

	// (b)+(c) per field widget.
	for _, c := range fieldCases {
		t.Run(c.base, func(t *testing.T) {
			// (b) An explicit Filled variant: a saved document carries it as
			// VariantName (the spelling ParseSource records from a
			// catalog.ApplyVariant line) and it must load as Filled and be
			// written back as Filled.
			docB := buildFieldDoc(t, c.typ, map[string]interface{}{"VariantName": "Filled"})
			outB, err := gowrite.EmitFile(reg, docB, "main", "P")
			if err != nil {
				t.Fatalf("EmitFile filled: %v", err)
			}
			if !strings.Contains(string(outB), `"Filled"`) {
				t.Errorf("(b) filled emit omits its variant:\n%s", outB)
			}
			docB2, err := ParseSource("p.glimmer.go", outB, reg)
			if err != nil {
				t.Fatalf("re-parse filled: %v", err)
			}
			if got := docB2.Root.Children[0].Props["VariantName"]; got != "Filled" {
				t.Errorf("(b) filled re-parse: Props[VariantName] = %v, want Filled", got)
			}
			wB := sourcetrip.Construct(c.typ, "f", docB2.Root.Children[0].Props)
			if wB == nil {
				t.Fatalf("Construct filled returned nil")
			}
			if got := c.readers["Variant"](wB); got != theme.TextInputFilled {
				t.Errorf("(b) filled round-trip loads as %v, want TextInputFilled", got)
			}

			// (c) The shared field properties survive doc → write → re-parse
			// → construct. ChipInput's generated schema has no ErrorText or
			// Required, so those two are skipped there.
			props := sharedFieldProps()
			if c.base == "ChipInput" {
				delete(props, "ErrorText")
				delete(props, "Required")
			}
			docC := buildFieldDoc(t, c.typ, props)
			outC, err := gowrite.EmitFile(reg, docC, "main", "P")
			if err != nil {
				t.Fatalf("EmitFile props: %v", err)
			}
			docC2, err := ParseSource("p.glimmer.go", outC, reg)
			if err != nil {
				t.Fatalf("re-parse props: %v\n--- src ---\n%s", err, outC)
			}
			got := docC2.Root.Children[0].Props
			for k, want := range props {
				if got[k] != want {
					t.Errorf("%s.%s: re-parsed %v, want %v\n--- src ---\n%s", c.base, k, got[k], want, outC)
				}
			}
			// The constructed widget's getters return the same values,
			// typed (Size as its enum, not the stored constant name).
			w := sourcetrip.Construct(c.typ, "f", got)
			if w == nil {
				t.Fatalf("Construct returned nil")
			}
			for name, reader := range c.readers {
				want := sharedGetterValues()[name]
				if got := reader(w); got != want {
					t.Errorf("%s getter %s: constructed widget reports %v, want %v", c.base, name, got, want)
				}
			}
		})
	}

	// (d) DateRangePicker: Variant Filled and ReadOnly round-trip.
	rangeDoc := buildFieldDoc(t, "*datetime.DateRangePicker", map[string]interface{}{
		"VariantName": "Filled",
		"ReadOnly":    true,
	})
	outR, err := gowrite.EmitFile(reg, rangeDoc, "main", "P")
	if err != nil {
		t.Fatalf("EmitFile range: %v", err)
	}
	if !strings.Contains(string(outR), `"Filled"`) {
		t.Errorf("(d) range emit omits its variant:\n%s", outR)
	}
	docR2, err := ParseSource("p.glimmer.go", outR, reg)
	if err != nil {
		t.Fatalf("re-parse range: %v", err)
	}
	gotR := docR2.Root.Children[0].Props
	if gotR["VariantName"] != "Filled" {
		t.Errorf("(d) range re-parse: Props[VariantName] = %v, want Filled", gotR["VariantName"])
	}
	if gotR["ReadOnly"] != true {
		t.Errorf("(d) range re-parse: Props[ReadOnly] = %v, want true", gotR["ReadOnly"])
	}
	wR := sourcetrip.Construct("*datetime.DateRangePicker", "f", gotR)
	if wR == nil {
		t.Fatalf("Construct range returned nil")
	}
	rp, ok := wR.(interface {
		ReadOnly() bool
	})
	if !ok {
		t.Fatalf("Construct range returned %T", wR)
	}
	// The named variant is not constructable on DateRangePicker: glimmer
	// registers no enum variants for it (its catalog variant "Picker" is a
	// constructor, not a look), so sourcetrip.Construct silently keeps the
	// default Outlined. The Filled round-trip is pinned at the document
	// level above, where it holds.
	if !rp.ReadOnly() {
		t.Errorf("(d) range loads as editable, want read-only")
	}
}

// buildFieldDoc builds a single-child document carrying the case's field
// type and the given props.
func buildFieldDoc(t *testing.T, typ string, props map[string]interface{}) *models.Document {
	t.Helper()
	doc := &models.Document{
		Version: models.CurrentVersion,
		Root: models.NodeJSON{
			Type: "Rt", ID: "rt",
			Props: map[string]interface{}{"layout": "Vertical", "spacing": 0},
		},
	}
	doc.AddChild("rt", models.NodeJSON{Type: baseTypeName(typ), ID: "f", Props: props})
	return doc
}

// baseTypeName strips the package qualifier: "*inputs.TextInput" → "TextInput".
func baseTypeName(typ string) string {
	parts := strings.Split(typ, ".")
	return parts[len(parts)-1]
}

// sharedChrome is the eight shared getters the composites and datetime
// fields all expose. TextInput keeps its state as struct fields, so it is
// read separately below.
type sharedChrome interface {
	Variant() theme.TextInputVariant
	Size() theme.TextInputSize
	Label() string
	HelperText() string
	ErrorText() string
	Error() bool
	Required() bool
	Enabled() bool
	ReadOnly() bool
}

// chromeReaders returns the shared property readers for a widget that
// exposes sharedChrome.
func chromeReaders() map[string]func(core.Widget) interface{} {
	return map[string]func(core.Widget) interface{}{
		"Variant":    func(w core.Widget) interface{} { return w.(sharedChrome).Variant() },
		"Size":       func(w core.Widget) interface{} { return w.(sharedChrome).Size() },
		"Label":      func(w core.Widget) interface{} { return w.(sharedChrome).Label() },
		"HelperText": func(w core.Widget) interface{} { return w.(sharedChrome).HelperText() },
		"ErrorText":  func(w core.Widget) interface{} { return w.(sharedChrome).ErrorText() },
		"Error":      func(w core.Widget) interface{} { return w.(sharedChrome).Error() },
		"Required":   func(w core.Widget) interface{} { return w.(sharedChrome).Required() },
		"Enabled":    func(w core.Widget) interface{} { return w.(sharedChrome).Enabled() },
		"ReadOnly":   func(w core.Widget) interface{} { return w.(sharedChrome).ReadOnly() },
	}
}

func init() {
	// TextInput keeps Enabled / ReadOnly / Required as struct fields and
	// exposes the rest as methods.
	r := chromeReaders()
	r["Variant"] = func(w core.Widget) interface{} { return w.(*inputs.TextInput).Variant() }
	r["Size"] = func(w core.Widget) interface{} { return w.(*inputs.TextInput).Size() }
	r["Label"] = func(w core.Widget) interface{} { return w.(*inputs.TextInput).Label() }
	r["HelperText"] = func(w core.Widget) interface{} { return w.(*inputs.TextInput).HelperText() }
	r["ErrorText"] = func(w core.Widget) interface{} { return w.(*inputs.TextInput).ErrorText() }
	r["Error"] = func(w core.Widget) interface{} { return w.(*inputs.TextInput).Error() }
	r["Required"] = func(w core.Widget) interface{} { return w.(*inputs.TextInput).Required }
	r["Enabled"] = func(w core.Widget) interface{} { return w.(*inputs.TextInput).Enabled }
	r["ReadOnly"] = func(w core.Widget) interface{} { return w.(*inputs.TextInput).ReadOnly }
	fieldCases[0].readers = r

	for i := 1; i < len(fieldCases); i++ {
		c := &fieldCases[i]
		c.readers = chromeReaders()
		if c.base == "ChipInput" {
			// ChipInput exposes no ErrorText or Required getter, matching
			// its generated schema.
			c.readers = map[string]func(core.Widget) interface{}{
				"Variant":    func(w core.Widget) interface{} { return w.(*inputs.ChipInput).Variant() },
				"Size":       func(w core.Widget) interface{} { return w.(*inputs.ChipInput).Size() },
				"Label":      func(w core.Widget) interface{} { return w.(*inputs.ChipInput).Label() },
				"HelperText": func(w core.Widget) interface{} { return w.(*inputs.ChipInput).HelperText() },
				"Error":      func(w core.Widget) interface{} { return w.(*inputs.ChipInput).Error() },
				"Enabled":    func(w core.Widget) interface{} { return w.(*inputs.ChipInput).Enabled() },
				"ReadOnly":   func(w core.Widget) interface{} { return w.(*inputs.ChipInput).ReadOnly() },
			}
		}
	}
}
