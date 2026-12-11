package sourcetrip

import "testing"

// A const name glimmer has since prefixed with its type converges on the
// current spelling, so an older .glimmer.go keeps loading; current names
// and unrelated names pass through.
func TestCurrentEnumConstConvergesRenamedNames(t *testing.T) {
	for old, cur := range map[string]string{
		"NoticeStack":          "NotificationListLayoutStack",
		"CollapseSpill":        "ToolbarCollapseSpill",
		"IndicatorRing":        "SelectableIndicatorRing",
		"OverflowNarrow":       "ActionsOverflowNarrow",
		"ActionsOverflowNever": "ActionsOverflowNever",
		"ButtonFilled":         "ButtonFilled",
	} {
		if got := currentEnumConst(old); got != cur {
			t.Errorf("currentEnumConst(%q) = %q, want %q", old, got, cur)
		}
	}
}
