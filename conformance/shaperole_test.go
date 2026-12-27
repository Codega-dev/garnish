package conformance

import "testing"

func TestCheckLiteralShapeRole_flagsLiteralNotShape(t *testing.T) {
	t.Parallel()
	cfg := fixtureRoot(t, Framework, map[string]string{
		// A hardcoded role literal for each of the four roles → four findings.
		"bad.go": "package w\n" +
			"import (\n" +
			"\t\"github.com/ricochet2200/glimmer/render\"\n" +
			"\t\"github.com/ricochet2200/glimmer/theme\"\n" +
			")\n" +
			"func f(r render.Rect) {\n" +
			"\t_ = theme.ShapeRadius(render.Soft, r.W, r.H)\n" +
			"\t_ = theme.ShapeRadius(render.Sharp, r.W, r.H)\n" +
			"\t_ = theme.ShapeRadius(render.Pill, r.W, r.H)\n" +
			"\t_ = theme.ShapeRadius(render.ShapeInherit, r.W, r.H)\n" +
			"}\n",
		// The role comes from the widget's Shape() → the sanctioned form, no findings.
		"good.go": "package w\n" +
			"import (\n" +
			"\t\"github.com/ricochet2200/glimmer/render\"\n" +
			"\t\"github.com/ricochet2200/glimmer/theme\"\n" +
			")\n" +
			"type W struct{}\n" +
			"func (W) Shape() render.ShapeRole { return render.Soft }\n" +
			"func g(w W, r render.Rect) {\n" +
			"\t_ = theme.ShapeRadius(w.Shape(), r.W, r.H)\n" +
			"}\n",
		// No theme import → can't call ShapeRadius → skipped entirely.
		"unrelated.go": "package w\nvar n = 8\n",
	})

	got := CheckLiteralShapeRole(cfg)

	if n := len(findingsIn(got, "bad.go")); n != 4 {
		t.Errorf("bad.go: want 4 findings (one per hardcoded role), got %d: %+v", n, findingsIn(got, "bad.go"))
	}
	if n := len(findingsIn(got, "good.go")); n != 0 {
		t.Errorf("good.go: role from w.Shape() must not flag, got %d: %+v", n, findingsIn(got, "good.go"))
	}
	if n := len(findingsIn(got, "unrelated.go")); n != 0 {
		t.Errorf("unrelated.go: want 0 findings, got %d: %+v", n, findingsIn(got, "unrelated.go"))
	}
}

func TestCheckLiteralShapeRole_exemptionSuppresses(t *testing.T) {
	t.Parallel()
	cfg := fixtureRoot(t, Framework, map[string]string{
		"decoration.go": "package w\n" +
			"import (\n" +
			"\t\"github.com/ricochet2200/glimmer/render\"\n" +
			"\t\"github.com/ricochet2200/glimmer/theme\"\n" +
			")\n" +
			"func f(r render.Rect) { _ = theme.ShapeRadius(render.Soft, r.W, r.H) }\n",
	})
	cfg.Exemptions = map[string][]string{ruleLiteralShapeRole: {"decoration.go"}}

	if got := CheckLiteralShapeRole(cfg); len(got) != 0 {
		t.Errorf("exempted file should produce no findings, got %+v", got)
	}
}
