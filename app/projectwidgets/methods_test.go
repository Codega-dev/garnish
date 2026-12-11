package projectwidgets

import (
	"os"
	"path/filepath"
	"testing"

	"example.com/garnish/app/catalog"
)

// projectDir writes a fake project root with one widget file and returns it.
func projectDir(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, src := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func methodNames(ms []catalog.MethodEntry) []string {
	out := make([]string, len(ms))
	for i, m := range ms {
		out[i] = m.Name
	}
	return out
}

func has(names []string, want string) bool {
	for _, n := range names {
		if n == want {
			return true
		}
	}
	return false
}

// A project widget is an opaque atom on its host page — internal ids are not
// addressable from the parent canvas — so a method call is the ONLY way a page
// can drive one. Until those methods reach the catalog the Connect tab has
// nothing to offer for such a node, and every connection to it has to be
// hand-written in a page handler the designer can neither see nor edit.
//
// The generated SetRecordID is the case that matters: it is the seam a record
// scope is driven through, and it is useless if nobody can wire it.
func TestWireableMethods_OffersAWidgetsPublicSurface(t *testing.T) {
	root := projectDir(t, map[string]string{
		"widgets/bug.go": `package widgets

type Bug struct{}

// SetRecordID points the scope at one row id.
func (bug *Bug) SetRecordID(id string) {}

// SetTitle fills the heading.
func (bug *Bug) SetTitle(title string) {}

func (bug *Bug) Build() {}

func (bug *Bug) bindRecords() {}
`,
	})
	prev := BuilderQualifiers["Bug"]
	BuilderQualifiers["Bug"] = "widgets"
	t.Cleanup(func() {
		if prev == "" {
			delete(BuilderQualifiers, "Bug")
			return
		}
		BuilderQualifiers["Bug"] = prev
	})

	got := methodNames(WireableMethods(root)["Bug"])
	if !has(got, "SetRecordID") {
		t.Errorf("methods = %v, want SetRecordID — the record scope has no wireable seam", got)
	}
	if !has(got, "SetTitle") {
		t.Errorf("methods = %v, want SetTitle", got)
	}
	// Build is the designer's own contract: it is rewritten in place on every
	// save and rebuilds the whole child tree. Calling it from a signal is never
	// what someone meant.
	if has(got, "Build") {
		t.Errorf("methods = %v — Build must not be offered as a wire target", got)
	}
	// Unexported methods are internals a host package could not call anyway.
	if has(got, "bindRecords") {
		t.Errorf("methods = %v — an unexported method is not callable from a host page", got)
	}
}

// The scanned doc comment rides along, because the picker groups hundreds of
// candidates and a bare method name does not say what a row does.
func TestWireableMethods_CarriesTheDocLine(t *testing.T) {
	root := projectDir(t, map[string]string{
		"widgets/card.go": `package widgets

type Card struct{}

// SetRecordID points the scope at one row id.
func (c *Card) SetRecordID(id string) {}
`,
	})
	BuilderQualifiers["Card"] = "widgets"
	t.Cleanup(func() { delete(BuilderQualifiers, "Card") })

	for _, m := range WireableMethods(root)["Card"] {
		if m.Name != "SetRecordID" {
			continue
		}
		if m.Doc == "" {
			t.Error("the method reached the picker with no doc line to explain it")
		}
		if m.File == "" {
			t.Error("the method reached the picker with no declaring file")
		}
		return
	}
	t.Fatal("SetRecordID was not scanned at all")
}

// The deposit lands on the registry entry, which is the one surface the signal
// connector reads. It must not overwrite a glimmer widget that shares a name —
// registration already skips those, and clobbering one here would replace a
// built-in's methods with a project widget's.
func TestInstallWireableMethods_OnlyTouchesProjectEntries(t *testing.T) {
	root := projectDir(t, map[string]string{
		"widgets/bug.go": `package widgets

type Bug struct{}

// SetRecordID points the scope at one row id.
func (bug *Bug) SetRecordID(id string) {}
`,
		"widgets/button.go": `package widgets

type Button struct{}

// Fire does something.
func (b *Button) Fire() {}
`,
	})
	BuilderQualifiers["Bug"] = "widgets"
	BuilderQualifiers["Button"] = "widgets"
	t.Cleanup(func() { delete(BuilderQualifiers, "Bug"); delete(BuilderQualifiers, "Button") })

	reg := catalog.New()
	reg.Register(buildEntry("Bug"))
	// A built-in of the same name, as the glimmer catalog would have it.
	reg.Register(&catalog.Entry{Type: "Button", Description: "A glimmer button."})

	InstallWireableMethods(reg, root)

	if got := methodNames(reg.Get("Bug").Methods); !has(got, "SetRecordID") {
		t.Errorf("Bug methods = %v, want SetRecordID deposited", got)
	}
	if got := reg.Get("Button").Methods; len(got) != 0 {
		t.Errorf("a built-in's methods were overwritten by a same-named project widget: %v", methodNames(got))
	}
}

// Re-scanning replaces rather than appends, so a method removed from the file
// stops being offered and one added shows up — the connector is refreshed on
// every canvas-tab change.
func TestInstallWireableMethods_RescanReplaces(t *testing.T) {
	root := projectDir(t, map[string]string{
		"widgets/bug.go": `package widgets

type Bug struct{}

// SetRecordID points the scope at one row id.
func (bug *Bug) SetRecordID(id string) {}
`,
	})
	BuilderQualifiers["Bug"] = "widgets"
	t.Cleanup(func() { delete(BuilderQualifiers, "Bug") })

	reg := catalog.New()
	reg.Register(buildEntry("Bug"))
	InstallWireableMethods(reg, root)
	InstallWireableMethods(reg, root)

	if n := len(reg.Get("Bug").Methods); n != 1 {
		t.Errorf("%d methods after two scans, want 1 — the deposit appends instead of replacing", n)
	}
}

// A missing or empty root is the untitled-document case; it must answer emptily
// rather than panicking on a join against "".
func TestWireableMethods_NoRoot(t *testing.T) {
	if got := WireableMethods(""); len(got) != 0 {
		t.Errorf("WireableMethods(\"\") = %v, want empty", got)
	}
	if got := WireableMethods(filepath.Join(t.TempDir(), "nope")); len(got) != 0 {
		t.Errorf("a missing root returned %v, want empty", got)
	}
	InstallWireableMethods(nil, "/tmp") // must not panic
}
