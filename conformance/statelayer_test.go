package conformance

import "testing"

func TestCheckStateLayerOpacity_flagsAndPasses(t *testing.T) {
	t.Parallel()
	cfg := fixtureRoot(t, Framework, map[string]string{
		"bad.go": "package w\n" +
			"func paint(col any) { _ = inputs.WithOpacity(col, 0.08) }\n",
		"good.go": "package w\n" +
			"func paint(col any) { _ = inputs.WithOpacity(col, inputs.StateHoverOpacity) }\n",
	})

	got := CheckStateLayerOpacity(cfg)

	if n := len(findingsIn(got, "bad.go")); n != 1 {
		t.Errorf("bad.go: want 1 finding, got %d: %+v", n, findingsIn(got, "bad.go"))
	}
	if n := len(findingsIn(got, "good.go")); n != 0 {
		t.Errorf("good.go: want 0 findings, got %d: %+v", n, findingsIn(got, "good.go"))
	}
}
