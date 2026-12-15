package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/garnish/app/models"
)

// TestSnakeCaseRoundTrips is the load-bearing invariant behind the .glimmer.go
// filename: gowrite writes to snakeCase(Type)+".glimmer.go" and goread derives
// the receiver type back from that filename via models.DeriveReceiverTypeName.
// If the two ever disagree, the lifted Build parses against the wrong type name
// and every multi-word widget fails ("no func (recv *Filterdemo) Build()"), the
// exact bug that let single-word Assistant through but broke FilterDemo.
func TestSnakeCaseRoundTrips(t *testing.T) {
	for _, typ := range []string{
		"Assistant", "FilterDemo", "AuthPage", "ValidationChips",
		"ColumnDisplayForm", "MainPage", "SignalConnector", "TableCard",
	} {
		got := models.DeriveReceiverTypeName(snakeCase(typ) + ".glimmer.go")
		if got != typ {
			t.Errorf("round-trip broken: %q -> %q -> %q", typ, snakeCase(typ), got)
		}
	}
}

// checkFixture writes a synthetic package dir: a .glimmer.go Build plus a
// sibling .go with the type and wire. Files are parsed, never compiled, so
// the fixture needs imports but no real dependencies.
func checkFixture(t *testing.T, glimmerSrc, goSrc string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "check_widget.glimmer.go"), []byte(glimmerSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "check_widget.go"), []byte(goSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

const checkWidgetGo = `package widgets

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

type CheckWidget struct {
	*core.BaseWidget
	ok    *inputs.Button
	ghost *inputs.Label
}

func NewCheckWidget() *CheckWidget {
	w := &CheckWidget{BaseWidget: core.NewBaseWidget("checkWidget")}
	w.Build()
	w.wire()
	return w
}
`

func TestCheckCleanFile(t *testing.T) {
	glimmerSrc := `package widgets

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

func (checkWidget *CheckWidget) Build() {
	checkWidget.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	ok := inputs.NewButton("check-ok", "OK")
	ok.SetVariant(theme.ButtonFilled)
	checkWidget.AddChild(ok)
}
`
	goSrc := checkWidgetGo + `
func (w *CheckWidget) wire() {
	w.ok = core.FindByID(w, "check-ok").(*inputs.Button)
	w.ok.SubscribeClicked(func() {})
}
`
	dir := checkFixture(t, glimmerSrc, goSrc)
	g, err := newLifter(dir, "CheckWidget")
	if err != nil {
		t.Fatal(err)
	}
	if findings := g.check(); len(findings) != 0 {
		t.Errorf("clean file reported findings: %v", findings)
	}
}

func TestCheckReportsLostStatement(t *testing.T) {
	glimmerSrc := `package widgets

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

func (checkWidget *CheckWidget) Build() {
	checkWidget.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	ok := inputs.NewButton("check-ok", "OK")
	ok.SetVariant(theme.ButtonFilled)
	ok.SubscribeClicked(func() {})
	checkWidget.AddChild(ok)
}
`
	// SetMinSize used to be the lost statement here; since plan 38 goread
	// keeps size setters as opaque calls, so a subscription (never
	// reproduced by the designer's save) stands in.
	goSrc := checkWidgetGo + `
func (w *CheckWidget) wire() {
	w.ok = core.FindByID(w, "check-ok").(*inputs.Button)
}
`
	dir := checkFixture(t, glimmerSrc, goSrc)
	g, err := newLifter(dir, "CheckWidget")
	if err != nil {
		t.Fatal(err)
	}
	findings := g.check()
	joined := strings.Join(findings, "\n")
	if !strings.Contains(joined, "SubscribeClicked") || !strings.Contains(joined, "wire") {
		t.Errorf("expected a lost-SubscribeClicked finding pointing at wire(), got: %v", findings)
	}
}

func TestCheckReportsStaleRebind(t *testing.T) {
	glimmerSrc := `package widgets

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

func (checkWidget *CheckWidget) Build() {
	checkWidget.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	ok := inputs.NewButton("check-ok", "OK")
	checkWidget.AddChild(ok)
}
`
	goSrc := checkWidgetGo + `
func (w *CheckWidget) wire() {
	w.ok = core.FindByID(w, "check-ok").(*inputs.Button)
	w.ghost = core.FindByID(w, "check-ghost").(*inputs.Label)
}
`
	dir := checkFixture(t, glimmerSrc, goSrc)
	g, err := newLifter(dir, "CheckWidget")
	if err != nil {
		t.Fatal(err)
	}
	findings := g.check()
	joined := strings.Join(findings, "\n")
	if !strings.Contains(joined, "stale rebind") || !strings.Contains(joined, "check-ghost") {
		t.Errorf("expected a stale-rebind finding for check-ghost, got: %v", findings)
	}
}

func TestCheckMissingFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "check_widget.go"), []byte(checkWidgetGo), 0o644); err != nil {
		t.Fatal(err)
	}
	g, err := newLifter(dir, "CheckWidget")
	if err != nil {
		t.Fatal(err)
	}
	findings := g.check()
	if len(findings) != 1 || !strings.Contains(findings[0], "check_widget.glimmer.go") {
		t.Errorf("expected a missing-file finding, got: %v", findings)
	}
}

// An unexported receiver whose Build constructs a same-package private child
// must open: the package scan for private constructors has to run against the
// package directory, not the process's working directory.
func TestCheckUnexportedReceiverWithPrivateChild(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"check_widget.glimmer.go": `package widgets

import (
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

func (cw *checkWidget) Build() {
	cw.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(1)))
	strip := newCheckStrip("check-strip")
	cw.AddChild(strip)
}
`,
		"check_widget.go": `package widgets

import "github.com/ricochet2200/glimmer/core"

type checkWidget struct {
	*core.BaseWidget
	strip *checkStrip
}

func newCheckWidget(id string) *checkWidget {
	w := &checkWidget{BaseWidget: core.NewBaseWidget(id)}
	w.Build()
	w.wire()
	return w
}

func (w *checkWidget) wire() {
	w.strip = core.FindByID(w, "check-strip").(*checkStrip)
}
`,
		"check_strip.go": `package widgets

import "github.com/ricochet2200/glimmer/core"

type checkStrip struct{ *core.BaseWidget }

func newCheckStrip(id string) *checkStrip {
	return &checkStrip{BaseWidget: core.NewBaseWidget(id)}
}
`,
	}
	for name, src := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	g, err := newLifter(dir, "checkWidget")
	if err != nil {
		t.Fatal(err)
	}
	if findings := g.check(); len(findings) != 0 {
		t.Errorf("findings: %v", findings)
	}
}

// A .glimmer.go named after its Go file, not its type, is found by the Build
// method it declares (pages/shell_drawer.glimmer.go holds drawerShell's).
func TestCheckFindsFileByBuildReceiver(t *testing.T) {
	glimmerSrc := `package widgets

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

func (checkWidget *CheckWidget) Build() {
	checkWidget.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	ok := inputs.NewButton("check-ok", "OK")
	ok.SetVariant(theme.ButtonFilled)
	checkWidget.AddChild(ok)
}
`
	goSrc := checkWidgetGo + `
func (w *CheckWidget) wire() {
	w.ok = core.FindByID(w, "check-ok").(*inputs.Button)
	w.ok.SubscribeClicked(func() {})
}
`
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "widget_shell.glimmer.go"), []byte(glimmerSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "widget_shell.go"), []byte(goSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	g, err := newLifter(dir, "CheckWidget")
	if err != nil {
		t.Fatal(err)
	}
	if findings := g.check(); len(findings) != 0 {
		t.Errorf("file named after its Go file reported findings: %v", findings)
	}
}

// captureStderr runs fn with os.Stderr redirected to a pipe and returns what
// fn wrote there.
func captureStderr(t *testing.T, fn func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	orig := os.Stderr
	os.Stderr = w
	done := make(chan string)
	go func() {
		b, _ := io.ReadAll(r)
		done <- string(b)
	}()
	defer func() { os.Stderr = orig }()
	fn()
	os.Stderr = orig
	w.Close()
	return <-done
}

// The field-local debug line is driven by the -debug flag (lifter.debug),
// never by the process environment.
func TestSynthBuildDebugOnlyWhenFlagSet(t *testing.T) {
	glimmerSrc := `package widgets

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

func (checkWidget *CheckWidget) Build() {
	checkWidget.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	ok := inputs.NewButton("check-ok", "OK")
	checkWidget.AddChild(ok)
}
`
	goSrc := checkWidgetGo + `
func (w *CheckWidget) wire() {
	w.ok = core.FindByID(w, "check-ok").(*inputs.Button)
}
`
	dir := checkFixture(t, glimmerSrc, goSrc)
	g, err := newLifter(dir, "CheckWidget")
	if err != nil {
		t.Fatal(err)
	}
	methods := []compMethod{{
		recv:   "w",
		fields: []fieldW{{field: "ok", local: "ok", id: "check-ok", typ: "*inputs.Button"}},
	}}
	for _, debug := range []bool{false, true} {
		g.debug = debug
		var synthErr error
		out := captureStderr(t, func() { _, synthErr = g.synthBuild(methods) })
		if synthErr != nil {
			t.Fatalf("debug=%v: synthBuild: %v", debug, synthErr)
		}
		if got := strings.Contains(out, "DEBUG fieldLocal="); got != debug {
			t.Errorf("debug=%v: DEBUG fieldLocal= line present=%v, stderr=%q", debug, got, out)
		}
	}
}
