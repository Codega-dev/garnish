package goread

import (
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
)

// TestParseSource_FieldChromeRoundTrips guards Bucket A: the MUI TextField
// chrome (Label / Placeholder / Helper text / Required) is now inspector-
// editable on the composite field widgets (ComboBox / Autocomplete /
// NumberInput) via direct delegating methods, so the props must survive
// doc → emit → parse. Before the delegators existed these were silently
// dropped because the schema generator couldn't see Trigger()/Input().
func TestParseSource_FieldChromeRoundTrips(t *testing.T) {
	cases := []struct {
		typ   string
		props map[string]interface{}
	}{
		{"ComboBox", map[string]interface{}{
			"Label": "Country", "Placeholder": "Pick one",
			"HelperText": "Billing country", "Required": true,
		}},
		{"NumberInput", map[string]interface{}{
			"Placeholder": "0", "Required": true,
		}},
	}
	for _, tc := range cases {
		t.Run(tc.typ, func(t *testing.T) {
			doc := &models.Document{
				Version: models.CurrentVersion,
				Root: models.NodeJSON{
					Type: "Rt", ID: "rt",
					Props: map[string]interface{}{"layout": "Vertical", "spacing": 0},
				},
			}
			doc.AddChild("rt", models.NodeJSON{Type: tc.typ, ID: "f", Props: tc.props})

			src := writeViaCatalog(t, doc)
			got, err := ParseSource("rt.glimmer.go", src, catalog.New())
			if err != nil {
				t.Fatalf("ParseSource: %v\n--- src ---\n%s", err, src)
			}
			if len(got.Root.Children) != 1 {
				t.Fatalf("expected 1 child, got %d\n--- src ---\n%s", len(got.Root.Children), src)
			}
			node := got.Root.Children[0]
			for k, want := range tc.props {
				if node.Props[k] != want {
					t.Errorf("%s.%s: got %v want %v\n--- src ---\n%s", tc.typ, k, node.Props[k], want, src)
				}
			}
		})
	}
}
