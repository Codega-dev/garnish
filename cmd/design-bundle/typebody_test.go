//go:build shots

package main

import (
	"strings"
	"testing"
)

// TestTypeBodyNamesTextUnits guards the type section's wording: sizes are
// FontSize text units (Rem × BaseFontSize), never logical pixels.
func TestTypeBodyNamesTextUnits(t *testing.T) {
	body := typeBody()
	if !strings.Contains(body, "FontSize 14") {
		t.Errorf("typeBody() should caption Body as \"FontSize 14\", got:\n%s", body)
	}
	if strings.Contains(body, "logical px") {
		t.Error("typeBody() still claims font sizes are \"logical px\"")
	}
	if strings.Contains(body, "14px · rem") {
		t.Error("typeBody() still captions a role \"14px · rem\"")
	}
}
