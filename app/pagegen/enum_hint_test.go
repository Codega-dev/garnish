package pagegen

import "testing"

// TestEnumOptionForHint pins how a spec's enum spelling reaches a constant: a
// catalog label resolves against the options less their shared prefix, so
// "Large" is ButtonSizeLarge and not ButtonSizeExtraLarge, and a label naming
// no option resolves to nothing (applyProps then reports a gap instead of
// handing the writer a value a save refuses).
func TestEnumOptionForHint(t *testing.T) {
	size := []string{"ButtonSizeSmall", "ButtonSizeMedium", "ButtonSizeLarge", "ButtonSizeExtraLarge"}
	over := []string{"OverflowVisible", "OverflowHidden", "OverflowAuto", "OverflowScroll"}
	draw := []string{"DrawOverlayOverlay", "DrawOverlayReadOnly"}
	col := []string{"ColumnFixed", "ColumnFlex"}
	for _, c := range []struct {
		hint string
		opts []string
		want string
	}{
		{"Large", size, "ButtonSizeLarge"},
		{"Extra large", size, "ButtonSizeExtraLarge"},
		{"buttonsizesmall", size, "ButtonSizeSmall"},
		{"Scroll", over, "OverflowScroll"},
		{"Read only", draw, "DrawOverlayReadOnly"},
		{"Overlay", draw, "DrawOverlayOverlay"},
		{"Flex", col, "ColumnFlex"},
		{"Nope", over, ""},
		{"", over, ""},
	} {
		got, ok := enumOptionForHint(c.hint, c.opts)
		if got != c.want || ok != (c.want != "") {
			t.Errorf("enumOptionForHint(%q) = %q, %v; want %q", c.hint, got, ok, c.want)
		}
	}
}
