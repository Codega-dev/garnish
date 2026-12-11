package conformance

import (
	"strings"
	"testing"
)

// TestUnknownVariantSkipsRefscreens pins the refscreens skip: cards/refscreens/
// is untracked owner scratch that no rule reads, so the variant rule never
// reads it — the same skip CheckSpacing and CheckNamedSpacing apply — while a
// same-named file outside the scratch tree still flags exactly once.
func TestUnknownVariantSkipsRefscreens(t *testing.T) {
	body := "func f(w any) { catalog.ApplyVariant(w, \"RadioButton\", \"Segmented\") }\n"
	cfg := fixtureRoot(t, Framework, map[string]string{
		"cards/refscreens/adminsettings/org_settings.glimmer.go": vocabPreamble + body,
		"cards/org_settings.glimmer.go":                          vocabPreamble + body,
	})
	got := CheckUnknownVariant(cfg)
	for _, f := range got {
		if strings.Contains(f.File, "refscreens") {
			t.Errorf("cards/refscreens/ is out of scope and must not flag, got %+v", f)
		}
	}
	in := findingsIn(got, "org_settings.glimmer.go")
	if len(in) != 1 {
		t.Fatalf("want exactly one finding on cards/org_settings.glimmer.go, got %d: %+v", len(in), got)
	}
	if in[0].Severity != Blocking {
		t.Errorf("unknown-variant must be Blocking, got %v", in[0].Severity)
	}
	if !strings.HasSuffix(in[0].File, "cards/org_settings.glimmer.go") {
		t.Errorf("the finding must be on cards/org_settings.glimmer.go, got %s", in[0].File)
	}
}