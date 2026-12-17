package cards

import (
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// The value sink's Format and Decimals pickers write the aggregate's number
// format, keep the decimals while moving between formats, hide the decimals
// picker without a format, and seed back from the dataset.
func TestAggFormatPicker(t *testing.T) {
	ds := panelDataset("tickets")
	p := NewBindSourcePanel(panelEnv(&ds))
	var got changes
	p.SubscribeChanged(got.record)
	p.SetAggregate(true)
	p.SetDataset(ds)
	format, _ := core.FindByID(p, "AggFormat").(*inputs.ComboBox)
	decimals, _ := core.FindByID(p, "AggDecimals").(*inputs.ComboBox)
	if format == nil || decimals == nil {
		t.Fatal("AggFormat or AggDecimals missing")
	}
	if decimals.IsVisible() {
		t.Error("decimals must hide while no format is set")
	}

	p.ApplyAggFormat(2) // Currency (USD)
	if ds.Aggregate.Format != "currency" || ds.Aggregate.FromFraction {
		t.Errorf("currency: aggregate = %+v", ds.Aggregate)
	}
	if !decimals.IsVisible() {
		t.Error("decimals must show once a format is set")
	}
	p.ApplyAggDecimals(2)
	if ds.Aggregate.Decimals != 2 {
		t.Errorf("decimals = %d, want 2", ds.Aggregate.Decimals)
	}

	p.ApplyAggFormat(4) // Percent of 1 (×100)
	if ds.Aggregate.Format != "percent" || !ds.Aggregate.FromFraction {
		t.Errorf("percent of 1: aggregate = %+v", ds.Aggregate)
	}
	if ds.Aggregate.Decimals != 2 {
		t.Errorf("decimals kept = %d, want 2", ds.Aggregate.Decimals)
	}

	p.ApplyAggFormat(0) // None
	if ds.Aggregate.Format != "" || ds.Aggregate.Decimals != 0 || ds.Aggregate.FromFraction {
		t.Errorf("none: aggregate = %+v", ds.Aggregate)
	}
	if decimals.IsVisible() {
		t.Error("decimals must hide when format is cleared")
	}
	if got.structural != 4 {
		t.Errorf("structural changes = %d, want one per edit (4)", got.structural)
	}

	seeded := panelDataset("tickets")
	seeded.Aggregate = &models.Aggregate{Func: models.AggCount, Format: "percent", FromFraction: false, Decimals: 2}
	sp := NewBindSourcePanel(panelEnv(&seeded))
	sp.SetAggregate(true)
	sp.SetDataset(seeded)
	sf, _ := core.FindByID(sp, "AggFormat").(*inputs.ComboBox)
	sd, _ := core.FindByID(sp, "AggDecimals").(*inputs.ComboBox)
	if sf == nil || sd == nil {
		t.Fatal("seeded aggregate combos missing")
	}
	if sf.Selected != 3 {
		t.Errorf("seeded format = %d, want 3 (Percent)", sf.Selected)
	}
	if sd.Selected != 2 || !sd.IsVisible() {
		t.Errorf("seeded decimals = %d, visible = %v; want 2 and shown", sd.Selected, sd.IsVisible())
	}
}
