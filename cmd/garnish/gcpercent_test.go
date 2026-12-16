package main

import "testing"

func TestStartupGCPercent(t *testing.T) {
	cases := []struct{ in, want int }{
		{100, 50},
		{-1, -1},
		{50, 50},
		{200, 200},
	}
	for _, tc := range cases {
		if got := startupGCPercent(tc.in); got != tc.want {
			t.Errorf("startupGCPercent(%d) = %d, want %d", tc.in, got, tc.want)
		}
	}
}
