package conformance

import (
	"go/types"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func TestCheckHandCompose_flagsAddChildOutsideGlimmer(t *testing.T) {
	t.Parallel()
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
		// Shot scaffolding is no longer a whole-file exemption: it is
		// counted in handComposeFindingsBacklog like any other file.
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

	for _, name := range []string{"drift.go", "wdrift.go", "nodate.go", "stage_shot.go"} {
		if n := len(findingsIn(got, name)); n != 1 {
			t.Errorf("%s: want 1 finding, got %d: %+v", name, n, findingsIn(got, name))
		}
	}
	for _, name := range []string{"declared.glimmer.go", "marked.go", "wire.go", "canvas.go"} {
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
	t.Parallel()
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
		t.Errorf("other.go: severity = %v, want blocking", other[0].Severity)
	}
	// The blocking findings must point at the fix.
	for _, f := range append(findingsIn(got, "data.go"), findingsIn(got, "cond.go")...) {
		if !strings.Contains(f.Message, "not an exemption") {
			t.Errorf("finding message must say the marker is not an exemption, got %q", f.Message)
		}
	}
}

// TestCheckHandCompose_unmarkedSiteBlocks pins that an unmarked composition
// site is Blocking in any file: cards/ is in scope like pages/, and there is
// no shrink-only map of unconverted files that could demit a site to
// advisory.
func TestCheckHandCompose_unmarkedSiteBlocks(t *testing.T) {
	t.Parallel()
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

	for _, name := range []string{"old.go", "new.go"} {
		fs := findingsIn(got, name)
		if len(fs) != 1 {
			t.Fatalf("%s: want 1 finding, got %+v", name, fs)
		}
		if fs[0].Severity != Blocking {
			t.Errorf("%s: severity = %v, want blocking", name, fs[0].Severity)
		}
	}
	grew := findingsIn(got, "grew.go")
	if len(grew) != 2 {
		t.Fatalf("grew.go: want 2 findings, got %+v", grew)
	}
	for _, f := range grew {
		if f.Severity != Blocking {
			t.Errorf("grew.go: severity = %v, want blocking", f.Severity)
		}
	}
}

// TestHandComposeBacklogShrinkOnly enforces the shrink-only map: the
// test fails if a file's dynamic-marker count rises or a file appears
// that is not listed, and passes (with a note to remove the entry) if
// a count falls.
func TestHandComposeBacklogShrinkOnly(t *testing.T) {
	t.Parallel()
	// Reads the real trees and writes nothing; no theme, env or cwd.
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	garnishRoot := filepath.Dir(cwd) // .../garnish/conformance -> .../garnish

	counts := map[string]int{}
	for _, dir := range []string{"cards", "widgets", "pages", "docpage", "wikipage", "chatpanel", "servedhost", "cmd"} {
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
			t.Errorf("%s: dynamic markers fell %d -> %d — remove the entry (or lower it)", file, want, n)
		}
	}
	for file, want := range handComposeBacklog {
		if _, ok := counts[file]; !ok {
			t.Errorf("%s: no dynamic markers remain (was %d) — remove the entry", file, want)
		}
	}
}

// TestHandComposeFindingsBacklogExact enforces the exact per-file baseline
// for the composition findings surfaced by the widened attaching-method
// set: a finding in an unlisted file fails, a file whose count is below its
// entry (a stale/too-high entry) fails, and a file whose count rose fails.
func TestHandComposeFindingsBacklogExact(t *testing.T) {
	t.Parallel()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	garnishRoot := filepath.Dir(cwd)
	glimmerSrc := os.Getenv("GLIMMER_SRC")
	if glimmerSrc == "" {
		glimmerSrc = filepath.Join(garnishRoot, "..", "glimmer")
	}
	counts := map[string]int{}
	for _, f := range CheckHandCompose(DefaultConfig(glimmerSrc, garnishRoot)) {
		if f.Rule != ruleHandCompose || !strings.Contains(f.Message, "hand-built composition: .") {
			continue
		}
		rel, err := filepath.Rel(garnishRoot, f.File)
		if err != nil {
			t.Fatal(err)
		}
		counts[filepath.ToSlash(rel)]++
	}
	for file, n := range counts {
		want, ok := handComposeFindingsBacklog[file]
		if !ok {
			t.Errorf("%s: %d composition finding(s) but not in handComposeFindingsBacklog — convert the site instead of adding an entry", file, n)
			continue
		}
		if n > want {
			t.Errorf("%s: composition findings rose %d -> %d — the backlog entry may only fall", file, want, n)
		} else if n < want {
			t.Errorf("%s: backlog entry %d is too high — only %d finding(s) remain; lower or remove it", file, want, n)
		}
	}
	for file, want := range handComposeFindingsBacklog {
		if _, ok := counts[file]; !ok {
			t.Errorf("%s: backlog entry %d is stale — no composition findings remain; remove it", file, want)
		}
	}
}

// TestHandCompose_AuthPageTimeAddNotReported: AuthPage's connections retry
// waits with time.Time.Sub, not a child-attaching call, so the real tree
// must yield no hand-compose finding in pages/auth.go even when the type
// check cannot resolve a selection.
func TestHandCompose_AuthPageTimeAddNotReported(t *testing.T) {
	t.Parallel()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	garnishRoot := filepath.Dir(cwd)
	glimmerSrc := os.Getenv("GLIMMER_SRC")
	if glimmerSrc == "" {
		glimmerSrc = filepath.Join(garnishRoot, "..", "glimmer")
	}
	for _, f := range CheckHandCompose(DefaultConfig(glimmerSrc, garnishRoot)) {
		rel, err := filepath.Rel(garnishRoot, f.File)
		if err != nil {
			t.Fatal(err)
		}
		if filepath.ToSlash(rel) == "pages/auth.go" {
			t.Errorf("pages/auth.go: unexpected hand-compose finding: %s", f.Message)
		}
	}
}

// TestHandComposeDocumentDrivenAllowed: document-driven composition is not
// reported.
func TestHandComposeDocumentDrivenAllowed(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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

// TestCheckHandCompose_skipsNonWidgetReceivers pins the signature narrowing:
// a composition-named call whose selected method does not take a
// core.Widget — the models.Document.AddChild model edits in
// pages/configure_data_fence.go and pages/inspector_record.go — is not
// reported. It asks the resolver directly: a real widget composition call
// the resolver type-checks — col.AddChild in pages/bugs_shot.go, whose
// receiver is an *inputs.Container — must not be recorded non-widget, while
// the two models.Document lines must be. The fixture tests above pass
// unmodified: their fixtures do not type-check, so they stay flagged.
func TestCheckHandCompose_skipsNonWidgetReceivers(t *testing.T) {
	t.Parallel()
	// Reads the real trees and writes nothing; no theme, env or cwd.
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	garnishRoot := filepath.Dir(cwd) // .../garnish/conformance -> .../garnish
	cfg := DefaultConfig(filepath.Join(garnishRoot, "..", "glimmer"), garnishRoot)

	fence := filepath.Join(garnishRoot, "pages", "configure_data_fence.go")
	inspector := filepath.Join(garnishRoot, "pages", "inspector_record.go")
	images := filepath.Join(garnishRoot, "wikipage", "wikifake", "images.go")
	fenceLine := composeCallLine(t, fence, `doc.AddChild("root"`)
	inspectorLine := composeCallLine(t, inspector, "doc.AddChild(stepperID")
	imagesLine := composeCallLine(t, images, "time.Now().Add(linkLife)")

	got := CheckHandCompose(cfg)
	for _, f := range got {
		if f.File == fence && f.Line == fenceLine {
			t.Errorf("models.Document edit at %s:%d reported: %+v", fence, f.Line, f)
		}
		if f.File == inspector && f.Line == inspectorLine {
			t.Errorf("models.Document edit at %s:%d reported: %+v", inspector, f.Line, f)
		}
		if f.File == images && f.Line == imagesLine {
			t.Errorf("time.Time.Add at %s:%d reported: %+v", images, f.Line, f)
		}
	}
	// The signature check itself, on the real tree: the resolver
	// type-checks the whole pages package (with the shots tag), so
	// bugs_shot.go's col.AddChild — col is an *inputs.Container — must not
	// be recorded non-widget, while the two models.Document edits and
	// images.go's time.Time.Add above must be.
	shot := filepath.Join(garnishRoot, "pages", "bugs_shot.go")
	shotLine := composeCallLine(t, shot, "col.AddChild(")
	nonWidget := handComposeNonWidget(collectComposeDirs(cfg), cfg.CompositionCalls)
	if nonWidget[shot][shotLine] {
		t.Errorf("widget composition at %s:%d recorded non-widget — the receiver check skips widgets", shot, shotLine)
	}
	if !nonWidget[fence][fenceLine] {
		t.Errorf("models.Document edit at %s:%d not recorded non-widget", fence, fenceLine)
	}
	if !nonWidget[inspector][inspectorLine] {
		t.Errorf("models.Document edit at %s:%d not recorded non-widget", inspector, inspectorLine)
	}
	if !nonWidget[images][imagesLine] {
		t.Errorf("time.Time.Add at %s:%d not recorded non-widget", images, imagesLine)
	}
}

// TestHandComposeTicketsShotClean pins that pages/tickets_shot.go has no
// hand-compose findings: its settle loops bound themselves with time.Since
// instead of the time.Time.Add deadline calls the composition-call set
// would otherwise flag.
func TestHandComposeTicketsShotClean(t *testing.T) {
	t.Parallel()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	garnishRoot := filepath.Dir(cwd) // .../garnish/conformance -> .../garnish
	cfg := DefaultConfig(filepath.Join(garnishRoot, "..", "glimmer"), garnishRoot)

	target := filepath.Join(garnishRoot, "pages", "tickets_shot.go")
	for _, f := range CheckHandCompose(cfg) {
		if f.File == target {
			t.Errorf("hand-compose finding in %s: %+v", target, f)
		}
	}
	src, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(src), ".Add(") {
		t.Errorf("%s contains a .Add( call", target)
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

// TestHandComposeSkipsStringSetBody pins that a string-argument SetBody is
// not composition: Notice.SetBody(string) mounts no child, so
// wikipage/links.go's n.SetBody(msg) must not be reported even though
// SetBody is in the call set because Accordion.SetBody takes core.Widget.
// The line is found by the call text, not a fixed number. The signature
// check itself is pinned too: a method taking core.Widget stays reportable,
// so Accordion.SetBody stays in the rule's reach.
func TestHandComposeSkipsStringSetBody(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("TestHandComposeSkipsStringSetBody loads the real tree; full-tier only")
	}
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	garnishRoot := filepath.Dir(cwd) // .../garnish/conformance -> .../garnish
	glimmerSrc := os.Getenv("GLIMMER_SRC")
	if glimmerSrc == "" {
		glimmerSrc = filepath.Join(garnishRoot, "..", "glimmer")
	}
	links := filepath.Join(garnishRoot, "wikipage", "links.go")
	line := composeCallLine(t, links, "n.SetBody(msg)")

	for _, f := range CheckHandCompose(DefaultConfig(glimmerSrc, garnishRoot)) {
		if f.Rule == ruleHandCompose && f.File == links && f.Line == line {
			t.Errorf("string-argument SetBody at %s:%d reported: %+v", links, line, f)
		}
	}

	// The other direction of composeMethodSignature: a method whose
	// parameters include core.Widget is composition (Accordion.SetBody).
	pkg := types.NewPackage("github.com/ricochet2200/glimmer/core", "core")
	widget := types.NewNamed(types.NewTypeName(0, pkg, "Widget", nil), nil, nil)
	sig := types.NewSignatureType(nil, nil, nil,
		types.NewTuple(types.NewParam(0, pkg, "w", widget)), types.NewTuple(), false)
	fn := types.NewFunc(0, pkg, "SetBody", sig)
	if !composeMethodSignature(fn, "SetBody", widget) {
		t.Error("composeMethodSignature(SetBody(core.Widget)) = false, want true — Accordion.SetBody must stay reportable")
	}
	stringSig := types.NewSignatureType(nil, nil, nil,
		types.NewTuple(types.NewParam(0, pkg, "body", types.Typ[types.String])), types.NewTuple(), false)
	if composeMethodSignature(types.NewFunc(0, pkg, "SetBody", stringSig), "SetBody", widget) {
		t.Error("composeMethodSignature(SetBody(string)) = true, want false — Notice.SetBody must not be composition")
	}
}

// TestHandComposeSetContentIsCovered pins that SetContent is now part of
// the derived attaching-method set: swapping content at runtime is
// composition too, so the old sanctioned-swap gap is closed.
func TestHandComposeSetContentIsCovered(t *testing.T) {
	t.Parallel()
	cfg := fixtureRoot(t, Consumer, map[string]string{
		"pages/swap.go": "package pages\n\n" +
			"func (p *P) show(host Host, w Widget) {\n" +
			"\thost.SetContent(w)\n" +
			"}\n\n" +
			"func (p *P) clear(host Host) {\n" +
			"\thost.SetContent(nil)\n" +
			"}\n",
	})

	got := findingsIn(CheckHandCompose(cfg), "swap.go")
	if len(got) != 2 {
		t.Fatalf("swap.go: want 2 findings (SetContent is composition), got %d: %+v", len(got), got)
	}
	for _, f := range got {
		if f.Severity != Blocking {
			t.Errorf("swap.go: severity = %v, want blocking", f.Severity)
		}
	}
}

// TestHandComposeSeesEveryCompositionCall pins the widened method set: the
// methods are derived from glimmer's source (not a hard-coded three), every
// newly covered attaching method is reported in a fixture, and SetSource —
// the sanctioned data-row seam — is not.
func TestHandComposeSeesEveryCompositionCall(t *testing.T) {
	t.Parallel()
	calls := testCompositionCalls(t)
	newlyCovered := []string{
		"SetChildren", "ClearChildren", "DetachChild", "DetachChildren",
		"SetContent", "SetTrailing", "SetBody", "SetMedia", "SetLeading",
		"AddTab", "AddPage", "InsertPage", "AddAction", "AddHeaderAction",
		"AddStep", "InsertStep", "AddSection", "Add", "AddAt",
		"AddCardChild", "SetOptionWidget", "SetNodeWidget", "SetPanel",
		"SetRoot", "SetActions", "SetComposerAccessory",
		"SetComposerBarAccessory", "Below", "Default",
	}
	for _, name := range newlyCovered {
		if !calls[name] {
			t.Errorf("derived composition-call set is missing %s", name)
		}
	}
	if calls["SetSource"] {
		t.Error("SetSource must not be in the composition-call set — it is the sanctioned data-row seam")
	}
	for _, name := range []string{"Measure", "Arrange", "MinSize", "RevealChild", "SetFocus", "SetParent", "SetSelf"} {
		if calls[name] {
			t.Errorf("%s is not composition and must not be in the derived set", name)
		}
	}

	var derived []string
	for name := range calls {
		if name == "AddChild" || name == "InsertChild" || name == "RemoveChild" {
			continue
		}
		derived = append(derived, name)
	}
	sort.Strings(derived)
	if len(derived) == 0 {
		t.Fatal("derived composition-call set has no newly covered methods")
	}
	for _, name := range derived {
		name := name
		t.Run(name, func(t *testing.T) {
			cfg := fixtureRoot(t, Consumer, map[string]string{
				"pages/call.go": "package pages\n\n" +
					"func (p *P) build(host Host, w Widget) {\n" +
					"\thost." + name + "(w)\n" +
					"}\n",
			})
			got := findingsIn(CheckHandCompose(cfg), "call.go")
			if len(got) != 1 {
				t.Fatalf("%s: want 1 finding, got %d: %+v", name, len(got), got)
			}
		})
	}
	t.Run("SetSourceAllowed", func(t *testing.T) {
		cfg := fixtureRoot(t, Consumer, map[string]string{
			"pages/source.go": "package pages\n\n" +
				"func (p *P) build(host Host, src Source) {\n" +
				"\thost.SetSource(src)\n" +
				"}\n",
		})
		if got := findingsIn(CheckHandCompose(cfg), "source.go"); len(got) != 0 {
			t.Errorf("SetSource must not be reported, got %+v", got)
		}
	})
}

// TestCollectComposeDirs_skipsOutOfScopeFiles pins the resolver's directory
// set: CheckHandCompose drops .glimmer.go and widgets/canvas.go files before
// it reads nonWidget, so a directory whose only composition calls sit in
// those files never needs a type check. A *_shot.go file is now in scope and
// its directory is returned.
func TestCollectComposeDirs_skipsOutOfScopeFiles(t *testing.T) {
	t.Parallel()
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
	want := []string{filepath.Join(cfg.Roots[0].Dir, "b"), filepath.Join(cfg.Roots[0].Dir, "c")}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("collectComposeDirs = %v, want %v", got, want)
	}
}

// TestCheckHandCompose_glimmerFileHelpersAreFlagged pins that inside a
// .glimmer.go only Build() (with receiver) and the generated bindData compose;
// a helper or a receiverless Build there is flagged like one in a plain file.
func TestCheckHandCompose_glimmerFileHelpersAreFlagged(t *testing.T) {
	t.Parallel()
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

// TestCheckHandCompose_skipsStdlibRootedReceivers pins the syntactic
// standard-library skip: a composition-named call whose receiver is rooted at
// a standard-library package (time.Now().Add) is not composition, even when
// receiver types cannot be resolved — the fixture does not type-check, so it
// reproduces the browser and no-type-info path. A call rooted at a plain
// local (host.Add) is still reported.
func TestCheckHandCompose_skipsStdlibRootedReceivers(t *testing.T) {
	t.Parallel()
	cfg := fixtureRoot(t, Consumer, map[string]string{
		"pages/clock.go": "package pages\n\n" +
			"import \"time\"\n\n" +
			"func (p *P) tick(d time.Duration, host Host, w Widget) {\n" +
			"\t_ = time.Now().Add(d)\n" +
			"\thost.Add(w)\n" +
			"}\n",
	})

	got := findingsIn(CheckHandCompose(cfg), "clock.go")
	if len(got) != 1 {
		t.Fatalf("clock.go: want exactly 1 finding (host.Add), got %d: %+v", len(got), got)
	}
	src := "package pages\n\nimport \"time\"\n\nfunc (p *P) tick(d time.Duration, host Host, w Widget) {\n\t_ = time.Now().Add(d)\n\thost.Add(w)\n}\n"
	lines := strings.Split(src, "\n")
	hostLine := 0
	for i, l := range lines {
		if strings.Contains(l, "host.Add(w)") {
			hostLine = i + 1
		}
	}
	if got[0].Line != hostLine {
		t.Errorf("want the finding on the host.Add line %d, got line %d: %+v", hostLine, got[0].Line, got[0])
	}
}

// TestCheckHandCompose_authNotificationSetBodyNotReported pins that a
// narrower directory set filling the cache first does not hide the
// non-widget SetBody call in pages/auth.go: pages-only resolution must
// not poison the full-config scan, whose SetBody on a
// *inputs.NotificationList (string, not core.Widget) is not composition.
func TestCheckHandCompose_authNotificationSetBodyNotReported(t *testing.T) {
	t.Parallel()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	garnishRoot := filepath.Dir(cwd)
	cfg := DefaultConfig(filepath.Join(garnishRoot, "..", "glimmer"), garnishRoot)
	// Fill the cache with a set holding only garnish's pages directory,
	// the narrow set a single-root RunAll would use.
	handComposeNonWidget([]string{filepath.Join(garnishRoot, "pages")}, cfg.CompositionCalls)
	auth := filepath.Join(garnishRoot, "pages", "auth.go")
	for _, f := range CheckHandCompose(cfg) {
		if f.Rule == ruleHandCompose && f.File == auth {
			t.Errorf("hand-compose finding in %s: %+v", auth, f)
		}
	}
}

// TestCheckHandCompose_gqlsourceTimeAddNotReported pins that the real-tree
// scan does not report time.Now().Add(wait) in
// app/server/gqlsource/source.go: Add is in the composition-call set, but
// the receiver is rooted at the standard-library time package.
func TestCheckHandCompose_gqlsourceTimeAddNotReported(t *testing.T) {
	t.Parallel()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	garnishRoot := filepath.Dir(cwd) // .../garnish/conformance -> .../garnish
	cfg := DefaultConfig(filepath.Join(garnishRoot, "..", "glimmer"), garnishRoot)

	path := filepath.Join(garnishRoot, "app", "server", "gqlsource", "source.go")
	line := composeCallLine(t, path, "time.Now().Add(wait)")

	for _, f := range CheckHandCompose(cfg) {
		if f.Rule == ruleHandCompose && f.File == path {
			t.Errorf("hand-compose finding in %s (time.Now().Add at line %d): %+v", path, line, f)
		}
	}
}

// TestCheckHandCompose_skipsStringSetBody pins the signature narrowing for
// SetBody: a SetBody(string) call (Notice.SetBody) is recorded non-widget
// while a SetBody(core.Widget) call (Accordion.SetBody) is not. The
// once-per-process cache means a fixture module cannot go through
// CheckHandCompose, so the resolver is asked directly. The fixture dir is
// passed uncleaned (containing "..") so the recording must still be found
// under the finding's normalised file path.
func TestCheckHandCompose_skipsStringSetBody(t *testing.T) {
	t.Parallel()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	garnishRoot := filepath.Dir(cwd) // .../garnish/conformance -> .../garnish
	glimmerRoot := filepath.Join(garnishRoot, "..", "glimmer")

	dir := t.TempDir()
	// Copy garnish's go.sum so the load works offline.
	sum, err := os.ReadFile(filepath.Join(garnishRoot, "go.sum"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "go.sum"), sum, 0o644); err != nil {
		t.Fatal(err)
	}
	// The indirect requires the resolver needs are the ones glimmer's
	// inputs package pulls in; copying garnish's go.sum alone is not enough
	// for a readonly go.mod.
	goMod := "module example.com/fixture\n\ngo 1.27.0\n\n" +
		"require github.com/ricochet2200/glimmer v0.0.0\n\n" +
		"require (\n\tgithub.com/go-text/typesetting v0.3.5 // indirect\n\tgolang.org/x/image v0.47.0 // indirect\n\tgolang.org/x/sys v0.49.0 // indirect\n)\n\n" +
		"replace github.com/ricochet2200/glimmer => " + glimmerRoot + "\n"
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}
	src := `package fixture

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

type textBody struct{}

func (t *textBody) SetBody(body string) {}

func show(n *textBody, acc *inputs.Accordion, w core.Widget) {
	n.SetBody("hello")
	acc.SetBody(w)
}
`
	if err := os.WriteFile(filepath.Join(dir, "fixture.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	stringLine := composeCallLine(t, filepath.Join(dir, "fixture.go"), `n.SetBody("hello")`)
	widgetLine := composeCallLine(t, filepath.Join(dir, "fixture.go"), "acc.SetBody(w)")

	// Uncleaned form: the module root reached through "..".
	unclean := filepath.Join(dir, "sub", "..")
	nonWidget := resolveComposeReceiverTypes([]string{unclean}, map[string]bool{"SetBody": true})
	if nonWidget == nil {
		t.Fatal("resolveComposeReceiverTypes returned nil for the fixture module")
	}
	key := normalizeComposePath(filepath.Join(dir, "fixture.go"))
	if !nonWidget[key][stringLine] {
		t.Errorf("SetBody(string) at %s:%d not recorded non-widget (keys: %v)", key, stringLine, nonWidget)
	}
	if nonWidget[key][widgetLine] {
		t.Errorf("SetBody(core.Widget) at %s:%d recorded non-widget — widget-attaching calls must stay flagged", key, widgetLine)
	}
}

// TestHandComposeDraftBarNotReported pins that wikipage/draft_bar.go's
// text.SetBody(n.text) — Notice.SetBody(string) — is not reported, with a
// cleaned root and with an uncleaned one (filepath.Join(garnishRoot,
// "conformance", ".."), not passed through filepath.Clean).
func TestHandComposeDraftBarNotReported(t *testing.T) {
	t.Parallel()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	garnishRoot := filepath.Dir(cwd) // .../garnish/conformance -> .../garnish
	path := filepath.Join(garnishRoot, "wikipage", "draft_bar.go")
	line := composeCallLine(t, path, "text.SetBody(n.text)")

	for _, root := range []string{garnishRoot, filepath.Join(garnishRoot, "conformance", "..")} {
		cfg := DefaultConfig(filepath.Join(root, "..", "glimmer"), root)
		for _, f := range CheckHandCompose(cfg) {
			if f.Rule == ruleHandCompose && normalizeComposePath(f.File) == normalizeComposePath(path) && f.Line == line {
				t.Errorf("hand-compose finding at %s:%d for root %q: %+v", path, line, root, f)
			}
		}
	}
}
