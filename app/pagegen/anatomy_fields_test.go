package pagegen

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// Every row of this table is a fields string a design round really emitted
// (design-rounds/*/anatomy.json), chosen so each token of the vocabulary
// appears at least once with the prose it travels with.
func TestParseFieldsVocabulary(t *testing.T) {
	cases := []struct {
		name, widget, fields string
		want                 map[string]any
		unknown              []string
	}{
		{"height", "inputs.Container", "height 56",
			map[string]any{FieldFixedH: 56}, nil},
		{"width", "inputs.Container", "width 400",
			map[string]any{FieldFixedW: 400}, nil},
		{"toolbar row", "inputs.ButtonGroup",
			"elevated, Soft, 48px, full width; single row, CollapseToMenu: tools collapse right-to-left into overflow-menu, never wraps",
			map[string]any{"Elevation": 1, "Shape": "Soft", FieldFixedH: 48, FieldStretch: "horizontal", "Vertical": false, "CollapseToMenu": true},
			[]string{"tools collapse right-to-left into overflow-menu", "never wraps"}},
		{"icon tooltip shape", "inputs.Button", "icon arrow-left, tooltip Back, Soft",
			map[string]any{"IconName": "arrow-left", "Tooltip": "Back", "Shape": "Soft"}, nil},
		{"icon only", "inputs.Button", "icon format-clear",
			map[string]any{"IconName": "format-clear"}, nil},
		{"icon buttons are prose", "inputs.ButtonGroup", "icon buttons Undo, Redo",
			nil, []string{"icon buttons Undo", "Redo"}},
		{"title style", "inputs.Label", "Title style",
			map[string]any{"Typography": "UITextStyleTitle"}, nil},
		{"caption style", "inputs.Label", "Caption style",
			map[string]any{"Typography": "UITextStyleCaption"}, nil},
		{"bare caption on a label", "inputs.Label", "Caption; field of thread-card",
			map[string]any{"Typography": "UITextStyleCaption"}, []string{"field of thread-card"}},
		{"bare style word off a typography widget", "inputs.Card", "Body",
			nil, []string{"Body"}},
		{"button weight", "inputs.Label", "Button weight",
			map[string]any{"Typography": "UITextStyleButton"}, nil},
		{"measure", "inputs.Label", "Body style, 720px measure",
			map[string]any{"Typography": "UITextStyleBody", FieldMaxW: 720}, nil},
		{"spaced measure", "inputs.Label", "Subtitle · 900 px measure",
			map[string]any{"Typography": "UITextStyleSubtitle", FieldMaxW: 900}, nil},
		{"max px", "inputs.Card", "max 816px, Soft",
			map[string]any{FieldMaxW: 816, "Shape": "Soft"}, nil},
		{"string value", "inputs.ComboBox", "value 100%; GAP: no zoom widget, ComboBox stands in",
			map[string]any{"Value": "100%"}, []string{"GAP: no zoom widget", "ComboBox stands in"}},
		{"numeric value and bounds", "inputs.NumberInput", "min 6, max 400, value 11",
			map[string]any{"Min": 6, "Max": 400, "Value": 11}, nil},
		{"font value", "inputs.FontPicker", "value Arial",
			map[string]any{"Value": "Arial"}, nil},
		{"dense", "inputs.ButtonGroup", "dense",
			map[string]any{"Size": "ButtonSizeSmall"}, nil},
		{"small", "inputs.Button", "Small · Shape Pill",
			map[string]any{"Size": "ButtonSizeSmall", "Shape": "Pill"}, nil},
		{"shape sharp", "inputs.Card", "Sharp",
			map[string]any{"Shape": "Sharp"}, nil},
		{"elevation n", "inputs.Card", "Shape Soft · Elevation 0 · SurfaceHigh",
			map[string]any{"Shape": "Soft", "Elevation": 0}, []string{"SurfaceHigh"}},
		{"stretch both", "inputs.Image", "Shape Soft · Fit contain · StretchV 1 · StretchH 1",
			map[string]any{"Shape": "Soft", "Fit": "FitContain", FieldStretch: "both"}, nil},
		{"generic fields", "inputs.Tree", "full width · StickyHeader true · ShowFilter false — four rows is not a list anybody filters",
			map[string]any{FieldStretch: "horizontal", "StickyHeader": true, "ShowFilter": false},
			[]string{"four rows is not a list anybody filters"}},
		{"generic numbers", "inputs.Dialog", "Modal true · Elevation 3 · Shape Soft · RailWidthMult 60",
			map[string]any{"Modal": true, "Elevation": 3, "Shape": "Soft", "RailWidthMult": 60}, nil},
		{"multiline rows", "inputs.TextInput", "multiline 4–10 lines · focused on open",
			map[string]any{"Multiline": true, "MinRows": 4, "MaxRows": 10}, []string{"focused on open"}},
		{"multiline", "inputs.TextInput", "multiline, focused on open",
			map[string]any{"Multiline": true}, []string{"focused on open"}},
		{"read-only", "inputs.Label", "read-only",
			map[string]any{"ReadOnly": true}, nil},
		{"single row off a rail", "inputs.Container", "single row",
			nil, []string{"single row"}},
		{"mojibake middot", "inputs.Alert", "Warning Outlined Â· absent when nothing dominates",
			nil, []string{"Warning Outlined", "absent when nothing dominates"}},
		{"pure prose", "inputs.Menu", "kebab trigger, last in the row, opens below; also receives collapsed tools",
			nil, []string{"kebab trigger", "last in the row", "opens below", "also receives collapsed tools"}},
		{"empty", "inputs.Label", "", nil, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, unknown := ParseFields(tc.widget, tc.fields)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("props = %#v, want %#v", got, tc.want)
			}
			if !reflect.DeepEqual(unknown, tc.unknown) {
				t.Errorf("unknown = %#v, want %#v", unknown, tc.unknown)
			}
		})
	}
}

// Every segment of every real fields string is accounted for exactly once:
// it yields a prop or comes back unknown. Runs against the design rounds on
// disk when the sibling checkout has them; the table above pins the meaning.
func TestParseFieldsPartitionsTheDesignRounds(t *testing.T) {
	paths, _ := filepath.Glob(filepath.Join("..", "..", "..", "design-rounds", "*", "anatomy.json"))
	if len(paths) == 0 {
		t.Skip("no design-rounds checkout beside garnish")
	}
	rows := 0
	for _, p := range paths {
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		doc, err := ParseAnatomyDoc(raw)
		if err != nil {
			continue // an older envelope version is not this parser's input
		}
		for _, r := range doc.Rows {
			if r.Fields == "" {
				continue
			}
			rows++
			_, unknown := ParseFields(r.Widget, r.Fields)
			unk := map[string]int{}
			for _, u := range unknown {
				unk[u]++
			}
			for _, seg := range splitFieldSegments(r.Fields) {
				base := baseWidgetName(r.Widget)
				understood := parseFieldSegment(base, seg, map[string]any{})
				if head, _, ok := strings.Cut(seg, ":"); ok && !understood {
					understood = parseFieldSegment(base, strings.TrimSpace(head), map[string]any{})
				}
				switch {
				case understood && unk[seg] > 0:
					t.Errorf("%s/%s: segment %q both parsed and reported unknown", filepath.Base(filepath.Dir(p)), r.ID, seg)
				case !understood && unk[seg] == 0:
					t.Errorf("%s/%s: segment %q silently dropped", filepath.Base(filepath.Dir(p)), r.ID, seg)
				}
			}
		}
	}
	if rows == 0 {
		t.Skip("design rounds carry no fields")
	}
}

func TestFieldSettersMapLayoutHints(t *testing.T) {
	if got := FieldSetters(FieldFixedH); got[0] != "SetFixedSize" {
		t.Errorf("fixedH setters = %v", got)
	}
	if got := FieldSetters("CollapseToMenu"); !reflect.DeepEqual(got, []string{"SetCollapseToMenu", "CollapseToMenu"}) {
		t.Errorf("CollapseToMenu setters = %v", got)
	}
}

// A Splitter row's ratio and axis read as props, and the axis is a constant's
// NAME: the writer builds the constructor argument from it and writes a bare 0
// without it. "horizontal" is where the design puts the panes (side by side),
// which glimmer calls a vertical handle.
func TestParseFieldsSplitter(t *testing.T) {
	cases := []struct {
		name, fields string
		want         map[string]any
		unknown      []string
	}{
		{"ratio and axis", "70/30 horizontal",
			map[string]any{"Ratio": 0.7, "Orientation": "SplitterVertical"}, nil},
		{"ratio only", "70/30",
			map[string]any{"Ratio": 0.7}, nil},
		{"stacked", "30/70 vertical",
			map[string]any{"Ratio": 0.3, "Orientation": "SplitterHorizontal"}, nil},
		{"uneven shares", "3/1",
			map[string]any{"Ratio": 0.75}, nil},
		{"even split", "1/1",
			map[string]any{"Ratio": 0.5}, nil},
		{"named ratio", "ratio 0.7",
			map[string]any{"Ratio": 0.7}, nil},
		{"bare axis", "horizontal",
			map[string]any{"Orientation": "SplitterVertical"}, nil},
		{"with prose", "70/30 horizontal, handle at the divider",
			map[string]any{"Ratio": 0.7, "Orientation": "SplitterVertical"}, []string{"handle at the divider"}},
		{"a zero share is not a split", "100/0", nil, []string{"100/0"}},
		{"a ratio of one is not a split", "ratio 1", nil, []string{"ratio 1"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, unknown := ParseFields("inputs.Splitter", tc.fields)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("props = %#v, want %#v", got, tc.want)
			}
			if !reflect.DeepEqual(unknown, tc.unknown) {
				t.Errorf("unknown = %#v, want %#v", unknown, tc.unknown)
			}
		})
	}

	// The vocabulary is the Splitter's: the same words on another widget are
	// prose, reported rather than guessed at.
	if props, unknown := ParseFields("inputs.Container", "70/30 horizontal"); props != nil || len(unknown) != 1 {
		t.Errorf("a non-splitter read the split: props=%v unknown=%v", props, unknown)
	}
}
