package conformance

import (
	"os"
	"path/filepath"
	"testing"
)

// frameworkWideGlimmerSrc resolves the glimmer tree the way TestConformance
// does: GLIMMER_SRC, defaulting to the sibling checkout.
func frameworkWideGlimmerSrc(t *testing.T) string {
	t.Helper()
	glimmerSrc := os.Getenv("GLIMMER_SRC")
	if glimmerSrc != "" {
		return glimmerSrc
	}
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(filepath.Dir(cwd), "..", "glimmer")
}

// TestFrameworkDisciplineCoversEveryGlimmerPackage runs the discipline rules
// over every non-widget glimmer package and requires no Blocking finding.
func TestFrameworkDisciplineCoversEveryGlimmerPackage(t *testing.T) {
	t.Parallel()
	cfg := FrameworkWideConfig(frameworkWideGlimmerSrc(t))
	findings := RunAll(cfg)
	for _, f := range findings {
		t.Logf("[%s] %s:%d: %s", f.Rule, f.File, f.Line, f.Message)
	}
	if b := BlockingFindings(findings); len(b) > 0 {
		t.Errorf("%d blocking framework-discipline findings over the non-widget glimmer tree", len(b))
	}
}

// TestFrameworkWideConfigReachesNonWidgetPackages pins the root set: the
// discipline scope must reach past the ten widget packages (core, theme,
// render, layout) and must not collapse back to them (inputs stays out).
func TestFrameworkWideConfigReachesNonWidgetPackages(t *testing.T) {
	t.Parallel()
	cfg := FrameworkWideConfig(frameworkWideGlimmerSrc(t))
	byBase := map[string]Root{}
	for _, r := range cfg.Roots {
		byBase[filepath.Base(r.Dir)] = r
	}
	for _, want := range []string{"core", "theme", "render", "layout"} {
		r, ok := byBase[want]
		if !ok {
			t.Errorf("FrameworkWideConfig has no root for %q (roots: %d)", want, len(cfg.Roots))
			continue
		}
		if r.Tier != Framework {
			t.Errorf("root %q is tier %v, want framework", want, r.Tier)
		}
		if r.Repo != "glimmer" {
			t.Errorf("root %q is repo %q, want glimmer", want, r.Repo)
		}
	}
	if _, ok := byBase["inputs"]; ok {
		t.Error("FrameworkWideConfig must not include the widget package inputs — the discipline scope is every package outside the ten DefaultConfig scans")
	}
	for _, r := range Rules() {
		switch r.Name {
		case ruleLeakyImport, ruleNoReflect, RuleScan:
			if !cfg.enabled(r.Name) {
				t.Errorf("FrameworkWideConfig disables the discipline rule %q", r.Name)
			}
		default:
			if cfg.enabled(r.Name) {
				t.Errorf("FrameworkWideConfig leaves %q enabled — only leaky-import, no-runtime-reflect and scan run framework-wide", r.Name)
			}
		}
	}
}

// TestFrameworkWideConfigFlagsOnlyDisciplineViolations proves the scope over
// a temp tree shaped like glimmer: a reflect import and a garnish import in
// core/ are flagged, while image/color literals there are not (the styling
// rules stay off — color.RGBA is defined, not misused, outside the widget
// packages).
func TestFrameworkWideConfigFlagsOnlyDisciplineViolations(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	files := map[string]string{
		"core/reflect.go": "package core\n\nimport \"reflect\"\n\nvar _ = reflect.TypeOf(0)\n",
		"core/leak.go":    "package core\n\nimport _ \"example.com/garnish/widgets\"\n",
		"core/clean.go":   "package core\n\nimport \"image/color\"\n\nvar C = color.RGBA{R: 0x11, G: 0x22, B: 0x33, A: 0xff}\n",
	}
	for name, src := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	got := RunAll(FrameworkWideConfig(dir))
	if n := len(byRule(findingsIn(got, "reflect.go"), ruleNoReflect)); n != 1 {
		t.Errorf("reflect.go: want 1 no-runtime-reflect finding, got %d: %+v", n, got)
	}
	if n := len(byRule(findingsIn(got, "leak.go"), ruleLeakyImport)); n != 1 {
		t.Errorf("leak.go: want 1 leaky-import finding, got %d: %+v", n, got)
	}
	if n := len(findingsIn(got, "clean.go")); n != 0 {
		t.Errorf("clean.go: image/color literals must not flag framework-wide (styling rules stay off), got %d: %+v", n, findingsIn(got, "clean.go"))
	}
}
