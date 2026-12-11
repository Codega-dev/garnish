//go:build shots

package pages

import (
	"path/filepath"
	"strings"
	"testing"

	"example.com/garnish/conformance/pagecheck"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/scenes"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// A real row's data column, verbatim from the ticket store.
const clippingFinding = `{
  "component": "garnish/pages",
  "line": 0,
  "message": "page clipping at 1000x700: child Stepper_step_2 (0,694 1000x24) escapes parent Stepper (0,0 1000x700) — a fixed region is too small for its content",
  "path": "pages/configure_binding.glimmer.go",
  "repo": "garnish",
  "rule": "clipping",
  "source": "pagecheck"
}`

func TestParseBugShot_ReadsTheProducersFinding(t *testing.T) {
	sh := parseBugShot(clippingFinding)
	if sh.Path != "pages/configure_binding.glimmer.go" || sh.Rule != "clipping" || sh.Source != "pagecheck" {
		t.Fatalf("parsed %+v", sh)
	}
	if w, h := sh.size(); w != 1000 || h != 700 {
		t.Errorf("size = %dx%d, want 1000x700 read back from the message", w, h)
	}
}

// base_ref is what lets a before/after outlive the commit that fixed it. Once
// the fix is committed HEAD holds the fixed bytes, so a comparison against HEAD
// stages the same picture twice and the pair silently disappears — exactly when
// the reader most needs it, reviewing a bug the sweep says is fixed.
func TestBugShot_BeforeRefPrefersTheCommitTheFindingWasSeenAt(t *testing.T) {
	sh := parseBugShot(`{"source":"pagecheck","path":"pages/wiki.glimmer.go","base_ref":"5cb8e58fcb2b40f2f3f5a9f6c1e0d8b7a6543210"}`)
	if sh.BaseRef == "" {
		t.Fatal("base_ref did not survive the round trip through the data column")
	}
	if got := sh.beforeRef(); got != sh.BaseRef {
		t.Errorf("beforeRef = %q, want the recorded ref %q", got, sh.BaseRef)
	}

	// Not a degraded mode: a bug filed before base_ref existed, or a fix still
	// sitting uncommitted, both want HEAD as the "before".
	old := parseBugShot(clippingFinding)
	if got := old.beforeRef(); got != "HEAD" {
		t.Errorf("beforeRef = %q with no base_ref, want HEAD", got)
	}
}

func TestShortRef(t *testing.T) {
	for in, want := range map[string]string{
		"5cb8e58fcb2b40f2f3f5a9f6c1e0d8b7a6543210": "5cb8e58",
		"HEAD": "HEAD",
		"":     "",
	} {
		if got := shortRef(in); got != want {
			t.Errorf("shortRef(%q) = %q, want %q", in, got, want)
		}
	}
}

// The size falls back to the check's own default rather than to something
// arbitrary: that is what the check used when its message didn't say.
func TestBugShot_SizeFallsBackToTheChecksDefault(t *testing.T) {
	sh := parseBugShot(`{"rule":"chip-contrast","message":"a chip is toned like the surface it sits on"}`)
	if w, h := sh.size(); w != pagecheck.DefaultPageW || h != pagecheck.DefaultPageH {
		t.Errorf("size = %dx%d, want the check default %dx%d", w, h, pagecheck.DefaultPageW, pagecheck.DefaultPageH)
	}
}

// The trap this guards: a source-text rule can name a .glimmer.go file, and
// staging the page next to it would show a picture with nothing wrong in it.
func TestBugShot_OnlyAMeasuredFindingStagesAPage(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		want       bool
	}{
		{"pagecheck finding about a page", `{"source":"pagecheck","path":"pages/wiki.glimmer.go"}`, true},
		{"source rule that happens to name a page", `{"source":"conformance","path":"pages/wiki.glimmer.go"}`, false},
		{"pagecheck finding about a non-page file", `{"source":"pagecheck","path":"widgets/colorramp.go"}`, false},
		{"nothing at all", `{}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := parseBugShot(tc.body).isPageFinding(); got != tc.want {
				t.Errorf("isPageFinding = %v, want %v", got, tc.want)
			}
		})
	}
}

// The audit lists every shot a widget has, and a scene may have been renamed
// since the ticket was filed; the first RESOLVABLE one is what can be staged.
func TestBugShot_SceneSkipsNamesTheRegistryNoLongerKnows(t *testing.T) {
	sh := parseBugShot(`{"shots":["no-such-scene-xyz","checkbox"]}`)
	sc, ok := sh.scene()
	if !ok {
		t.Fatal("no scene resolved — expected the known one after the unknown")
	}
	if sc.Name != "checkbox" {
		t.Errorf("scene = %q, want checkbox", sc.Name)
	}
	if sc.W <= 0 || sc.H <= 0 {
		t.Errorf("scene %q has no canvas size (%dx%d) — nothing to reproduce at", sc.Name, sc.W, sc.H)
	}
}

func findStage(w core.Widget) *inputs.Stage {
	if s, ok := w.(*inputs.Stage); ok {
		return s
	}
	for _, c := range w.Children() {
		if s := findStage(c); s != nil {
			return s
		}
	}
	return nil
}

// A widget finding is staged AT THE SCENE'S OWN SIZE. Handing the widget the
// detail column's width instead is why a size-dependent defect used to vanish
// in the preview while the ticket insisted it was there.
func TestBugShotContent_StagesAWidgetAtItsSceneSize(t *testing.T) {
	prev := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prev) })

	sh := parseBugShot(`{"source":"widget-audit","rule":"clipping","shots":["checkbox"]}`)
	sc, ok := sh.scene()
	if !ok {
		t.Skip("the checkbox scene is not registered in this build")
	}
	stage := findStage(bugShotContent(sh, "t1", nil, true))
	if stage == nil {
		t.Fatal("a widget finding with a known scene produced no stage")
	}
	stage.Layout(render.Rect{W: sc.W, H: sc.H})
	if b := stage.Content().Bounds(); b.W != sc.W || b.H != sc.H {
		t.Errorf("staged at %dx%d, want the scene's own %dx%d", b.W, b.H, sc.W, sc.H)
	}
}

// A finding about source text with no file to open has nothing to stage, so
// this panel must not reprint the ticket body: rule, path and message are all
// already above it, and a second copy costs the reader a pass to discover the
// panel added nothing. It says why there is no picture, and — when the
// producer supplied one — the remedy.
func TestBugShotContent_SaysWhyThereIsNoPictureRatherThanRepeatingTheBody(t *testing.T) {
	prev := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prev) })

	sh := parseBugShot(`{"source":"conformance","rule":"raw-color","repo":"glimmer","path":"pages/wiki.glimmer.go","line":42,` +
		`"message":"color.RGBA literal in a page file","caption":"Pull the colour from theme.Active().Tokens."}`)
	got := bugShotContent(sh, "t2", nil, true)
	if s := findStage(got); s != nil {
		t.Fatal("a source-text finding was staged as a picture")
	}
	if !hasText(got, "Pull the colour from") {
		t.Error("the panel dropped the remedy, which is the only thing here the body does not already say")
	}
	if !hasText(got, "not about anything that gets painted") {
		t.Error("the panel does not say why there is no picture")
	}
	for _, dup := range []string{"color.RGBA literal in a page file", "pages/wiki.glimmer.go:42", "Rule: raw-color"} {
		if hasText(got, dup) {
			t.Errorf("the panel reprints %q, which the ticket body already carries", dup)
		}
	}
}

// A source-text finding with a real file and line stages the flagged lines —
// numbered, the flagged line marked — instead of the "nothing to show" note.
// The path names a garnish widget with no scene; the file is still there to
// read, and the lines are what the ticket is about.
func TestBugShotContent_StagesTheFlaggedLines(t *testing.T) {
	prev := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prev) })

	if _, ok := bugCodeRoot("garnish"); !ok {
		t.Skip("no garnish checkout reachable from here")
	}
	sh := parseBugShot(`{"source":"conformance","rule":"hand-drawing","repo":"garnish","path":"widgets/colorramp.go","line":644}`)
	got := bugShotContent(sh, "t3", nil, true)
	if core.FindByID(got, "bug-code-t3") == nil {
		t.Fatal("a finding with a file and line staged no code excerpt")
	}
	if !hasText(got, "widgets/colorramp.go:644") {
		t.Error("the excerpt does not name the file and line it shows")
	}
	if hasText(got, "No staged state exists for this widget") {
		t.Error("the excerpt face still carries the nothing-to-show note")
	}
	if full, note := bugShotFullSize(sh, "t3-full"); full == nil || note != "" {
		t.Errorf("the full-size dialog staged nothing: %q", note)
	}
}

// The excerpt is cut from the file, not retyped: the flagged line is marked,
// its neighbours are numbered, and a line past the end stages nothing rather
// than an empty box.
func TestFormatExcerpt_NumbersAndMarksTheFlaggedLine(t *testing.T) {
	src := []byte("line one\n\tline two\nline three\nline four\nline five\n")
	got, ok := formatExcerpt(src, 3, 1)
	if !ok {
		t.Fatal("a line in the file staged nothing")
	}
	for _, want := range []string{"→ 3 | line three", "2 |     line two", "4 | line four"} {
		if !strings.Contains(got, want) {
			t.Errorf("excerpt lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "line one") || strings.Contains(got, "line five") {
		t.Errorf("the excerpt kept lines outside its context:\n%s", got)
	}
	if _, ok := formatExcerpt(src, 99, 1); ok {
		t.Error("a line past the file's end staged an excerpt")
	}
	if _, ok := formatExcerpt(src, 0, 1); ok {
		t.Error("line zero staged an excerpt")
	}
}

// The generic evidence contract: data.page stages a live page for ticket
// kinds without a pagecheck measurement, while a bare data.path from a
// source-text rule never does — staging that page would show a picture with
// nothing wrong in it.
func TestBugShot_GenericPageContract(t *testing.T) {
	if got := parseBugShot(`{"page":"pages/wiki.glimmer.go"}`).isGenericPageFinding(); !got {
		t.Error("data.page pointing at a .glimmer.go file stages no page")
	}
	if got := parseBugShot(`{"source":"conformance","path":"pages/wiki.glimmer.go"}`).isGenericPageFinding(); got {
		t.Error("a source-text path without data.page stages a page it should not")
	}
	if got := parseBugShot(`{"source":"pagecheck","path":"pages/wiki.glimmer.go"}`).isGenericPageFinding(); got {
		t.Error("a pagecheck finding takes the measured pair, not the generic face")
	}
	if got := parseBugShot(`{"page":"pages/wiki.glimmer.go"}`).genericPagePath(); got != "pages/wiki.glimmer.go" {
		t.Errorf("generic page path = %q, want the pointed-at page", got)
	}
}

// A legacy pagecheck ticket carries its page only in glimmer_file (filePath
// was empty before 2026-09-09). It must still read as a measured page finding
// with a before/after pair, not fall through to the facts face.
func TestBugShot_LegacyGlimmerFileStagesAsPageFinding(t *testing.T) {
	sh := parseBugShot(`{"source":"pagecheck","rule":"clipping","repo":"garnish",` +
		`"message":"page clipping at 1000x700: child review-images escapes parent review-card",` +
		`"glimmer_file":"widgets/bug.glimmer.go"}`)
	if sh.Path != "widgets/bug.glimmer.go" {
		t.Fatalf("Path = %q, want the glimmer_file fallback", sh.Path)
	}
	if !sh.isPageFinding() {
		t.Fatal("a legacy pagecheck ticket with only glimmer_file is not read as a page finding — it stages no picture")
	}
}

// A page embedding a project widget (pages/designer.glimmer.go calls
// cards.NewTicketChatPanel) must still stage: the producer parses it with
// project widgets registered, so the consumer must too. A bare catalog fails
// it with "no catalog entry registered for constructor NewTicketChatPanel"
// and the ticket shows a read error instead of its before/after.
func TestStagePage_ResolvesProjectWidgetsLikeTheProducer(t *testing.T) {
	prev := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prev) })

	root, ok := bugCodeRoot("garnish")
	if !ok {
		t.Skip("no garnish checkout reachable from here")
	}
	abs := filepath.Join(root, filepath.FromSlash("pages/designer.glimmer.go"))
	sh := parseBugShot(`{"source":"pagecheck","rule":"clipping","repo":"garnish",` +
		`"path":"pages/designer.glimmer.go",` +
		`"message":"page clipping at 1000x700: child Chat1 escapes its parent"}`)
	stage, note := stagePage(abs, "pages/designer.glimmer.go", 1000, 700, sh, "proj")
	if stage == nil {
		t.Fatalf("staging pages/designer.glimmer.go failed: %s", note)
	}
	if strings.Contains(note, "no catalog entry") {
		t.Fatalf("staged with a catalog error: %s", note)
	}
}

// An explicit data.widget hint resolves through the scene registry first,
// so task and test tickets name their subject without a shots list.
func TestBugShot_WidgetHintResolvesThroughScenes(t *testing.T) {
	sh := parseBugShot(`{"widget":"checkbox","shots":["no-such-scene-xyz"]}`)
	if _, ok := sh.scene(); !ok {
		t.Skip("the checkbox scene is not registered in this build")
	}
}

// The audit names ComboBox's editable variant "autocomplete-*", which has no
// scene of its own; the alias pass stages the matching "combobox-*" state
// instead of falling through to the facts face. Exact names still win —
// this only fires where nothing resolved above.
func TestBugShot_SceneFallsBackThroughShotAliases(t *testing.T) {
	if _, ok := scenes.Lookup("combobox-disabled"); !ok {
		t.Skip("no combobox scene registered in this build")
	}
	sh := parseBugShot(`{"shots":["autocomplete-disabled"]}`)
	sc, ok := sh.scene()
	if !ok {
		t.Fatal("an autocomplete shot staged nothing — expected the combobox alias")
	}
	if sc.Name != "combobox-disabled" {
		t.Errorf("scene = %q, want combobox-disabled", sc.Name)
	}
	// Unknown prefixes never alias: garbage stays garbage.
	if got := aliasShotName("no-such-thing-closed"); got != "" {
		t.Errorf("aliasShotName(%q) = %q, want empty", "no-such-thing-closed", got)
	}
	if got := aliasShotName("plainname"); got != "" {
		t.Errorf("aliasShotName without a dash = %q, want empty", got)
	}
}

// The caption names the remedy whoever recorded it: the producer's caption
// first, its assessment where no caption was written, and only then the
// check's own explanation.
func TestBugShotCaption_PrefersCaptionThenAssessment(t *testing.T) {
	prev := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prev) })

	if got := bugShotCaption(parseBugShot(`{"rule":"x","caption":"Do this.","assessment_why":"Because."}`), "code"); !hasText(got, "Do this.") {
		t.Error("an explicit caption lost to the assessment")
	}
	if got := bugShotCaption(parseBugShot(`{"rule":"x","assessment_why":"No widget covers it."}`), "code"); !hasText(got, "No widget covers it.") {
		t.Error("the assessment did not read as the remedy")
	}
}

// The window hugs the stage: a small scene gets a small window, and the
// stage keeps its canvas width instead of stretching to the viewport (which
// washed the whole remainder in the error tint). A stage taller than the cap
// still gets the capped scrolling window.
func TestBugShotWindow_HugsSmallStagesAndCapsTallOnes(t *testing.T) {
	prev := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prev) })

	sh := parseBugShot(`{"source":"widget-audit","rule":"chip-contrast","shots":["checkbox"]}`)
	sc, ok := sh.scene()
	if !ok {
		t.Skip("the checkbox scene is not registered in this build")
	}
	stage := stageScene(sc, sh, "hug")
	if stage == nil {
		t.Fatal("no stage built for a known scene")
	}
	natural := stage.Measure(render.Constraints{})
	if natural.W <= 0 || natural.H <= 0 {
		t.Fatalf("stage natural size = %+v, want the canvas", natural)
	}

	const wide = 1400
	box := bugShotScroller("hug", stage)
	// Laid out the way a parent lays it out: measured first, arranged at the
	// measured size.
	sz := box.Measure(render.Constraints{MaxW: wide})
	box.Layout(render.Rect{X: 0, Y: 0, W: wide, H: sz.H})
	if got := box.Bounds().H; got != natural.H {
		t.Errorf("window height = %d for a %dpx stage — it takes space it does not use", got, natural.H)
	}
	var stageW int
	var walk func(w core.Widget)
	walk = func(w core.Widget) {
		if s, ok := w.(*inputs.Stage); ok {
			stageW = s.Bounds().W
			return
		}
		for _, c := range w.Children() {
			walk(c)
		}
	}
	walk(box)
	// The holder pins the stage to its canvas size; the scrolling fallback
	// would lay it out at the full viewport width, washing the remainder.
	if stageW != natural.W {
		t.Errorf("stage laid out %dpx wide for a %dpx canvas", stageW, natural.W)
	}

	tall := bugShotStageWindow("hug-cap", stage, 1)
	capped := tall.Measure(render.Constraints{MaxW: wide})
	tall.Layout(render.Rect{X: 0, Y: 0, W: wide, H: capped.H})
	if want := theme.Active().Tokens.Space(1); tall.Bounds().H != want {
		t.Errorf("capped window height = %d, want the %dpx cap", tall.Bounds().H, want)
	}
}
func TestBugShotContent_OffersFullSizeOnlyWhenSomethingIsStaged(t *testing.T) {
	prev := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prev) })

	staged := parseBugShot(`{"source":"widget-audit","rule":"chip-contrast","shots":["checkbox"]}`)
	if _, ok := staged.scene(); !ok {
		t.Skip("the checkbox scene is not registered in this build")
	}
	if core.FindByID(bugShotContent(staged, "e1", nil, true), "bug-shot-open-e1") == nil {
		t.Error("a staged finding offers no way to see it at full size")
	}

	code := parseBugShot(`{"source":"conformance","rule":"hand-drawing","repo":"garnish","path":"widgets/colorramp.go","line":644}`)
	if _, ok := bugCodeRoot("garnish"); !ok {
		t.Skip("no garnish checkout reachable from here")
	}
	if core.FindByID(bugShotContent(code, "e3", nil, true), "bug-shot-open-e3") == nil {
		t.Error("a staged excerpt offers no way to see it at full size")
	}

	factsOnly := parseBugShot(`{"source":"conformance","rule":"raw-color","path":"no/such/file.go","line":9,"message":"literal"}`)
	if core.FindByID(bugShotContent(factsOnly, "e2", nil, true), "bug-shot-open-e2") != nil {
		t.Error("a finding with nothing staged still offers to open it full size")
	}
}

func hasText(w core.Widget, want string) bool {
	if l, ok := w.(*inputs.Label); ok && strings.Contains(l.Text, want) {
		return true
	}
	for _, c := range w.Children() {
		if hasText(c, want) {
			return true
		}
	}
	return false
}

// A mark moves the eye; it does not carry the name. The ids these findings use
// are long — "canvas-page-side-tabs_tab_Variants" — and a filled label chip
// carrying one is painted over the very widget the mark points at. The body
// names it, in horizontal selectable text that covers nothing.
func TestMarkSubject_OutlinesWithoutLabellingOverTheEvidence(t *testing.T) {
	prev := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prev) })

	root := inputs.NewContainer("root")
	child := inputs.NewLabel("a-very-long-widget-identifier", "x")
	root.AddChild(child)
	root.SetBounds(render.Rect{W: 200, H: 100})
	child.SetBounds(render.Rect{X: 180, Y: 0, W: 60, H: 20})

	stage := inputs.NewStage("mark-test")
	markSubject(stage, root, "a-very-long-widget-identifier",
		map[string]render.Rect{"a-very-long-widget-identifier": {W: 200, H: 100}}, render.Rect{W: 200, H: 100})

	var targets int
	for _, m := range stage.Marks() {
		if m.Kind != inputs.MarkTarget {
			continue
		}
		targets++
		if m.Label != "" {
			t.Errorf("the target mark carries the label %q, which paints over what it points at", m.Label)
		}
	}
	if targets == 0 {
		t.Error("nothing was outlined, so the picture points at nothing")
	}
}
