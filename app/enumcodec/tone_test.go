package enumcodec

import (
	"testing"

	"github.com/ricochet2200/glimmer/inputs"
)

// TestToneRegistered: every value of inputs.Tones() survives an
// encode/decode round trip through the registered inputs.Tone codec.
func TestToneRegistered(t *testing.T) {
	if !Registered("inputs.Tone") {
		t.Fatal("inputs.Tone is not registered")
	}
	for _, tone := range inputs.Tones() {
		o, ok := Ordinal("inputs.Tone", tone)
		if !ok {
			t.Fatalf("Ordinal(inputs.Tone, %v): not registered", tone)
		}
		v, ok := FromOrdinal("inputs.Tone", o)
		if !ok {
			t.Fatalf("FromOrdinal(inputs.Tone, %d): not registered", o)
		}
		if v != tone {
			t.Errorf("round-trip %v → %d → %v, want %v", tone, o, v, tone)
		}
	}
}
