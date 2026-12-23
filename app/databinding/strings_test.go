package databinding

import (
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/inputs"
)

func TestAsStrings(t *testing.T) {
	cases := []struct {
		in   any
		want string
	}{
		{[]any{"from", 2.0, true}, "from|2|true"},
		{[]string{"a", "b"}, "a|b"},
		{"solo", "solo"},
		{nil, ""},
	}
	for _, tc := range cases {
		got := strings.Join(AsStrings(tc.in), "|")
		if got != tc.want {
			t.Errorf("AsStrings(%v) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestSetWidgetField_StringList(t *testing.T) {
	cb := inputs.NewComboBox("cb", nil)
	if err := SetWidgetField(cb, "ComboBox", "Options", AsStrings([]any{"from", "to"})); err != nil {
		t.Fatalf("SetWidgetField: %v", err)
	}
	if got := strings.Join(cb.Options(), "|"); got != "from|to" {
		t.Errorf("Options = %q, want %q", got, "from|to")
	}
}
