package main

import "testing"

func TestPerfTracingOn(t *testing.T) {
	cases := []struct {
		name       string
		args       []string
		memoryGate bool
		want       bool
	}{
		{"no args gate off", nil, false, false},
		{"perf among other args", []string{"--foo", "--perf", "--bar"}, false, true},
		{"gate on no perf", nil, true, true},
		{"perfx only", []string{"--perfx"}, false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := perfTracingOn(tc.args, tc.memoryGate); got != tc.want {
				t.Errorf("perfTracingOn(%v, %v) = %v, want %v", tc.args, tc.memoryGate, got, tc.want)
			}
		})
	}
}
