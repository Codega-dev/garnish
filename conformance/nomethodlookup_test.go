package conformance

import (
	"strings"
	"testing"
)

func TestCheckNoReflectMethodLookup(t *testing.T) {
	cfg := fixtureRoot(t, Consumer, map[string]string{
		"bad.go":     "package w\nimport \"reflect\"\nfunc f(x any) { _ = reflect.ValueOf(x).MethodByName(\"SetA\") }\n",
		"bad2.go":    "package w\nimport \"reflect\"\nfunc g(x any) { _ = reflect.TypeOf(x).Method(0) }\n",
		"good.go":    "package w\ntype T struct{}\nfunc (t T) Method() {}\nfunc f(t T) { t.Method() }\n",
		"comment.go": "package w\nimport \"reflect\"\n// MethodByName keeps every method alive, so never use it.\nvar _ = reflect.TypeOf(0)\n",
	})
	got := CheckNoReflectMethodLookup(cfg)
	if n := len(findingsIn(got, "bad.go")); n != 1 {
		t.Errorf("bad.go: want 1 method-lookup finding, got %d", n)
	}
	if n := len(findingsIn(got, "bad2.go")); n != 1 {
		t.Errorf("bad2.go: want 1 method-lookup finding, got %d", n)
	}
	if n := len(findingsIn(got, "good.go")); n != 0 {
		t.Errorf("good.go: Method without a reflect import must not flag, got %d", n)
	}
	if n := len(findingsIn(got, "comment.go")); n != 0 {
		t.Errorf("comment.go: comment mention must not flag, got %d", n)
	}
	for _, f := range got {
		if !strings.Contains(f.Message, "20 MB") {
			t.Errorf("finding message must state the linker cost, got %q", f.Message)
		}
	}

	// Framework tier (glimmer) is not this rule's concern — the import
	// there belongs to no-runtime-reflect.
	cfg2 := fixtureRoot(t, Framework, map[string]string{
		"f.go": "package w\nimport \"reflect\"\nfunc f(x any) { _ = reflect.ValueOf(x).MethodByName(\"SetA\") }\n",
	})
	if n := len(CheckNoReflectMethodLookup(cfg2)); n != 0 {
		t.Errorf("framework tier must not flag, got %d", n)
	}
}
