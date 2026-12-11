package main

import (
	"path/filepath"
	"testing"
)

// roundTripFixedSet is the -short stand-in for the two exhaustive walks
// below: one small real file per emitter feature, each checked both
// byte-identically (check, as TestEveryGlimmerFileRoundTripsByteIdentically
// does) and for a lossless fixed point (gateCheck, as
// TestDesignerSaveLosesNothing does). Six files parse in milliseconds and
// start one go process (glimmerModuleDir's go list); the walks cover every
// .glimmer.go in garnish and glimmer and are full-tier only.
//
// The features, one per file:
//   - color_pair: card-local helper constructors (newColorPairBaseTip)
//   - create_ticket: the dialogs.NewDialog constructor
//   - condition_name_cell: token spacing, catalog.ApplyVariant, typography token
//   - bind_row: container variant, fixed-id children, Wrap/typography flags
//   - plugin_card: field conditions + bindConditions
//   - tickets: dataset + bindData
var roundTripFixedSet = []string{
	"cards/color_pair.glimmer.go",
	"cards/create_ticket.glimmer.go",
	"cards/condition_name_cell.glimmer.go",
	"cards/bind_row.glimmer.go",
	"cards/plugin_card.glimmer.go",
	"pages/tickets.glimmer.go",
}

func TestRoundTripFixedSetCoversEmitterFeatures(t *testing.T) {
	garnishRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	glimmerDir = glimmerModuleDir(t)
	reg := newRegistry()

	for _, rel := range roundTripFixedSet {
		path := filepath.Join(garnishRoot, rel)
		if err := check(path, reg, false, true); err != nil {
			t.Errorf("%s: not byte-identical to its re-emission: %v", rel, err)
		}
		if problems, skipped := gateCheck(path, reg); skipped != "" {
			t.Errorf("%s: goread refuses the fixture: %s", rel, skipped)
		} else {
			for _, p := range problems {
				t.Errorf("%s: a designer save loses content: %s", rel, p)
			}
		}
	}
}
