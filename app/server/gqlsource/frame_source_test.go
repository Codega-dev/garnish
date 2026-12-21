package gqlsource

import (
	"testing"

	"github.com/ricochet2200/glimmer/numfmt"
)

func TestFrameSourceAppliesFormat(t *testing.T) {
	currency := numfmt.Format{Kind: numfmt.KindCurrency, Decimals: 2}

	field := valueField("amount", []float64{1, 2}, false, "$", currency)
	if field.Format.Kind != numfmt.KindCurrency {
		t.Errorf("Format.Kind = %v, want currency", field.Format.Kind)
	}
	if field.Unit != "$" {
		t.Errorf("Unit = %q, want %q", field.Unit, "$")
	}

	count := valueField("count", []float64{3}, true, "$", currency)
	if count.Format.Kind != numfmt.KindCurrency {
		t.Errorf("count Format.Kind = %v, want currency", count.Format.Kind)
	}
	if count.Unit != "" {
		t.Errorf("count Unit = %q, want empty", count.Unit)
	}

	auto := valueField("amount", []float64{1}, false, "$", numfmt.Format{})
	if auto.Format != (numfmt.Format{}) {
		t.Errorf("Auto format = %+v, want the zero value", auto.Format)
	}
}
