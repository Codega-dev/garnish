package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// runCompare builds the command once per test binary and runs it on two
// fixture files, returning stdout, stderr and the exit code.
func runCompare(t *testing.T, approved, built string) (string, string, int) {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "glimmer-compare")
	build := exec.Command("go", "build", "-o", bin, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	aw := filepath.Join(t.TempDir(), "approved.glimmer.go")
	bw := filepath.Join(t.TempDir(), "built.glimmer.go")
	if err := os.WriteFile(aw, []byte(approved), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bw, []byte(built), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bin, aw, bw)
	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			t.Fatalf("run: %v", err)
		}
	}
	return stdout.String(), stderr.String(), code
}

func fileWith(body string) string {
	return `package probe

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

func (page *Page) Build() {
	page.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
` + body + `
}
`
}

const equalBody = `
	outer := inputs.NewContainer("outer")
	inner := inputs.NewContainer("inner")
	outer.AddChild(inner)
	btn := inputs.NewButton("btn", "OK")
	outer.AddChild(btn)
	lbl := inputs.NewLabel("lbl", "hi")
	inner.AddChild(lbl)
	page.AddChild(outer)
`

func TestEqualFiles(t *testing.T) {
	out, _, code := runCompare(t, fileWith(equalBody), fileWith(equalBody))
	if code != 0 {
		t.Fatalf("exit %d, want 0; out:\n%s", code, out)
	}
	if want := "4 of 4 approved widgets match; 0 extra"; !strings.Contains(out, want) {
		t.Errorf("out %q missing %q", out, want)
	}
}

func TestMissingWidget(t *testing.T) {
	built := fileWith(`
	outer := inputs.NewContainer("outer")
	btn := inputs.NewButton("btn", "OK")
	outer.AddChild(btn)
	page.AddChild(outer)
`)
	out, _, code := runCompare(t, fileWith(equalBody), built)
	if code != 1 {
		t.Fatalf("exit %d, want 1; out:\n%s", code, out)
	}
	if !strings.Contains(out, "missing: inner (Container, in outer)") {
		t.Errorf("out %q missing inner line", out)
	}
	if !strings.Contains(out, "missing: lbl (Label, in inner)") {
		t.Errorf("out %q missing lbl line", out)
	}
	if !strings.Contains(out, "2 of 4 approved widgets match; 0 extra") {
		t.Errorf("summary wrong in %q", out)
	}
}

func TestTypeDifference(t *testing.T) {
	built := fileWith(`
	outer := inputs.NewContainer("outer")
	lbl := inputs.NewLabel("btn", "OK")
	outer.AddChild(lbl)
	page.AddChild(outer)
`)
	out, _, code := runCompare(t, fileWith(`
	outer := inputs.NewContainer("outer")
	btn := inputs.NewButton("btn", "OK")
	outer.AddChild(btn)
	page.AddChild(outer)
`), built)
	if code != 1 {
		t.Fatalf("exit %d, want 1; out:\n%s", code, out)
	}
	if !strings.Contains(out, "type: btn is Label, approved as Button") {
		t.Errorf("out %q missing type line", out)
	}
}

func TestMovedWidget(t *testing.T) {
	built := fileWith(`
	outer := inputs.NewContainer("outer")
	inner := inputs.NewContainer("inner")
	btn := inputs.NewButton("btn", "OK")
	inner.AddChild(btn)
	outer.AddChild(inner)
	page.AddChild(outer)
`)
	out, _, code := runCompare(t, fileWith(equalBody), built)
	if code != 1 {
		t.Fatalf("exit %d, want 1; out:\n%s", code, out)
	}
	if !strings.Contains(out, "parent: btn is in inner, approved in outer") {
		t.Errorf("out %q missing parent line", out)
	}
}

func TestWrapperInserted(t *testing.T) {
	built := fileWith(`
	outer := inputs.NewContainer("outer")
	wrap := inputs.NewContainer("wrap")
	btn := inputs.NewButton("btn", "OK")
	wrap.AddChild(btn)
	outer.AddChild(wrap)
	page.AddChild(outer)
`)
	out, _, code := runCompare(t, fileWith(`
	outer := inputs.NewContainer("outer")
	btn := inputs.NewButton("btn", "OK")
	outer.AddChild(btn)
	page.AddChild(outer)
`), built)
	if code != 1 {
		t.Fatalf("exit %d, want 1; out:\n%s", code, out)
	}
	if !strings.Contains(out, "parent: btn is in wrap, approved in outer") {
		t.Errorf("out %q missing wrapper parent line", out)
	}
	if !strings.Contains(out, "extra: wrap (Container, in outer)") {
		t.Errorf("out %q missing wrap extra line", out)
	}
}

func TestExtraOnly(t *testing.T) {
	built := fileWith(equalBody + `
	extra := inputs.NewButton("extra", "More")
	page.AddChild(extra)
`)
	out, _, code := runCompare(t, fileWith(equalBody), built)
	if code != 0 {
		t.Fatalf("exit %d, want 0; out:\n%s", code, out)
	}
	if !strings.Contains(out, "extra: extra (Button, in )") {
		t.Errorf("out %q missing extra line", out)
	}
	if !strings.Contains(out, "4 of 4 approved widgets match; 1 extra") {
		t.Errorf("summary wrong in %q", out)
	}
}

func TestReorderedSiblings(t *testing.T) {
	built := fileWith(`
	outer := inputs.NewContainer("outer")
	inner := inputs.NewContainer("inner")
	lbl := inputs.NewLabel("lbl", "hi")
	inner.AddChild(lbl)
	btn := inputs.NewButton("btn", "OK")
	outer.AddChild(btn)
	outer.AddChild(inner)
	page.AddChild(outer)
`)
	out, _, code := runCompare(t, fileWith(equalBody), built)
	if code != 0 {
		t.Fatalf("exit %d, want 0; out:\n%s", code, out)
	}
}

func TestTwoSpellingsOneType(t *testing.T) {
	approved := fileWith(`
	tree := inputs.NewTree("tree")
	page.AddChild(tree)
`)
	built := fileWith(`
	tree := inputs.NewTable("tree")
	page.AddChild(tree)
`)
	out, _, code := runCompare(t, approved, built)
	if code != 0 {
		t.Fatalf("exit %d, want 0; out:\n%s", code, out)
	}
	if !strings.Contains(out, "1 of 1 approved widgets match; 0 extra") {
		t.Errorf("summary wrong in %q", out)
	}
}

func TestUnreadableFile(t *testing.T) {
	_, stderr, code := runCompare(t, "not go source at all", fileWith(equalBody))
	if code != 2 {
		t.Fatalf("exit %d, want 2; stderr: %s", code, stderr)
	}
	if !strings.Contains(stderr, "approved.glimmer.go") {
		t.Errorf("stderr %q does not name the file", stderr)
	}
}

func TestDuplicatedID(t *testing.T) {
	dup := fileWith(`
	a := inputs.NewButton("dup", "A")
	page.AddChild(a)
	b := inputs.NewButton("dup", "B")
	page.AddChild(b)
`)
	_, stderr, code := runCompare(t, dup, fileWith(equalBody))
	if code != 2 {
		t.Fatalf("exit %d, want 2; stderr: %s", code, stderr)
	}
	if !strings.Contains(stderr, "approved.glimmer.go") || !strings.Contains(stderr, "dup") {
		t.Errorf("stderr %q does not name file and duplicate id", stderr)
	}
}

func TestJSONMixed(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "glimmer-compare")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	aw := filepath.Join(t.TempDir(), "approved.glimmer.go")
	bw := filepath.Join(t.TempDir(), "built.glimmer.go")
	approved := fileWith(`
	outer := inputs.NewContainer("outer")
	btn := inputs.NewButton("btn", "OK")
	outer.AddChild(btn)
	gone := inputs.NewLabel("gone", "x")
	outer.AddChild(gone)
	page.AddChild(outer)
`)
	built := fileWith(`
	outer := inputs.NewContainer("outer")
	lbl := inputs.NewLabel("btn", "OK")
	outer.AddChild(lbl)
	extra := inputs.NewButton("extra", "More")
	page.AddChild(extra)
	page.AddChild(outer)
`)
	os.WriteFile(aw, []byte(approved), 0o644)
	os.WriteFile(bw, []byte(built), 0o644)
	cmd := exec.Command(bin, "-json", aw, bw)
	out, err := cmd.Output()
	if err == nil {
		t.Fatalf("expected exit 1, got 0")
	}
	if ee, ok := err.(*exec.ExitError); !ok || ee.ExitCode() != 1 {
		t.Fatalf("exit %v, want 1", err)
	}
	var obj map[string]interface{}
	if err := json.Unmarshal(out, &obj); err != nil {
		t.Fatalf("parse json %q: %v", out, err)
	}
	for _, key := range []string{"approved", "matched", "missing", "type", "parent", "extra"} {
		if _, ok := obj[key]; !ok {
			t.Errorf("json missing key %q in %v", key, obj)
		}
	}
	if obj["approved"] != float64(3) || obj["matched"] != float64(1) {
		t.Errorf("counts: %v", obj)
	}
	if len(obj["missing"].([]interface{})) != 1 || len(obj["type"].([]interface{})) != 1 || len(obj["extra"].([]interface{})) != 1 {
		t.Errorf("groups: %v", obj)
	}
}
