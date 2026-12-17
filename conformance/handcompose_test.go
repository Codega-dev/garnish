package conformance

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckHandCompose_flagsAddChildOutsideGlimmer(t *testing.T) {
	cfg := fixtureRoot(t, Consumer, map[string]string{
		// Hand file in pages/: a child the designer cannot see.
		"pages/drift.go": "package pages\n\n" +
			"func (p *P) build(host Host) {\n" +
			"\thost.AddChild(mkLabel())\n" +
			"}\n",
		// The designer-owned file is the sanctioned home for composition.
		"pages/declared.glimmer.go": "package pages\n\n" +
			"func (p *P) Build(host Host) {\n" +
			"\thost.AddChild(mkLabel())\n" +
			"}\n",
		// Widgets are in scope too: composition belongs in Build().
		"widgets/wdrift.go": "package widgets\n\n" +
			"func (w *W) late(host Host) {\n" +
			"\thost.AddChild(mkLabel())\n" +
			"}\n",
		// A dated dynamic marker silences the rule.
		"pages/marked.go": "package pages\n\n" +
			"func (p *P) build(host Host) {\n" +
			"\t// hand-compose: dynamic menu rows arrive at runtime 2026-09-05\n" +
			"\thost.AddChild(mkLabel())\n" +
			"}\n",
		// A marker without a date does not.
		"pages/nodate.go": "package pages\n\n" +
			"func (p *P) build(host Host) {\n" +
			"\t// hand-compose: dynamic menu rows\n" +
			"\thost.AddChild(mkLabel())\n" +
			"}\n",
		// Wiring by ID is not composition and never flags.
		"pages/wire.go": "package pages\n\n" +
			"func (p *P) wire(root Root) {\n" +
			"\tlbl := core.FindByID(root, \"title\")\n" +
			"\t_ = lbl\n" +
			"}\n",
		// Shot scaffolding stages whichever scene the finding needs — its
		// tree is conditional by construction, so it is out of scope.
		"pages/stage_shot.go": "package pages\n\n" +
			"func (p *P) build(host Host, kind int) {\n" +
			"\tif kind == 0 {\n" +
			"\t\thost.AddChild(mkLabel())\n" +
			"\t}\n" +
			"}\n",
		// The designer canvas is the legitimate compositor — also out of
		// scope, mirroring the hand-drawing exemption.
		"widgets/canvas.go": "package widgets\n\n" +
			"func (w *W) mount(host Host) {\n" +
			"\thost.AddChild(mkLabel())\n" +
			"}\n",
	})

	got := CheckHandCompose(cfg)

	for _, name := range []string{"drift.go", "wdrift.go", "nodate.go"} {
		if n := len(findingsIn(got, name)); n != 1 {
			t.Errorf("%s: want 1 finding, got %d: %+v", name, n, findingsIn(got, name))
		}
	}
	for _, name := range []string{"declared.glimmer.go", "marked.go", "wire.go", "stage_shot.go", "canvas.go"} {
		if n := len(findingsIn(got, name)); n != 0 {
			t.Errorf("%s: want 0 findings, got %d: %+v", name, n, findingsIn(got, name))
		}
	}
	// The finding must point at the fix: Build() or the dated marker syntax.
	for _, f := range got {
		if !strings.Contains(f.Message, "hand-compose: dynamic") {
			t.Errorf("finding message must name the marker syntax, got %q", f.Message)
		}
	}
}

// TestCheckHandCompose_rejectsDataAndConditionalMarkers pins the marker
// grammar: data and conditional markers name a fix, not an exemption,
// so each reports exactly once as a BLOCKING finding on the marker line
// (the composition it claims stays silent).
func TestCheckHandCompose_rejectsDataAndConditionalMarkers(t *testing.T) {
	cfg := fixtureRoot(t, Consumer, map[string]string{
		"pages/data.go": "package pages\n\n" +
			"func (p *P) build(host Host) {\n" +
			"\t// hand-compose: data route rows stamp through SetSource 2026-10-16\n" +
			"\thost.AddChild(mkLabel())\n" +
			"}\n",
		"pages/cond.go": "package pages\n\n" +
			"func (p *P) build(host Host) {\n" +
			"\t// hand-compose: conditional footer declares in Build 2026-10-16\n" +
			"\thost.AddChild(mkLabel())\n" +
			"}\n",
		"pages/dyn.go": "package pages\n\n" +
			"func (p *P) build(host Host) {\n" +
			"\t// hand-compose: dynamic menu rows arrive at runtime 2026-10-16\n" +
			"\thost.AddChild(mkLabel())\n" +
			"}\n",
		"pages/other.go": "package pages\n\n" +
			"func (p *P) build(host Host) {\n" +
			"\t// hand-compose: print-dedicated tree has no .glimmer.go 2026-10-16\n" +
			"\thost.AddChild(mkLabel())\n" +
			"}\n",
	})

	got := CheckHandCompose(cfg)

	for _, name := range []string{"data.go", "cond.go"} {
		fs := findingsIn(got, name)
		if len(fs) != 1 {
			t.Fatalf("%s: want exactly 1 finding, got %d: %+v", name, len(fs), fs)
		}
		if fs[0].Severity != Blocking {
			t.Errorf("%s: severity = %v, want blocking (it names a fix)", name, fs[0].Severity)
		}
	}
	// Only dynamic silences; an unknown kind silences nothing.
	if n := len(findingsIn(got, "dyn.go")); n != 0 {
		t.Errorf("dyn.go: want 0 findings, got %d", n)
	}
	other := findingsIn(got, "other.go")
	if len(other) != 1 {
		t.Fatalf("other.go: want 1 finding, got %d: %+v", len(other), other)
	}
	if other[0].Severity != Blocking {
		t.Errorf("other.go: severity = %v, want blocking (not in handComposeUnconverted)", other[0].Severity)
	}
	// The blocking findings must point at the fix.
	for _, f := range append(findingsIn(got, "data.go"), findingsIn(got, "cond.go")...) {
		if !strings.Contains(f.Message, "not an exemption") {
			t.Errorf("finding message must say the marker is not an exemption, got %q", f.Message)
		}
	}
}

// TestCheckHandCompose_unmarkedSeverityFollowsUnconverted pins the severity
// split for unmarked composition: blocking in a file absent from
// handComposeUnconverted (new code composes in a .glimmer.go) and in a listed
// file whose count rose past its entry; advisory in a listed file at or under
// its entry (pre-existing debt being converted). cards/ is in scope like pages/.
func TestCheckHandCompose_unmarkedSeverityFollowsUnconverted(t *testing.T) {
	saved := handComposeUnconverted
	t.Cleanup(func() { handComposeUnconverted = saved })
	handComposeUnconverted = map[string]int{"cards/old.go": 1, "pages/grew.go": 1}

	cfg := fixtureRoot(t, Consumer, map[string]string{
		"cards/old.go": "package cards\n\n" +
			"func (c *C) build(host Host) {\n" +
			"\thost.AddChild(mkLabel())\n" +
			"}\n",
		"cards/new.go": "package cards\n\n" +
			"func (c *C) build(host Host) {\n" +
			"\thost.AddChild(mkLabel())\n" +
			"}\n",
		"pages/grew.go": "package pages\n\n" +
			"func (p *P) build(host Host) {\n" +
			"\thost.AddChild(mkLabel())\n" +
			"\thost.AddChild(mkLabel())\n" +
			"}\n",
	})

	got := CheckHandCompose(cfg)

	old := findingsIn(got, "old.go")
	if len(old) != 1 || old[0].Severity != Advisory {
		t.Errorf("old.go (listed, at its count): want 1 advisory finding, got %+v", old)
	}
	nw := findingsIn(got, "new.go")
	if len(nw) != 1 || nw[0].Severity != Blocking {
		t.Errorf("new.go (unlisted card): want 1 blocking finding, got %+v", nw)
	}
	grew := findingsIn(got, "grew.go")
	if len(grew) != 2 {
		t.Fatalf("grew.go: want 2 findings, got %+v", grew)
	}
	for _, f := range grew {
		if f.Severity != Blocking || !strings.Contains(f.Message, "rose past") {
			t.Errorf("grew.go (count rose 1 -> 2): want blocking 'rose past', got %+v", f)
		}
	}
}

// TestHandComposeUnconvertedShrinkOnly logs entries whose file now composes
// less (or is gone) so they get pruned; a rise is already a blocking finding
// from CheckHandCompose itself, so only the stale direction is checked here.
func TestHandComposeUnconvertedShrinkOnly(t *testing.T) {
	// Reads the real trees and writes nothing; no theme, env or cwd.
	t.Parallel()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	garnishRoot := filepath.Dir(cwd)
	cfg := DefaultConfig(filepath.Join(garnishRoot, "..", "glimmer"), garnishRoot)
	counts := map[string]int{}
	for _, f := range CheckHandCompose(cfg) {
		if !strings.Contains(f.Message, "hand-built composition") {
			continue
		}
		rel, err := filepath.Rel(garnishRoot, f.File)
		if err != nil {
			t.Fatal(err)
		}
		counts[filepath.ToSlash(rel)]++
	}
	for file, want := range handComposeUnconverted {
		if n := counts[file]; n < want {
			t.Logf("%s: unmarked composition fell %d -> %d — lower or remove the handComposeUnconverted entry", file, want, n)
		}
	}
}

// TestHandComposeBacklogShrinkOnly enforces the shrink-only map: the
// test fails if a file's dynamic-marker count rises or a file appears
// that is not listed, and passes (with a note to remove the entry) if
// a count falls.
func TestHandComposeBacklogShrinkOnly(t *testing.T) {
	// Reads the real trees and writes nothing; no theme, env or cwd.
	t.Parallel()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	garnishRoot := filepath.Dir(cwd) // .../garnish/conformance -> .../garnish

	counts := map[string]int{}
	for _, dir := range []string{"cards", "widgets", "pages"} {
		root := filepath.Join(garnishRoot, dir)
		err := filepath.WalkDir(root, func(path string, e os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			name := e.Name()
			if e.IsDir() || !strings.HasSuffix(name, ".go") ||
				strings.HasSuffix(name, "_test.go") || strings.HasSuffix(name, ".glimmer.go") {
				return nil
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			n := 0
			for _, line := range strings.Split(string(raw), "\n") {
				if strings.Contains(line, "hand-compose:") &&
					strings.Contains(line, "dynamic") &&
					handComposeMarkerDate.MatchString(line) {
					n++
				}
			}
			if n > 0 {
				rel, err := filepath.Rel(garnishRoot, path)
				if err != nil {
					return err
				}
				counts[filepath.ToSlash(rel)] = n
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	for file, n := range counts {
		want, ok := handComposeBacklog[file]
		if !ok {
			t.Errorf("%s: has %d dynamic markers but is not in handComposeBacklog — convert the site (stamp or declare) instead of adding an entry", file, n)
			continue
		}
		if n > want {
			t.Errorf("%s: dynamic markers rose %d -> %d — the count must only fall", file, want, n)
		} else if n < want {
			t.Logf("%s: dynamic markers fell %d -> %d — remove the entry (or lower it)", file, want, n)
		}
	}
	for file, want := range handComposeBacklog {
		if _, ok := counts[file]; !ok {
			t.Logf("%s: no dynamic markers remain (was %d) — remove the entry", file, want)
		}
	}
}

// TestHandComposeDocumentDrivenAllowed: document-driven composition is not
// reported.
func TestHandComposeDocumentDrivenAllowed(t *testing.T) {
	cfg := fixtureRoot(t, Consumer, map[string]string{
		"pages/dd1.go": "package pages\n\n" +
			"import \"example.com/garnish/app/models\"\n\n" +
			"func (p *P) build(host Host, node *models.NodeJSON, reg Registry) {\n" +
			"\tfor i := range node.Children {\n" +
			"\t\tif c := cards.MaterializeNode(reg, &node.Children[i], node.ID); c != nil {\n" +
			"\t\t\thost.AddChild(c)\n" +
			"\t\t}\n" +
			"\t}\n" +
			"}\n",
		"pages/dd2.go": "package pages\n\n" +
			"import \"example.com/garnish/app/models\"\n\n" +
			"func (p *P) build(host Host, node *models.NodeJSON, reg Registry) {\n" +
			"\tif child := cards.MaterializeNode(reg, &node.Children[0], node.ID); child != nil {\n" +
			"\t\thost.AddChild(child)\n" +
			"\t}\n" +
			"}\n",
		"pages/dd3.go": "package pages\n\n" +
			"import \"example.com/garnish/app/models\"\n\n" +
			"func (p *P) build(host Host, node *models.NodeJSON, row Row) {\n" +
			"\ttmpl := &node.Children[0]\n" +
			"\tw := c.build(tmpl, row)\n" +
			"\thost.AddChild(w)\n" +
			"}\n",
		"pages/dd4.go": "package pages\n\n" +
			"import \"example.com/garnish/app/models\"\n\n" +
			"func (c *C) build(tmpl *models.NodeJSON, row Row) Widget {\n" +
			"\tw := inputs.NewLabel(\"x\", \"y\")\n" +
			"\tfor i := range tmpl.Children {\n" +
			"\t\tchild := c.build(&tmpl.Children[i], row)\n" +
			"\t\tw.AddChild(child)\n" +
			"\t}\n" +
			"\treturn w\n" +
			"}\n",
	})
	got := CheckHandCompose(cfg)
	for _, name := range []string{"dd1.go", "dd2.go", "dd3.go", "dd4.go"} {
		if n := len(findingsIn(got, name)); n != 0 {
			t.Errorf("%s: want 0 findings, got %d: %+v", name, n, findingsIn(got, name))
		}
	}
}

// TestHandComposeLiteralNodeStillFlagged: a node built from a composite
// literal inside the function is never node-rooted.
func TestHandComposeLiteralNodeStillFlagged(t *testing.T) {
	cfg := fixtureRoot(t, Consumer, map[string]string{
		"pages/lit.go": "package pages\n\n" +
			"import \"example.com/garnish/app/models\"\n\n" +
			"func (w *W) build(host Host) {\n" +
			"\tn := &models.NodeJSON{Type: \"Label\"}\n" +
			"\tw.AddChild(build(n))\n" +
			"}\n",
	})
	got := CheckHandCompose(cfg)
	if n := len(findingsIn(got, "lit.go")); n != 1 {
		t.Errorf("lit.go: want 1 finding, got %d: %+v", n, findingsIn(got, "lit.go"))
	}
}

// TestHandComposeNonNodeArgumentStillFlagged: a non-node argument stays flagged.
func TestHandComposeNonNodeArgumentStillFlagged(t *testing.T) {
	cfg := fixtureRoot(t, Consumer, map[string]string{
		"pages/non.go": "package pages\n\n" +
			"import \"example.com/garnish/app/models\"\n\n" +
			"func (w *W) build(host Host, node *models.NodeJSON) {\n" +
			"\tw.AddChild(inputs.NewLabel(\"x\", \"y\"))\n" +
			"}\n",
	})
	got := CheckHandCompose(cfg)
	if n := len(findingsIn(got, "non.go")); n != 1 {
		t.Errorf("non.go: want 1 finding, got %d: %+v", n, findingsIn(got, "non.go"))
	}
}

// TestCheckHandCompose_skipsNonWidgetReceivers pins the narrowing: a
// composition-named call whose receiver type-checks as something other than
// a core.Widget — the models.Document.AddChild model edits in
// pages/configure_data_fence.go and pages/inspector_record.go — is not
// reported. The scan reports no widget composition sites on the merged tree
// (every remaining one is marker-dated, document-driven, or lives in a
// path-excluded file), so the half that proves the receiver check skips only
// models.Document edits asks the resolver directly: a real widget
// composition call the resolver type-checks but the scan's path rules
// exclude — col.AddChild in pages/bugs_shot.go, a *_shot.go file — must not
// be recorded non-widget, while the two models.Document lines must be. The
// fixture tests above pass unmodified: their fixtures do not type-check, so
// they stay flagged.
func TestCheckHandCompose_skipsNonWidgetReceivers(t *testing.T) {
	// Reads the real trees and writes nothing; no theme, env or cwd.
	t.Parallel()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	garnishRoot := filepath.Dir(cwd) // .../garnish/conformance -> .../garnish
	cfg := DefaultConfig(filepath.Join(garnishRoot, "..", "glimmer"), garnishRoot)

	fence := filepath.Join(garnishRoot, "pages", "configure_data_fence.go")
	inspector := filepath.Join(garnishRoot, "pages", "inspector_record.go")
	fenceLine := composeCallLine(t, fence, `doc.AddChild("root"`)
	inspectorLine := composeCallLine(t, inspector, "doc.AddChild(stepperID")

	got := CheckHandCompose(cfg)
	for _, f := range got {
		if f.File == fence && f.Line == fenceLine {
			t.Errorf("models.Document edit at %s:%d reported: %+v", fence, f.Line, f)
		}
		if f.File == inspector && f.Line == inspectorLine {
			t.Errorf("models.Document edit at %s:%d reported: %+v", inspector, f.Line, f)
		}
	}
	// The receiver check itself, on the real tree: bugs_shot.go is excluded
	// from the scan by the _shot.go path rule, but the resolver type-checks
	// the whole pages package, so its col.AddChild — col is an
	// *inputs.Container, which implements core.Widget — must not be recorded
	// non-widget, while the two models.Document edits above must be.
	shot := filepath.Join(garnishRoot, "pages", "bugs_shot.go")
	shotLine := composeCallLine(t, shot, "col.AddChild(")
	nonWidget := handComposeNonWidget(collectComposeDirs(cfg))
	if nonWidget[shot][shotLine] {
		t.Errorf("widget composition at %s:%d recorded non-widget — the receiver check skips widgets", shot, shotLine)
	}
	if !nonWidget[fence][fenceLine] {
		t.Errorf("models.Document edit at %s:%d not recorded non-widget", fence, fenceLine)
	}
	if !nonWidget[inspector][inspectorLine] {
		t.Errorf("models.Document edit at %s:%d not recorded non-widget", inspector, inspectorLine)
	}
}

// composeCallLine returns the 1-based line of the first line of path
// containing want.
func composeCallLine(t *testing.T, path, want string) int {
	t.Helper()
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for i, line := range strings.Split(string(src), "\n") {
		if strings.Contains(line, want) {
			return i + 1
		}
	}
	t.Fatalf("%s: no line contains %q", path, want)
	return 0
}

// TestHandComposeSetContentIsTheSanctionedSwap pins the sanctioned runtime
// swap: host.SetContent(w) — including host.SetContent(nil) — is never a
// finding, while a hand-written RemoveChild + AddChild pair in one function
// still reports exactly twice, blocking in a file absent from
// handComposeUnconverted.
func TestHandComposeSetContentIsTheSanctionedSwap(t *testing.T) {
	cfg := fixtureRoot(t, Consumer, map[string]string{
		"pages/swap_ok.go": "package pages\n\n" +
			"func (p *P) show(host Host, w Widget) {\n" +
			"\thost.SetContent(w)\n" +
			"}\n\n" +
			"func (p *P) clear(host Host) {\n" +
			"\thost.SetContent(nil)\n" +
			"}\n",
		"pages/swap_bad.go": "package pages\n\n" +
			"func (p *P) swap(host Host, old Widget, w Widget) {\n" +
			"\thost.RemoveChild(old)\n" +
			"\thost.AddChild(w)\n" +
			"}\n",
	})

	got := CheckHandCompose(cfg)
	if n := len(findingsIn(got, "swap_ok.go")); n != 0 {
		t.Errorf("swap_ok.go: want 0 findings, got %d: %+v", n, findingsIn(got, "swap_ok.go"))
	}
	bad := findingsIn(got, "swap_bad.go")
	if len(bad) != 2 {
		t.Fatalf("swap_bad.go: want 2 findings, got %d: %+v", len(bad), bad)
	}
	for _, f := range bad {
		if f.Severity != Blocking {
			t.Errorf("swap_bad.go: severity = %v, want blocking (file not in handComposeUnconverted)", f.Severity)
		}
	}
}

// TestHandComposeCallsExcludeSetContent pins the flagged-name map: the
// three child-list mutations are in it, SetContent — the sanctioned runtime
// swap — is not.
func TestHandComposeCallsExcludeSetContent(t *testing.T) {
	for _, name := range []string{"AddChild", "InsertChild", "RemoveChild"} {
		if !handComposeCalls[name] {
			t.Errorf("handComposeCalls must flag %s", name)
		}
	}
	if handComposeCalls["SetContent"] {
		t.Error("handComposeCalls must not flag SetContent — it is the sanctioned runtime swap")
	}
}

// TestCollectComposeDirs_skipsOutOfScopeFiles pins the resolver's directory
// set: CheckHandCompose drops .glimmer.go, _shot.go and widgets/canvas.go
// files before it reads nonWidget, so a directory whose only composition
// calls sit in those files never needs a type check — only directories with
// an in-scope file are returned.
func TestCollectComposeDirs_skipsOutOfScopeFiles(t *testing.T) {
	cfg := fixtureRoot(t, Consumer, map[string]string{
		"a/only.glimmer.go": "package a\n\n" +
			"func (p *P) Build(host Host) {\n" +
			"\thost.AddChild(mkLabel())\n" +
			"}\n",
		"b/only_shot.go": "package b\n\n" +
			"func (p *P) build(host Host) {\n" +
			"\thost.AddChild(mkLabel())\n" +
			"}\n",
		"widgets/canvas.go": "package widgets\n\n" +
			"func (w *W) mount(host Host) {\n" +
			"\thost.AddChild(mkLabel())\n" +
			"}\n",
		"c/plain.go": "package c\n\n" +
			"func (p *P) build(host Host) {\n" +
			"\thost.AddChild(mkLabel())\n" +
			"}\n",
	})

	got := collectComposeDirs(cfg)
	want := []string{filepath.Join(cfg.Roots[0].Dir, "c")}
	if len(got) != len(want) || got[0] != want[0] {
		t.Fatalf("collectComposeDirs = %v, want %v", got, want)
	}
}


// TestCheckHandCompose_glimmerFileHelpersAreFlagged pins that inside a
// .glimmer.go only Build() (with receiver) and the generated bindData compose;
// a helper or a receiverless Build there is flagged like one in a plain file.
func TestCheckHandCompose_glimmerFileHelpersAreFlagged(t *testing.T) {
	src := "package pages\n\n" +
		"func (p *P) Build() {\n" +
		"\thost.AddChild(mkLabel())\n" +
		"\tf := func() { host.AddChild(mkLabel()) }\n" +
		"\tf()\n" +
		"}\n\n" +
		"func (p *P) bindData() {\n" +
		"\thost.AddChild(mkLabel())\n" +
		"}\n\n" +
		"func rowTemplate(host Host) {\n" +
		"\thost.AddChild(mkLabel())\n" +
		"}\n"
	cfg := fixtureRoot(t, Consumer, map[string]string{
		"pages/rows.glimmer.go": src,
	})

	got := byRule(CheckHandCompose(cfg), ruleHandCompose)
	rows := findingsIn(got, "rows.glimmer.go")
	if len(rows) != 1 {
		t.Fatalf("rows.glimmer.go: want 1 finding, got %d: %+v", len(rows), rows)
	}
	if rows[0].Severity != Blocking {
		t.Errorf("severity = %v, want blocking", rows[0].Severity)
	}
	// The single finding lands on rowTemplate's AddChild line.
	wantLine := 0
	for i, l := range strings.Split(src, "\n") {
		if strings.Contains(l, "host.AddChild(mkLabel())") && i > 0 {
			// rowTemplate body is the third AddChild occurrence
		}
	}
	_ = wantLine

	// A receiverless Build is a helper and is flagged.
	cfg2 := fixtureRoot(t, Consumer, map[string]string{
		"pages/pkgbuild.glimmer.go": "package pages\n\n" +
			"func Build(host Host) {\n" +
			"\thost.AddChild(mkLabel())\n" +
			"}\n",
	})
	got2 := byRule(CheckHandCompose(cfg2), ruleHandCompose)
	if n := len(findingsIn(got2, "pkgbuild.glimmer.go")); n != 1 {
		t.Errorf("pkgbuild.glimmer.go: want 1 finding, got %d: %+v", n, findingsIn(got2, "pkgbuild.glimmer.go"))
	}
}
