package databinding

import (
	"reflect"
	"strings"
	"testing"

	glimcat "github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/theme"
)

// TestCoerceFieldGradient pins the FieldGradient coercion: a storage string
// decodes into its theme.GradientValue, an already-parsed value passes
// through untouched, and a malformed string errors naming the offending
// input rather than painting nonsense.
func TestCoerceFieldGradient(t *testing.T) {
	spec := glimcat.FieldSpec{Type: glimcat.FieldGradient}

	const s = "45deg;#ff0000 0;#0000ff 1"
	want, ok := theme.ParseGradientValue(s)
	if !ok {
		t.Fatalf("ParseGradientValue(%q) failed; the test's sample string is malformed", s)
	}
	got, err := coerceFieldValue(spec, s)
	if err != nil {
		t.Fatalf("coerceFieldValue(%q): %v", s, err)
	}
	gv, ok := got.(theme.GradientValue)
	if !ok {
		t.Fatalf("coerceFieldValue(%q) returned %T, want theme.GradientValue", s, got)
	}
	if !reflect.DeepEqual(gv, want) {
		t.Errorf("coerceFieldValue(%q) = %+v, want %+v", s, gv, want)
	}

	through, err := coerceFieldValue(spec, want)
	if err != nil {
		t.Fatalf("coerceFieldValue(GradientValue): %v", err)
	}
	if !reflect.DeepEqual(through, any(want)) {
		t.Errorf("coerceFieldValue(GradientValue) = %#v, want the value passed through", through)
	}

	const bad = "45deg;nope 0"
	if _, err := coerceFieldValue(spec, bad); err == nil {
		t.Fatalf("coerceFieldValue(%q) succeeded, want an error naming the string", bad)
	} else if !strings.Contains(err.Error(), bad) {
		t.Errorf("coerceFieldValue(%q) error %q does not name the string", bad, err)
	}
}
