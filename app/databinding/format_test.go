package databinding

import "testing"

func TestFormatAs(t *testing.T) {
	for _, tc := range []struct {
		v            float64
		format       string
		decimals     int
		fromFraction bool
		want         string
	}{
		{128456, "number", 0, false, "128,456"},
		{950, "currency", 0, false, "$950"},
		{0.95, "percent", 0, true, "95%"},
		{5, "", 0, false, "5"},
	} {
		if got := FormatAs(tc.v, tc.format, tc.decimals, tc.fromFraction); got != tc.want {
			t.Errorf("FormatAs(%v, %q, %d, %v) = %q, want %q", tc.v, tc.format, tc.decimals, tc.fromFraction, got, tc.want)
		}
	}
}
