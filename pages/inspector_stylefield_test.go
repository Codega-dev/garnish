package pages

import (
	"testing"

	"example.com/garnish/app/widgetschema"
)

// Style fields (theme.ColorValue/DimValue) are opt-in to the inspector: shown
// only when the node's variant lists them, and their presence must not hide
// content fields. Content fields keep the "empty = show all, non-empty =
// allow-list" behaviour.
func TestFieldVisibility_StyleOptInContentDefaultShown(t *testing.T) {
	fill := widgetschema.Field{Name: "Fill", GoType: "theme.ColorValue"}
	accent := widgetschema.Field{Name: "Accent", GoType: "theme.ColorValue"}
	rowH := widgetschema.Field{Name: "RowH", GoType: "theme.SpaceValue"} // space-multiple style slot
	title := widgetschema.Field{Name: "Title", GoType: "string"}
	body := widgetschema.Field{Name: "Body", GoType: "string"}
	schema := []widgetschema.Field{fill, accent, rowH, title, body}

	cases := []struct {
		name        string
		allow       map[string]bool
		wantVisible map[string]bool // field name → expected visibility
	}{
		{
			name:  "no allow-list: content shown, style (colour + space) hidden",
			allow: nil,
			wantVisible: map[string]bool{
				"Fill": false, "Accent": false, "RowH": false, "Title": true, "Body": true,
			},
		},
		{
			name:  "opt in colour + space style: they show, content still all shown",
			allow: map[string]bool{"Fill": true, "RowH": true},
			wantVisible: map[string]bool{
				"Fill": true, "Accent": false, "RowH": true, "Title": true, "Body": true,
			},
		},
		{
			name:  "content allow-list: restricts content, style still opt-in",
			allow: map[string]bool{"Title": true, "Fill": true},
			wantVisible: map[string]bool{
				"Fill": true, "Accent": false, "RowH": false, "Title": true, "Body": false,
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cf := contentFilterActive(schema, tc.allow)
			for _, f := range schema {
				got := fieldVisibleInInspector(f, tc.allow, cf)
				if got != tc.wantVisible[f.Name] {
					t.Errorf("field %q: visible=%v, want %v (contentFiltered=%v)", f.Name, got, tc.wantVisible[f.Name], cf)
				}
			}
		})
	}
}
