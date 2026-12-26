package conformance

import (
	"strings"
	"testing"
)

func TestCheckLeakyImports(t *testing.T) {
	t.Parallel()
	cfg := fixtureRoot(t, Framework, map[string]string{
		"bad.go":  "package w\nimport _ \"example.com/garnish/app/models\"\n",
		"good.go": "package w\nimport _ \"github.com/ricochet2200/glimmer/core\"\n",
	})
	got := CheckLeakyImports(cfg)
	if n := len(findingsIn(got, "bad.go")); n != 1 {
		t.Errorf("bad.go: want 1 leaky-import finding, got %d: %+v", n, got)
	}
	if n := len(findingsIn(got, "good.go")); n != 0 {
		t.Errorf("good.go: want 0, got %d", n)
	}

	// Consumer tier importing garnish is fine — not checked.
	cfg2 := fixtureRoot(t, Consumer, map[string]string{
		"c.go": "package w\nimport _ \"example.com/garnish/app/models\"\n",
	})
	if n := len(CheckLeakyImports(cfg2)); n != 0 {
		t.Errorf("consumer tier importing garnish must not flag, got %d", n)
	}
}

func TestCheckHandDrawing_framework(t *testing.T) {
	t.Parallel()
	cfg := fixtureRoot(t, Framework, map[string]string{
		// Per-pixel Set(x,y,c) is banned in glimmer too.
		"bad.go": "package w\nfunc paint(img interface{ Set(a, b, c any) }) { img.Set(1, 2, nil) }\n",
		// Calling the render AA primitives is allowed in the framework tier.
		"good.go": "package w\nimport \"github.com/ricochet2200/glimmer/render\"\nfunc paint(s any) { render.DrawArc(s, 1, 2, 3, 0, 1, 2, true, nil) }\n",
	})
	got := CheckHandDrawing(cfg)
	if n := len(findingsIn(got, "bad.go")); n != 1 {
		t.Errorf("bad.go: want 1 per-pixel finding, got %d: %+v", n, got)
	}
	if n := len(findingsIn(got, "good.go")); n != 0 {
		t.Errorf("good.go: render AA primitive is allowed in framework, got %d: %+v", n, findingsIn(got, "good.go"))
	}
}

func TestCheckHandDrawing_consumer(t *testing.T) {
	t.Parallel()
	cfg := fixtureRoot(t, Consumer, map[string]string{
		"draw.go":    "package w\nimport \"github.com/ricochet2200/glimmer/render\"\nfunc d(s any) { render.DrawRoundedFilled(s, render.Rect{}, 8, nil) }\n",
		"fill.go":    "package w\nfunc d(img interface{ Fill(c any) }) { img.Fill(nil) }\n",
		"compose.go": "package w\nimport \"github.com/ricochet2200/glimmer/inputs\"\nvar _ = inputs.NewButton(\"b\")\n",
	})
	got := CheckHandDrawing(cfg)
	if n := len(findingsIn(got, "draw.go")); n != 1 {
		t.Errorf("draw.go: garnish render.Draw* must flag, got %d: %+v", n, findingsIn(got, "draw.go"))
	}
	if n := len(findingsIn(got, "fill.go")); n != 1 {
		t.Errorf("fill.go: garnish ebiten paint must flag, got %d: %+v", n, findingsIn(got, "fill.go"))
	}
	if n := len(findingsIn(got, "compose.go")); n != 0 {
		t.Errorf("compose.go: composing a glimmer widget must not flag, got %d: %+v", n, findingsIn(got, "compose.go"))
	}
}

func TestCheckChildrenDrawPairing(t *testing.T) {
	t.Parallel()
	cfg := fixtureRoot(t, Framework, map[string]string{
		"bad.go":     "package w\ntype Box struct{}\nfunc (b *Box) Children() []int { return nil }\n",
		"good.go":    "package w\ntype Panel struct{}\nfunc (p *Panel) Children() []int { return nil }\nfunc (p *Panel) Draw(s any) {}\n",
		"split_a.go": "package w\ntype Split struct{}\nfunc (s *Split) Children() []int { return nil }\n",
		"split_b.go": "package w\nfunc (s *Split) Draw(x any) {}\n",
	})
	got := CheckChildrenDrawPairing(cfg)
	if n := len(got); n != 1 {
		t.Fatalf("want exactly 1 finding (Box), got %d: %+v", n, got)
	}
	if !strings.Contains(got[0].Message, "Box") {
		t.Errorf("finding should name Box, got %q", got[0].Message)
	}
}

func TestCheckNoRuntimeReflect(t *testing.T) {
	t.Parallel()
	cfg := fixtureRoot(t, Framework, map[string]string{
		"bad.go":     "package w\nimport \"reflect\"\nvar _ = reflect.TypeOf(0)\n",
		"good.go":    "package w\nfunc eq(a, b []int) bool { return len(a) == len(b) }\n",
		"comment.go": "package w\n// gridEqual avoids reflect.DeepEqual on purpose.\nvar x = 1\n",
	})
	got := CheckNoRuntimeReflect(cfg)
	if n := len(findingsIn(got, "bad.go")); n != 1 {
		t.Errorf("bad.go: want 1 reflect finding, got %d", n)
	}
	if n := len(findingsIn(got, "good.go")); n != 0 {
		t.Errorf("good.go: want 0, got %d", n)
	}
	if n := len(findingsIn(got, "comment.go")); n != 0 {
		t.Errorf("comment.go: comment mention must not flag (AST/import-based), got %d", n)
	}

	// The Consumer tier is not exempt: no-runtime-reflect covers all of
	// garnish, so the same import flags there with the garnish message.
	cfg2 := fixtureRoot(t, Consumer, map[string]string{
		"c.go": "package w\nimport \"reflect\"\nvar _ = reflect.TypeOf(0)\n",
	})
	got2 := CheckNoRuntimeReflect(cfg2)
	if n := len(findingsIn(got2, "c.go")); n != 1 {
		t.Errorf("consumer tier reflect must flag too, got %d", n)
	}
	if msg := findingsIn(got2, "c.go")[0].Message; !strings.Contains(msg, "do not import reflect") {
		t.Errorf("consumer finding must carry the garnish message, got %q", msg)
	}
}

func TestCheckMagicGeometry(t *testing.T) {
	t.Parallel()
	cfg := fixtureRoot(t, Framework, map[string]string{
		"bad.go":      "package w\nimport \"github.com/ricochet2200/glimmer/render\"\nfunc d(s any) { render.DrawRoundedFilled(s, render.Rect{}, 8, nil) }\n",
		"good.go":     "package w\nimport (\n\t\"github.com/ricochet2200/glimmer/render\"\n\t\"github.com/ricochet2200/glimmer/theme\"\n)\nfunc d(s any, w, h int) { render.DrawRoundedFilled(s, render.Rect{}, theme.ShapeRadius(render.Soft, w, h), nil) }\n",
		"zero.go":     "package w\nimport \"github.com/ricochet2200/glimmer/render\"\nfunc d(s any) { render.DrawRoundedFilled(s, render.Rect{}, 0, nil) }\n",
		"hairline.go": "package w\nimport \"github.com/ricochet2200/glimmer/render\"\nfunc d(s any) { render.DrawRoundedOutline(s, render.Rect{}, 0, 1, nil) }\n",
	})
	got := CheckMagicGeometry(cfg)
	if n := len(findingsIn(got, "bad.go")); n != 1 {
		t.Errorf("bad.go: literal radius must flag, got %d: %+v", n, got)
	}
	if n := len(findingsIn(got, "good.go")); n != 0 {
		t.Errorf("good.go: token radius must not flag, got %d", n)
	}
	if n := len(findingsIn(got, "zero.go")); n != 0 {
		t.Errorf("zero.go: literal 0 (square) is allowed, got %d", n)
	}
	if n := len(findingsIn(got, "hairline.go")); n != 0 {
		t.Errorf("hairline.go: literal 1 (1px hairline stroke) is allowed, got %d", n)
	}
}

func TestCheckComposeDontRepaint(t *testing.T) {
	t.Parallel()
	cfg := fixtureRoot(t, Consumer, map[string]string{
		"bad.go":  "package w\nimport \"github.com/ricochet2200/glimmer/inputs\"\nfunc build() {\n\timg := inputs.NewImage(\"i\", nil)\n\timg.OnMouseDown = func() {}\n}\n",
		"good.go": "package w\nimport \"github.com/ricochet2200/glimmer/inputs\"\nfunc build() { b := inputs.NewButton(\"b\", \"\"); _ = b }\n",
	})
	got := CheckComposeDontRepaint(cfg)
	if n := len(findingsIn(got, "bad.go")); n != 1 {
		t.Errorf("bad.go: hand-rolled button must flag, got %d: %+v", n, got)
	}
	if n := len(findingsIn(got, "good.go")); n != 0 {
		t.Errorf("good.go: composing Button must not flag, got %d", n)
	}
	if len(got) > 0 && got[0].Severity != Blocking {
		t.Errorf("compose findings must be Blocking, got %v", got[0].Severity)
	}
}

func TestCheckVariantStyleField(t *testing.T) {
	t.Parallel()
	cfg := fixtureRoot(t, Framework, map[string]string{
		"bad.go":  "package w\n\ntype Chip struct{ Variant int }\n",
		"good.go": "package w\n\ntype Chip2 struct {\n\tVariant int\n\tFill    theme.ColorValue\n}\n",
		"dim.go":  "package w\n\ntype Chip3 struct {\n\tVariant     int\n\tBorderWidth theme.DimValue\n}\n",
		"none.go": "package w\n\ntype Plain struct{ Text string }\n",
	})
	got := CheckVariantStyleField(cfg)
	if n := len(findingsIn(got, "bad.go")); n != 1 {
		t.Errorf("bad.go: a Variant with no style field must flag (advisory), got %d: %+v", n, got)
	}
	if n := len(findingsIn(got, "good.go")); n != 0 {
		t.Errorf("good.go: a ColorValue field is what a variant overlays, must not flag, got %d", n)
	}
	if n := len(findingsIn(got, "dim.go")); n != 0 {
		t.Errorf("dim.go: a DimValue field counts too, must not flag, got %d", n)
	}
	if n := len(findingsIn(got, "none.go")); n != 0 {
		t.Errorf("none.go: no Variant field, must not flag, got %d", n)
	}
}

func TestCheckGofmt(t *testing.T) {
	t.Parallel()
	cfg := fixtureRoot(t, Framework, map[string]string{
		"bad.go":  "package w\nvar x=1\n",
		"good.go": "package w\n\nvar x = 1\n",
	})
	got := CheckGofmt(cfg)
	if n := len(findingsIn(got, "bad.go")); n != 1 {
		t.Errorf("bad.go: non-gofmt file must flag, got %d", n)
	}
	if fs := findingsIn(got, "bad.go"); len(fs) == 1 && fs[0].Severity != Blocking {
		t.Errorf("gofmt must be Blocking, got %v", fs[0].Severity)
	}
	if n := len(findingsIn(got, "good.go")); n != 0 {
		t.Errorf("good.go: gofmt-clean must not flag, got %d", n)
	}
}

func TestCheckCatalogCompleteness(t *testing.T) {
	t.Parallel()
	cfg := fixtureRoot(t, Framework, map[string]string{
		"widget.go": "package w\nfunc NewBadge(id string) *Badge { return nil }\nfunc NewChip(id string) *Chip { return nil }\ntype Badge struct{}\ntype Chip struct{}\n",
		"helper.go": "package w\nfunc NewThing() *Thing { return nil }\ntype Thing struct{}\n",
		// A preset of the registered Badge: a constructor, not a catalog entry.
		"preset.go": "package w\nfunc NewAlertBadge(id string) *Badge { return NewBadge(id) }\n",
	})
	registered := map[string]bool{"NewBadge": true} // NewChip deliberately unregistered

	got := CheckCatalogCompletenessAgainst(cfg, registered)
	if n := len(got); n != 1 {
		t.Fatalf("want 1 finding (NewChip), got %d: %+v", n, got)
	}
	if !strings.Contains(got[0].Message, "NewChip") {
		t.Errorf("finding should name NewChip, got %q", got[0].Message)
	}

	// Consumer-tier constructors are not catalog entries — never flagged.
	cfg2 := fixtureRoot(t, Consumer, map[string]string{
		"w.go": "package w\nfunc NewFoo(id string) *Foo { return nil }\ntype Foo struct{}\n",
	})
	if n := len(CheckCatalogCompletenessAgainst(cfg2, map[string]bool{})); n != 0 {
		t.Errorf("consumer tier must not be catalog-checked, got %d", n)
	}
}
