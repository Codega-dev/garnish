package datasetio

import (
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
)

func TestValueSinkFormatRoundTrip(t *testing.T) {
	cases := []struct {
		name string
		agg  models.Aggregate
	}{
		{"number", models.Aggregate{Func: models.AggSum, Column: "amount", Format: "number", Decimals: 2}},
		{"currency", models.Aggregate{Func: models.AggSum, Column: "amount", Format: "currency", Decimals: 2}},
		{"percent", models.Aggregate{Func: models.AggAvg, Column: "rate", Format: "percent", Decimals: 2, FromFraction: true}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ds := models.Dataset{
				Name:      "ticketTotal",
				Op:        ops.ListTickets{},
				Aggregate: &tc.agg,
			}
			assertDatasetEqual(t, roundTrip(t, ds), ds)
		})
	}

	plain := models.Dataset{
		Name:      "ticketCount",
		Op:        ops.ListTickets{},
		Aggregate: &models.Aggregate{Func: models.AggCount},
	}
	text := Emit(plain)
	for _, forbidden := range []string{"Format:", "Decimals:", "FromFraction:"} {
		if strings.Contains(text, forbidden) {
			t.Errorf("aggregate with no format should not emit %q:\n%s", forbidden, text)
		}
	}
}

func TestValueSinkEmitsFormatAs(t *testing.T) {
	formatted := models.Dataset{
		Name:      "ticketTotal",
		Op:        ops.ListTickets{},
		Aggregate: &models.Aggregate{Func: models.AggSum, Column: "amount", Format: "currency"},
	}
	got, err := EmitWire(formatted, WireContext{
		Reg:       catalog.New(),
		SourceVar: "totalSrc",
		SinkVar:   "totalLabel",
		SinkType:  "Label",
	})
	if err != nil {
		t.Fatalf("EmitWire: %v", err)
	}
	parseStmts(t, got)
	if !strings.Contains(got, `databinding.FormatAs(v, "currency", 0, false)`) {
		t.Errorf("formatted value sink missing FormatAs call:\n%s", got)
	}

	plain := models.Dataset{
		Name:      "ticketCount",
		Op:        ops.ListTickets{},
		Aggregate: &models.Aggregate{Func: models.AggCount},
	}
	got, err = EmitWire(plain, WireContext{
		Reg:       catalog.New(),
		SourceVar: "countSrc",
		SinkVar:   "countLabel",
		SinkType:  "Label",
	})
	if err != nil {
		t.Fatalf("EmitWire: %v", err)
	}
	parseStmts(t, got)
	if !strings.Contains(got, "databinding.FormatScalar(v)") {
		t.Errorf("unformatted value sink should keep FormatScalar:\n%s", got)
	}
}
