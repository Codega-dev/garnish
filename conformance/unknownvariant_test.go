package conformance

import (
	"strings"
	"testing"
)

// TestUnknownVariant_scansRefscreens pins that cards/refscreens/ reference
// screens are scanned like any other tracked tree: the same invalid variant
// under cards/refscreens/ and under cards/ both flag Blocking, one each.
func TestUnknownVariant_scansRefscreens(t *testing.T) {
	t.Parallel()
	body := "func f(w any) { catalog.ApplyVariant(w, \"RadioButton\", \"Segmented\") }\n"
	cfg := fixtureRoot(t, Framework, map[string]string{
		"cards/refscreens/adminsettings/org_settings.glimmer.go": vocabPreamble + body,
		"cards/org_settings.glimmer.go":                          vocabPreamble + body,
	})
	got := CheckUnknownVariant(cfg)
	refscreen := 0
	card := 0
	for _, f := range got {
		if f.Severity != Blocking {
			t.Errorf("unknown-variant must be Blocking, got %v", f.Severity)
		}
		if strings.Contains(f.File, "cards/refscreens/") {
			refscreen++
		}
		if strings.HasSuffix(f.File, "cards/org_settings.glimmer.go") {
			card++
		}
	}
	if refscreen != 1 {
		t.Errorf("want 1 finding under cards/refscreens/, got %d: %+v", refscreen, got)
	}
	if card != 1 {
		t.Errorf("want 1 finding on cards/org_settings.glimmer.go, got %d: %+v", card, got)
	}
}
