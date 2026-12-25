//go:build !js

package main

import (
	"testing"

	"example.com/garnish/app/fonts"
	"example.com/garnish/app/fontstore"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// TestLabelMeasuredWidthChangesWhenFamilyArrives pins that a label laid out
// with the fallback face gets a new measured width once its family arrives,
// rather than keeping the fallback's width.
func TestLabelMeasuredWidthChangesWhenFamilyArrives(t *testing.T) {
	raw, ok := fonts.Files["Montserrat"]
	if !ok || len(raw) == 0 {
		t.Fatal("bundled Montserrat bytes missing")
	}
	reg := fontstore.NewFaceRegistry()
	prev := render.CustomFaceResolver
	render.CustomFaceResolver = reg.Face
	t.Cleanup(func() { render.CustomFaceResolver = prev })

	lbl := inputs.NewLabel("Hello world", "Hello world")
	lbl.SetFontFamily("Montserrat")

	before := lbl.Measure(render.Constraints{MaxW: 10000, MaxH: 1000}).W
	if before == 0 {
		t.Fatal("measured width is zero before arrival")
	}

	if err := reg.Register("Montserrat", raw); err != nil {
		t.Fatalf("Register: %v", err)
	}

	after := lbl.Measure(render.Constraints{MaxW: 10000, MaxH: 1000}).W
	if after == before {
		t.Fatalf("measured width unchanged after family arrived: %d", before)
	}
}

// TestDesktopRegistersDesignFontsAtStart pins that the desktop build registers
// every bundled design font at startup from embedded bytes, with no request.
func TestDesktopRegistersDesignFontsAtStart(t *testing.T) {
	env := fontstore.NewBundledEnv(fonts.Files)
	if env == nil || env.Registry == nil {
		t.Fatal("NewBundledEnv returned no registry")
	}
	for _, family := range fonts.Bundled {
		if !env.Registry.Has(family) {
			t.Errorf("design font %q not registered at start", family)
		}
	}
}
