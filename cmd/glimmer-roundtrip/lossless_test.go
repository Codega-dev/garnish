package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/models/gowrite"
)

// tertiaryPage carries a setter the writer cannot write: an unknown colour
// token. It compiles and renders, the parse records no drop for it, and a
// rewrite cannot keep the line — the designer refuses the save
// (gowrite.InvalidValues) — so -w must refuse and --explain must list it.
const tertiaryPage = `package pages

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

func (t *T) Build() {
	t.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	x := inputs.NewLabel("x", "hi")
	x.TextColor = theme.ColorValue{Token: "Tertiary"}
	t.AddChild(x)
}
`

// plainDriftPage is a lossless drift: the import block is not goimports-clean,
// so the file differs from the re-emit, but every Build statement and data
// declaration survives a rewrite.
const plainDriftPage = `package pages

import (
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

func (thing *Thing) Build() {
	thing.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	Button1 := inputs.NewButton("Button1", "Go")
	thing.AddChild(Button1)
}
`

// captureStdout runs f with os.Stdout redirected to a pipe and returns what f
// printed. check and explainFile report on stdout, so tests asserting on the
// refusal or explain text read it back through here.
func captureStdout(t *testing.T, f func()) string {
	t.Helper()
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	defer func() { os.Stdout = old }()
	f()
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	os.Stdout = old
	out, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

// TestWriteRefusesWhenAStatementWouldBeLost pins the -w guard: the Tertiary
// fixture must not be rewritten, the file on disk must be byte-identical
// afterwards, and the refusal must name the statement -w would have deleted.
func TestWriteRefusesWhenAStatementWouldBeLost(t *testing.T) {
	dir := pagesDir(t)
	reg := newRegistry()
	path := writeFixture(t, dir, "tertiary.glimmer.go", tertiaryPage)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	var runErr error
	out := captureStdout(t, func() {
		runErr = check(path, reg, true, false)
	})
	if !errors.Is(runErr, errLoss) {
		t.Fatalf("check -w on a lossy file must return errLoss, got %v", runErr)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("-w rewrote a file whose rewrite loses content — the file must be left byte-identical")
	}
	if !strings.Contains(out, "REFUSED "+path) {
		t.Errorf("refusal must print 'REFUSED <path>', got:\n%s", out)
	}
	if !strings.Contains(out, "TextColor") {
		t.Errorf("refusal must name the statement -w would delete, got:\n%s", out)
	}
}

// TestWriteStillRewritesAPlainDrift pins the other half of the guard: a drift
// that loses nothing is rewritten exactly as before and returns nil.
func TestWriteStillRewritesAPlainDrift(t *testing.T) {
	dir := pagesDir(t)
	reg := newRegistry()
	path := writeFixture(t, dir, "thing.glimmer.go", plainDriftPage)

	if err := check(path, reg, false, true); !errors.Is(err, errDrift) {
		t.Fatalf("the fixture must drift without -w (got %v) or it proves nothing", err)
	}

	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := check(path, reg, true, true); err != nil {
		t.Fatalf("a lossless drift must still be rewritten, got %v", err)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(before, after) {
		t.Fatal("-w reported success but did not change the file — the fixture no longer drifts")
	}
	if err := check(path, reg, false, true); err != nil {
		t.Errorf("a rewritten file must round-trip cleanly, got %v", err)
	}
}

// TestExplainReportsRewriteLoss pins the --explain companion: the Tertiary
// fixture (no parse drops for the unknown token) still reports what -w would
// delete.
func TestExplainReportsRewriteLoss(t *testing.T) {
	dir := pagesDir(t)
	reg := newRegistry()
	path := writeFixture(t, dir, "tertiary.glimmer.go", tertiaryPage)

	var runErr error
	out := captureStdout(t, func() {
		runErr = explainFile(path, reg)
	})
	if runErr != nil {
		t.Fatalf("explainFile: %v", runErr)
	}
	if !strings.Contains(out, "rewrite would lose: 1 item(s)") {
		t.Errorf("explain must report 'rewrite would lose: 1 item(s)', got:\n%s", out)
	}
}

// TestLosslessAgreesWithTheGate walks every .glimmer.go in garnish and checks
// that losses and gateCheck agree: len(losses)==0 exactly when gateCheck
// reports no lost content. Files goread refuses (or that fail to re-emit) are
// skipped — there is no canonical form to compare them against.
func TestLosslessAgreesWithTheGate(t *testing.T) {
	if testing.Short() {
		t.Skip("TestLosslessAgreesWithTheGate walks every .glimmer.go in garnish and is full-tier only")
	}
	garnishRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	glimmerDir = glimmerModuleDir(t)
	reg := newRegistry()

	for _, path := range walkGlimmerFiles(t, garnishRoot) {
		rel, _ := filepath.Rel(garnishRoot, path)
		problems, skipped := gateCheck(path, reg)
		if skipped != "" {
			continue
		}
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		doc, err := goread.ParseSource(path, src, reg)
		if err != nil {
			continue
		}
		canonical, err := gowrite.Build(path, doc, reg, gowrite.PackageNameFor(path))
		if err != nil {
			continue
		}
		lost, err := losses(path, src, canonical)
		if err != nil {
			t.Errorf("%s: losses: %v", rel, err)
			continue
		}
		hasLoss := false
		for _, p := range problems {
			if strings.Contains(p, "lost") || strings.Contains(p, "comment is missing") {
				hasLoss = true
				break
			}
		}
		if hasLoss != (len(lost) > 0) {
			t.Errorf("%s: gateCheck lost=%v (%v) but losses=%v", rel, hasLoss, problems, lost)
		}
	}
}

// saveLosses writes src as a pages fixture, runs a designer save over it
// (goread, then gowrite) and returns what losses reports for the rewrite,
// plus the re-emitted source.
func saveLosses(t *testing.T, src string) ([]string, string) {
	t.Helper()
	path := writeFixture(t, pagesDir(t), "p.glimmer.go", src)
	reg := newRegistry()
	doc, err := goread.ParseSource(path, []byte(src), reg)
	if err != nil {
		t.Fatalf("ParseSource: %v", err)
	}
	out, err := gowrite.Build(path, doc, reg, gowrite.PackageNameFor(path))
	if err != nil {
		t.Fatalf("re-emit: %v", err)
	}
	lost, err := losses(path, []byte(src), out)
	if err != nil {
		t.Fatalf("losses: %v", err)
	}
	return lost, string(out)
}

// pageWith wraps Build statements in a pages file whose receiver is P.
func pageWith(stmts string) string {
	return `package pages

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

var _ = catalog.ApplyVariant

func (p *P) Build() {
	p.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
` + stmts + `}
`
}

// restatedCases are the refscreen restatement classes: a constructor argument
// restated by a setter or field line. restated is the line, with RESTATED for
// the value; ctorValue is the constructor's value, which the restatement
// repeats (or, in TestChangedRestatementIsLost, replaces with changedValue).
var restatedCases = []struct {
	name, stmts, restatement, ctorValue, changedValue string
}{
	{"ComboBox SetOptions (hrprofile)", `	year := inputs.NewComboBox("year", []string{"2026", "2025"})
	year.SetOptions(RESTATED)
	p.AddChild(year)
`, "year.SetOptions(", `[]string{"2026", "2025"}`, `[]string{"2024"}`},
	{"Accordion Title (crm_record)", `	guidance := inputs.NewAccordion("guidance", "Guidance for success")
	guidance.Title = RESTATED
	p.AddChild(guidance)
`, "guidance.Title =", `"Guidance for success"`, `"Guidance"`},
	{"Checkbox Options (crm_record)", `	private := inputs.NewCheckbox("private", []string{"Private"})
	private.Options = RESTATED
	p.AddChild(private)
`, "private.Options =", `[]string{"Private"}`, `[]string{"Public"}`},
	{"Ring RadioButton Options (org_settings)", `	ring := inputs.NewRadioButton("ring", []string{"Email", "SMS"})
	catalog.ApplyVariant(ring, "RadioButton", "Ring")
	ring.Options = RESTATED
	p.AddChild(ring)
`, "ring.Options =", `[]string{"Email", "SMS"}`, `[]string{"Email"}`},
}

// TestRestatedCtorArgIsKept pins the constructor-argument, setter-spelling and
// restatement folds: a constructor argument restated by a field or setter line
// is one value, which the save writes once, as the argument, and the gate
// counts as kept. restatedCtorArgsFixture, carrying all the classes at once,
// passes gateCheck too, and its re-emit still drops every restatement (or the
// fixture would no longer exercise the folds).
func TestRestatedCtorArgIsKept(t *testing.T) {
	for _, tc := range restatedCases {
		t.Run(tc.name, func(t *testing.T) {
			src := pageWith(strings.Replace(tc.stmts, "RESTATED", tc.ctorValue, 1))
			lost, out := saveLosses(t, src)
			if len(lost) != 0 {
				t.Errorf("a restated constructor argument must count as kept, got %q\nre-emit:\n%s", lost, out)
			}
			if strings.Contains(out, tc.restatement) {
				t.Errorf("the save writes the restatement %q again, so this case no longer pins the fold:\n%s", tc.restatement, out)
			}
		})
	}
	reg := newRegistry()
	problems, skipped := gateCheck(restatedCtorArgsFixture, reg)
	if skipped != "" || len(problems) != 0 {
		t.Errorf("the restated fixture must pass the gate, got skipped=%q problems=%q", skipped, problems)
	}
	src, err := os.ReadFile(restatedCtorArgsFixture)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := goread.ParseSource(restatedCtorArgsFixture, src, reg)
	if err != nil {
		t.Fatalf("ParseSource: %v", err)
	}
	out, err := gowrite.Build(restatedCtorArgsFixture, doc, reg, gowrite.PackageNameFor(restatedCtorArgsFixture))
	if err != nil {
		t.Fatalf("re-emit: %v", err)
	}
	for _, restatement := range []string{
		`year.SetOptions(`,
		`guidance.Title =`,
		`private.Options =`,
		`ring.Options =`,
	} {
		if bytes.Contains(out, []byte(restatement)) {
			t.Errorf("the save writes the restatement %q again, so the fixture no longer pins the fold:\n%s", restatement, out)
		}
	}
}

// restatedCtorArgsFixture carries every restatement class in one tracked file,
// which TestDesignerSaveLosesNothing walks like any other .glimmer.go. A save
// writes each restated value once, so the file is a lossless fixed point but
// never byte-identical to its re-emit.
const restatedCtorArgsFixture = "testdata/lossless/restated_ctor_args.glimmer.go"

// TestChangedRestatementIsLost guards the restatement fold: a line that
// assigns a different value than the constructor's is not a restatement. The
// later value wins in the document, so the re-emit carries it as the argument
// and the constructor's first value is the one lost line.
func TestChangedRestatementIsLost(t *testing.T) {
	for _, tc := range restatedCases {
		t.Run(tc.name, func(t *testing.T) {
			src := pageWith(strings.Replace(tc.stmts, "RESTATED", tc.changedValue, 1))
			lost, out := saveLosses(t, src)
			if len(lost) != 1 {
				t.Fatalf("want exactly one lost line (the constructor's value), got %q\nre-emit:\n%s", lost, out)
			}
			if !strings.Contains(lost[0], strings.ReplaceAll(tc.ctorValue, " ", "")) {
				t.Errorf("the lost line must carry the constructor's value %s, got %q", tc.ctorValue, lost[0])
			}
		})
	}
}

// TestSetCheckedAliasIsKept pins the Checkbox alias: SetChecked(true) is kept
// by a save, and it is the same fact as the writer's Selected spelling;
// SetChecked(false) is the default and folds away.
func TestSetCheckedAliasIsKept(t *testing.T) {
	const ctor = "\tagree := inputs.NewCheckbox(\"agree\", []string{\"Agree\"})\n"
	const add = "\tp.AddChild(agree)\n"
	if lost, out := saveLosses(t, pageWith(ctor+"\tagree.SetChecked(true)\n"+add)); len(lost) != 0 {
		t.Errorf("a save must keep SetChecked(true), got %q\nre-emit:\n%s", lost, out)
	}
	path := filepath.Join(t.TempDir(), "p.glimmer.go")
	for _, tc := range []struct {
		name, original, reEmit string
		lost                   int
	}{
		{"Selected spelling", "\tagree.SetChecked(true)\n", "\tagree.Selected = map[int]bool{0: true}\n", 0},
		{"SetChecked(false) is zero", "\tagree.SetChecked(false)\n", "", 0},
		{"a dropped SetChecked(true)", "\tagree.SetChecked(true)\n", "", 1},
	} {
		lost, err := losses(path, []byte(pageWith(ctor+tc.original+add)), []byte(pageWith(ctor+tc.reEmit+add)))
		if err != nil {
			t.Fatal(err)
		}
		if len(lost) != tc.lost {
			t.Errorf("%s: want %d lost line(s), got %q", tc.name, tc.lost, lost)
		}
	}
}

// TestRepeatedCallIsNotFolded pins that only plain field assignments count
// once when repeated: two identical AddChild calls are two children, so a
// re-emit carrying one loses one, while a field assigned the same value twice
// is one fact.
func TestRepeatedCallIsNotFolded(t *testing.T) {
	path := filepath.Join(t.TempDir(), "p.glimmer.go")
	const lbl = "\tlbl := inputs.NewLabel(\"lbl\", \"y\")\n"
	lost, err := losses(path,
		[]byte(pageWith(lbl+"\tp.AddChild(lbl)\n\tp.AddChild(lbl)\n")),
		[]byte(pageWith(lbl+"\tp.AddChild(lbl)\n")))
	if err != nil {
		t.Fatal(err)
	}
	if len(lost) != 1 || !strings.Contains(lost[0], "AddChild") {
		t.Errorf("a repeated call the re-emit carries once must be reported lost, got %q", lost)
	}
	lost, err = losses(path,
		[]byte(pageWith(lbl+"\tlbl.Href = \"/x\"\n\tlbl.Href = \"/x\"\n\tp.AddChild(lbl)\n")),
		[]byte(pageWith(lbl+"\tlbl.Href = \"/x\"\n\tp.AddChild(lbl)\n")))
	if err != nil {
		t.Fatal(err)
	}
	if len(lost) != 0 {
		t.Errorf("a field assigned the same value twice is one fact, got %q", lost)
	}
}

// digestSegmented is the org_settings digest shape: a Segmented RadioButton
// whose Options assign restates its constructor's options.
const digestSegmented = `	digest := inputs.NewRadioButton("settings-digest-seg", []string{"Daily", "Weekly", "Never"})
	catalog.ApplyVariant(digest, "RadioButton", "Segmented")
	digest.Options = []string{"Daily", "Weekly", "Never"}
	digest.SelectedIndex = 1
	p.AddChild(digest)
`

// toggleSegmented is a NewToggleButtonGroup carrying every mapped field.
const toggleSegmented = `	dir := inputs.NewToggleButtonGroup("dir", nil)
	dir.Options = []string{"Vertical", "Horizontal"}
	dir.SelectedIndex = 1
	dir.Size = inputs.SelectableSizeSmall
	dir.Orientation = inputs.SelectableOrientationVertical
	p.AddChild(dir)
`

// TestMigratedSegmentedIsKept pins the retired-segmented fold: a save rewrites
// a retired segmented control as a Segmented ButtonGroup, and the gate counts
// it kept when its content is: the members, the selection, the size and the
// orientation. The in-package case spells the constants bare, with a
// receiver-prefixed id, as glimmer's own files did.
func TestMigratedSegmentedIsKept(t *testing.T) {
	reg := newRegistry()
	for name, src := range map[string]string{
		"org_settings digest": pageWith(digestSegmented),
		"toggle":              pageWith(toggleSegmented),
	} {
		path := writeFixture(t, pagesDir(t), "seg.glimmer.go", src)
		problems, skipped := gateCheck(path, reg)
		if skipped != "" || len(problems) != 0 {
			t.Errorf("%s: a migrated segmented control must pass the gate, got skipped=%q problems=%q", name, skipped, problems)
		}
	}
	dir := filepath.Join(t.TempDir(), "inputs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	inPkg := `package inputs

import (
	"github.com/ricochet2200/glimmer/layout"
)

func (g *G) Build() {
	g.SetLayout(layout.NewVerticalLayout(0))
	dir := NewToggleButtonGroup(g.ID()+"_dir", nil)
	dir.Options = []string{"Vertical", "Horizontal"}
	dir.Size = SelectableSizeSmall
	dir.Orientation = SelectableOrientationVertical
	g.AddChild(dir)
}
`
	path := writeFixture(t, dir, "g.glimmer.go", inPkg)
	if problems, skipped := gateCheck(path, reg); skipped != "" || len(problems) != 0 {
		t.Errorf("in-package toggle: a migrated segmented control must pass the gate, got skipped=%q problems=%q", skipped, problems)
	}
}

// TestMigratedSegmentedDoubledMembersAreCaught pins that the fold compares a
// migrated control's member list, not just each member's presence: a re-emit
// that doubles the three digest options is a loss, while the same re-emit
// with the three members is not.
func TestMigratedSegmentedDoubledMembersAreCaught(t *testing.T) {
	path := filepath.Join(t.TempDir(), "p.glimmer.go")
	reEmit := func(labels ...string) []byte {
		var b strings.Builder
		b.WriteString("\tdigest := inputs.NewButtonGroup(\"settings-digest-seg\", 0)\n")
		b.WriteString("\tcatalog.ApplyVariant(digest, \"ButtonGroup\", \"Segmented\")\n")
		for i, l := range labels {
			fmt.Fprintf(&b, "\tdigest.AddButton(\"digest_btn_%d\", %q)\n", i, l)
		}
		b.WriteString("\tdigest.SetActive(1)\n\tp.AddChild(digest)\n")
		return []byte(pageWith(b.String()))
	}
	original := []byte(pageWith(digestSegmented))
	lost, err := losses(path, original, reEmit("Daily", "Weekly", "Never"))
	if err != nil {
		t.Fatal(err)
	}
	if len(lost) != 0 {
		t.Fatalf("the three-member re-emit must count as kept, got %q", lost)
	}
	lost, err = losses(path, original, reEmit("Daily", "Weekly", "Never", "Daily", "Weekly", "Never"))
	if err != nil {
		t.Fatal(err)
	}
	if len(lost) == 0 {
		t.Fatal("a re-emit that doubles the members must be reported")
	}
}

// TestMigratedSegmentedUnmappedLineIsLost pins the other half of the fold: a
// line of a retired segmented widget the mapping does not cover stays as it
// was, so the gate reports it lost (the reader reports it as a drop).
func TestMigratedSegmentedUnmappedLineIsLost(t *testing.T) {
	src := pageWith(strings.Replace(toggleSegmented, "\tp.AddChild(dir)\n",
		"\tdir.Color = inputs.WidgetColorError\n\tp.AddChild(dir)\n", 1))
	path := writeFixture(t, pagesDir(t), "seg.glimmer.go", src)
	problems, skipped := gateCheck(path, newRegistry())
	if skipped != "" {
		t.Fatalf("goread refuses the fixture: %s", skipped)
	}
	if len(problems) != 1 || !strings.Contains(problems[0], "Color=inputs.WidgetColorError") {
		t.Errorf("want the Color line as the one lost statement, got %q", problems)
	}
}

// TestNamedValueIsKept pins the values written by name: a token colour call
// and an icon constant are the same fact as the literals the writer writes;
// another value, or a name glimmer does not declare, is still a loss.
func TestNamedValueIsKept(t *testing.T) {
	path := filepath.Join(t.TempDir(), "p.glimmer.go")
	const label = "\tx := inputs.NewLabel(\"x\", \"\")\n"
	const button = "\tx := inputs.NewButton(\"x\", \"\")\n"
	const add = "\tp.AddChild(x)\n"
	for _, tc := range []struct {
		name, ctor, original, reEmit string
		lost                         int
	}{
		{"token colour", label, "\tx.TextColor = theme.TokenColor(theme.ColorError)\n", "\tx.TextColor = theme.ColorValue{Token: \"Error\"}\n", 0},
		{"another token", label, "\tx.TextColor = theme.TokenColor(theme.ColorError)\n", "\tx.TextColor = theme.ColorValue{Token: \"Primary\"}\n", 1},
		{"unknown token", label, "\tx.TextColor = theme.TokenColor(theme.ColorNope)\n", "\tx.TextColor = theme.ColorValue{Token: \"Nope\"}\n", 1},
		{"icon", button, "\tx.SetStartIcon(theme.IconClose)\n", "\tx.SetIconName(\"close\")\n", 0},
		{"another icon", button, "\tx.SetStartIcon(theme.IconClose)\n", "\tx.SetIconName(\"add\")\n", 1},
	} {
		lost, err := losses(path, []byte(pageWith(tc.ctor+tc.original+add)), []byte(pageWith(tc.ctor+tc.reEmit+add)))
		if err != nil {
			t.Fatal(err)
		}
		if len(lost) != tc.lost {
			t.Errorf("%s: want %d lost line(s), got %q", tc.name, tc.lost, lost)
		}
	}
}
